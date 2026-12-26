package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"anahita-libs/crypt"
	an_entities "anahita-libs/data/entities"
	"anahita-libs/servicecalls"
	"message/constants"
	"message/data/entities"
	"message/data/repositories"
	"message/seal"
)

// stored is a chat of two, kept in memory: only what a report
// reads of it.
type stored struct {
	repositories.ChatsInterface
	c        *entities.Chat
	messages []*entities.Message
}

func (s *stored) Read(_ context.Context, id int64) (*entities.Chat, error) {
	if id != s.c.ID {
		return nil, sql.ErrNoRows
	}
	return s.c, nil
}

func (s *stored) Message(_ context.Context, id int64) (*entities.Message, error) {
	for _, m := range s.messages {
		if m.ID == id {
			return m, nil
		}
	}
	return nil, sql.ErrNoRows
}

func (s *stored) Messages(_ context.Context, _, beforeID int64, since time.Time, limit uint64) ([]*entities.Message, error) {
	list := []*entities.Message{}
	for i := len(s.messages) - 1; i >= 0 && uint64(len(list)) < limit; i-- {
		if s.messages[i].ID < beforeID && !s.messages[i].CreatedAt.Before(since) {
			list = append(list, s.messages[i])
		}
	}
	return list, nil
}

// THE RULE THIS GUARDS: a report carries the messages picked, the five
// before them and those between, as the reporter reads them; never somebody else's
// chat, never one's own messages, never two authors at once.
func TestAReportCarriesWhatWasPickedAndFiveBefore(t *testing.T) {
	server, err := crypt.NewLocalCrypt("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	keys := seal.NewKeyring(server)
	sealed, version, key, err := keys.New()
	if err != nil {
		t.Fatal(err)
	}
	const naomi, amos = 10, 20
	c := &entities.Chat{ID: 1, Direct: true, SealedKey: sealed, KeyVersion: version, Followers: []*entities.Follower{
		{PersonID: naomi, State: constants.StateAccepted},
		{PersonID: amos, State: constants.StateRequest},
	}}
	repo := &stored{c: c}
	for i := int64(1); i <= 9; i++ {
		author := int64(naomi)
		if i%2 == 0 {
			author = amos
		}
		body, err := seal.Seal(key, c.ID, author, entities.Body{Text: "line"})
		if err != nil {
			t.Fatal(err)
		}
		repo.messages = append(repo.messages, &entities.Message{
			ID: i, ChatID: c.ID, AuthorID: author, Body: body, CreatedAt: time.Now(),
		})
	}
	h := &InternalHandler{Env: &Env{Chats: repo, Keys: keys}}
	ctx := context.Background()

	// Amos, asked to talk, reports two of Naomi's: 7 and 9, 2 to 6 before,
	// and his own 8 between.
	excerpt, status, _ := h.excerpt(ctx, servicecalls.MessagesAsked{ReporterID: amos, ChatID: 1, MessageIDs: []int64{9, 7}})
	if status != http.StatusOK || excerpt.AuthorID != naomi {
		t.Fatalf("answered %d, %+v", status, excerpt)
	}
	ids := []int64{}
	for _, m := range excerpt.Messages {
		ids = append(ids, m.ID)
		if m.Text != "line" || m.Picked != (m.ID == 7 || m.ID == 9) {
			t.Errorf("message %d: %+v", m.ID, m)
		}
	}
	if want := []int64{2, 3, 4, 5, 6, 7, 8, 9}; len(ids) != len(want) || ids[0] != 2 || ids[6] != 8 {
		t.Errorf("ids %v, want %v", ids, want)
	}

	for name, asked := range map[string]servicecalls.MessagesAsked{
		"own messages": {ReporterID: naomi, ChatID: 1, MessageIDs: []int64{3}},
		"two authors":  {ReporterID: amos, ChatID: 1, MessageIDs: []int64{3, 4}},
		"none":         {ReporterID: amos, ChatID: 1},
		"too many":     {ReporterID: amos, ChatID: 1, MessageIDs: []int64{1, 3, 5, 7, 9, 11, 13, 15, 17, 19, 21}},
		"not in it":    {ReporterID: 30, ChatID: 1, MessageIDs: []int64{3}},
		"not there":    {ReporterID: amos, ChatID: 1, MessageIDs: []int64{99}},
		"no chat":      {ReporterID: amos, ChatID: 2, MessageIDs: []int64{3}},
	} {
		if _, status, _ := h.excerpt(ctx, asked); status == http.StatusOK {
			t.Errorf("%s: answered", name)
		}
	}
}

func (s *stored) MessagesAfterFor(ctx context.Context, _, chatID, afterID int64, since time.Time, limit uint64) ([]*entities.Message, error) {
	return s.MessagesAfter(ctx, chatID, afterID, since, limit)
}

func (s *stored) MessagesAfter(_ context.Context, _, afterID int64, since time.Time, limit uint64) ([]*entities.Message, error) {
	list := []*entities.Message{}
	for _, m := range s.messages {
		if m.ID > afterID && !m.CreatedAt.Before(since) && uint64(len(list)) < limit {
			list = append(list, m)
		}
	}
	return list, nil
}

// choices is who lets their messages go in other people's downloads.
type choices struct {
	repositories.SettingsInterface
	in map[int64]bool
}

func (c *choices) InDownloads(_ context.Context, ids []int64) (map[int64]bool, error) {
	return c.in, nil
}

// THE RULE THIS GUARDS: a download holds one's own messages always, and
// somebody else's only by their choice; theirs are withheld otherwise, in
// their place, with no words.
func TestADownloadHoldsOthersMessagesOnlyByTheirChoice(t *testing.T) {
	server, _ := crypt.NewLocalCrypt("0123456789abcdef0123456789abcdef")
	keys := seal.NewKeyring(server)
	sealed, version, key, _ := keys.New()
	const naomi, amos = 10, 20
	c := &entities.Chat{ID: 1, Direct: true, SealedKey: sealed, KeyVersion: version, Followers: []*entities.Follower{
		{PersonID: naomi, State: constants.StateAccepted},
		{PersonID: amos, State: constants.StateAccepted},
	}}
	repo := &stored{c: c}
	for i, author := range []int64{naomi, amos, naomi} {
		body, _ := seal.Seal(key, c.ID, author, entities.Body{Text: "words"})
		repo.messages = append(repo.messages, &entities.Message{ID: int64(i + 1), ChatID: 1, AuthorID: author, Body: body})
	}
	settings := &choices{in: map[int64]bool{}}
	h := &InternalHandler{Env: &Env{Chats: repo, Settings: settings, Keys: keys}}

	read := func(person int64) []servicecalls.ExcerptMessage {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, servicecalls.ChatMessagesPath+
			"?person_id="+strconv.FormatInt(person, 10)+"&chat_id=1&after=0", nil)
		h.Routes().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("answered %d: %s", rec.Code, rec.Body.String())
		}
		var list []servicecalls.ExcerptMessage
		_ = json.Unmarshal(rec.Body.Bytes(), &list)
		return list
	}

	list := read(naomi)
	if len(list) != 3 || list[0].Text != "words" || !list[1].Withheld || list[1].Text != "" || list[2].Text != "words" {
		t.Fatalf("Naomi's download, Amos not asked: %+v", list)
	}
	settings.in[amos] = true
	if list := read(naomi); list[1].Withheld || list[1].Text != "words" {
		t.Errorf("Amos allowed it: %+v", list[1])
	}
	if list := read(amos); !list[0].Withheld || list[1].Withheld {
		t.Errorf("Amos's download, Naomi not asked: %+v", list)
	}

	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, servicecalls.ChatMessagesPath+"?person_id=30&chat_id=1", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("somebody not in it: %d", rec.Code)
	}
}

// THE RULE THIS GUARDS: in a chat of several, somebody added reads only
// what is written after they join; what came before is the others' alone.
// A chat of two keeps its history. (Reading, downloads and reports all ask
// the repository from since; tried end to end on the dev stack.)
func TestANewcomerReadsOnlyWhatComesAfter(t *testing.T) {
	const naomi, amos, alex = 10, 20, 30
	start := time.Now().Add(-time.Hour)
	joined := start.Add(30 * time.Minute)
	c := &entities.Chat{ID: 1, Followers: []*entities.Follower{
		{PersonID: naomi, State: constants.StateAccepted, JoinedAt: start},
		{PersonID: amos, State: constants.StateAccepted, JoinedAt: start},
		{PersonID: alex, State: constants.StateAccepted, JoinedAt: joined},
	}}
	if got := since(c, &an_entities.Viewer{ID: alex}); !got.Equal(joined) {
		t.Errorf("Alex reads from %v, want %v", got, joined)
	}
	if got := since(c, &an_entities.Viewer{ID: amos}); !got.Equal(start) {
		t.Errorf("Amos reads from %v, want %v", got, start)
	}
	if got := since(c, &an_entities.Viewer{ID: 40}); got.Before(time.Now().Add(-time.Minute)) {
		t.Errorf("somebody not in it reads from %v", got)
	}
	c.Direct = true
	if got := since(c, &an_entities.Viewer{ID: alex}); !got.IsZero() {
		t.Errorf("in a chat of two, read from %v, want its beginning", got)
	}
}
