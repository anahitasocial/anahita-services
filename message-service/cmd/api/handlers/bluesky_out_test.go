package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	an_constants "anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	"anahita-libs/servicecalls"
	"anahita-libs/validators"
	"message/config"
	"message/constants"
	"message/data/entities"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v4"
)

// fakeBluesky is atproto-service: what it was asked to send and do, and
// what it answers.
type fakeBluesky struct {
	sent []servicecalls.BlueskySend
	// Why it does not send; "" sends.
	refuse string
	down   bool
	done   chan servicecalls.BlueskyChatAction
	// What it says of a chat of two on Bluesky.
	convo servicecalls.BlueskyConvo
	asked []servicecalls.BlueskyConvoAsked
}

func (f *fakeBluesky) ReadBlueskyConvo(_ context.Context, _ string, asked servicecalls.BlueskyConvoAsked) (servicecalls.BlueskyConvo, error) {
	f.asked = append(f.asked, asked)
	if f.down {
		return servicecalls.BlueskyConvo{}, servicecalls.ErrFailed
	}
	if !asked.Begin {
		return servicecalls.BlueskyConvo{Refused: f.convo.Refused}, nil
	}
	return f.convo, nil
}

func (s *bskyChats) Delete(_ context.Context, chatID int64) error {
	delete(s.chats, chatID)
	kept := s.messages[:0]
	for _, m := range s.messages {
		if m.ChatID != chatID {
			kept = append(kept, m)
		}
	}
	s.messages = kept
	return nil
}

func (f *fakeBluesky) AddBlueskySend(_ context.Context, host string, m servicecalls.BlueskySend) (servicecalls.BlueskySent, error) {
	if host != "atproto-service" {
		return servicecalls.BlueskySent{}, fmt.Errorf("asked %q", host)
	}
	if f.down {
		return servicecalls.BlueskySent{}, servicecalls.ErrFailed
	}
	if f.refuse == "" {
		f.sent = append(f.sent, m)
	}
	return servicecalls.BlueskySent{Refused: f.refuse}, nil
}

func (f *fakeBluesky) AddBlueskyChatAction(_ context.Context, _ string, action servicecalls.BlueskyChatAction) error {
	f.done <- action
	return nil
}

// told is the next thing said to Bluesky beside an answer.
func (f *fakeBluesky) told(t *testing.T) servicecalls.BlueskyChatAction {
	t.Helper()
	select {
	case action := <-f.done:
		return action
	case <-time.After(2 * time.Second):
		t.Fatal("Bluesky was not told")
		return servicecalls.BlueskyChatAction{}
	}
}

func (s *bskyChats) DeleteMessage(_ context.Context, m *entities.Message) error {
	for i, each := range s.messages {
		if each.ID == m.ID {
			s.messages = append(s.messages[:i], s.messages[i+1:]...)
			return nil
		}
	}
	return errors.New("no such message")
}

func (s *bskyChats) BrowseReactions(context.Context, int64, []int64) ([]*entities.Reaction, error) {
	return nil, nil
}

func (s *bskyChats) MessagesIn(_ context.Context, _, _ int64, ids []int64) ([]*entities.Message, error) {
	var found []*entities.Message
	for _, m := range s.messages {
		for _, id := range ids {
			if m.ID == id {
				found = append(found, m)
			}
		}
	}
	return found, nil
}

// blueskyChatHere is Naomi, here, in a chat on Bluesky with Holden, begun
// by his message; and a way to ask as her.
func blueskyChatHere(t *testing.T) (*bskyTest, *fakeBluesky, func(func(echo.Context) error, string, string, ...string) *httptest.ResponseRecorder) {
	b := newBskyTest(t)
	b.settings.allow[naomiHere] = constants.AllowAnyone
	got, code := b.add(servicecalls.BlueskyMessage{Reader: naomiHere, People: []int64{holdenBsky}, AuthorID: holdenBsky,
		Text: "Hello"})
	if code != http.StatusOK {
		t.Fatalf("begun: %d", code)
	}
	bluesky := &fakeBluesky{done: make(chan servicecalls.BlueskyChatAction, 8)}
	b.h.Env.Bluesky = bluesky
	b.h.Env.Config = &config.Config{AtprotoHost: "atproto-service"}

	ask := func(do func(echo.Context) error, method, body string, params ...string) *httptest.ResponseRecorder {
		t.Helper()
		e := echo.New()
		e.Validator = validators.NewRequestValidator(validator.New())
		req := httptest.NewRequest(method, "/", strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		names, values := []string{"id"}, []string{fmt.Sprint(got.ChatID)}
		if len(params) > 0 {
			names, values = append(names, "message_id"), append(values, params[0])
		}
		c.SetParamNames(names...)
		c.SetParamValues(values...)
		viewer := an_entities.NewViewer()
		viewer.ID = naomiHere
		c.Set(an_constants.ViewerContextKey, viewer)
		_ = do(c)
		return rec
	}
	return b, bluesky, ask
}

// THE RULE THIS GUARDS: what Bluesky's app manages in a chat on Bluesky
// is not done here, and is refused as such (409 `bluesky`): its people
// and its name; and a message there is removed, never deleted, for
// Bluesky deletes for its writer alone. Reactions are done here, and said
// to Bluesky (reactions_remote_test.go).
func TestWhatBlueskyManagesIsNotDoneHere(t *testing.T) {
	b, _, ask := blueskyChatHere(t)
	env := b.h.Env
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"delete":      ask((&MessageHandler{Env: env}).Delete, http.MethodDelete, "", "1"),
		"rename":      ask((&ChatHandler{Env: env}).Edit, http.MethodPatch, `{"name":"Rocinante"}`),
		"add someone": ask((&ChatHandler{Env: env}).FollowersAdd, http.MethodPost, `{"people":[20]}`),
	} {
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"`+RefusedBluesky+`"`) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if len(b.chats.messages) != 1 {
		t.Errorf("%d messages, want the one from Bluesky", len(b.chats.messages))
	}
}

// THE RULE THIS GUARDS: a message written here in a chat on Bluesky goes
// there, as its author's account, in answer to the message it answers;
// one that does not go is not kept, and its author is told why: no
// account that allows messages (409), Bluesky's refusal (403), too long
// (422), or Bluesky out of reach (502).
func TestAMessageInABlueskyChatGoesThereOrIsNotKept(t *testing.T) {
	b, bluesky, ask := blueskyChatHere(t)
	write := (&MessageHandler{Env: b.h.Env}).Add

	rec := ask(write, http.MethodPost, `{"text":"Coming aboard.","reply_to":1}`)
	if rec.Code != http.StatusCreated || len(bluesky.sent) != 1 {
		t.Fatalf("written: %d %s, sent %d", rec.Code, rec.Body.String(), len(bluesky.sent))
	}
	sent := bluesky.sent[0]
	if sent.Text != "Coming aboard." || sent.ReplyTo != 1 || sent.AuthorID != naomiHere || sent.MessageID != 2 {
		t.Errorf("sent %+v", sent)
	}
	if len(b.chats.messages) != 2 {
		t.Errorf("%d kept, want 2", len(b.chats.messages))
	}

	for refused, want := range map[string]struct {
		status int
		code   string
	}{
		servicecalls.BlueskyNoAccount: {http.StatusConflict, RefusedBlueskyAccount},
		servicecalls.BlueskyRefused:   {http.StatusForbidden, RefusedCannotMessage},
		servicecalls.BlueskyTooLong:   {http.StatusUnprocessableEntity, RefusedLength},
		"down":                        {http.StatusBadGateway, RefusedNotSent},
	} {
		bluesky.refuse, bluesky.down = refused, refused == "down"
		rec := ask(write, http.MethodPost, `{"text":"Anyone?"}`)
		if rec.Code != want.status || !strings.Contains(rec.Body.String(), `"`+want.code+`"`) {
			t.Errorf("%s: %d %s", refused, rec.Code, rec.Body.String())
		}
	}
	if len(b.chats.messages) != 2 || len(bluesky.sent) != 1 {
		t.Errorf("kept %d, sent %d, after none went", len(b.chats.messages), len(bluesky.sent))
	}
}

// THE RULE THIS GUARDS: in a chat on Bluesky any message, one's own too,
// is removed from one's own view, and Bluesky is told, as it is of a chat
// read, accepted, declined or left: each done here first, whatever
// Bluesky answers.
func TestWhatIsDoneInABlueskyChatIsSaidToBluesky(t *testing.T) {
	b, bluesky, ask := blueskyChatHere(t)
	env := b.h.Env
	chatID := b.chats.messages[0].ChatID

	if rec := ask((&MessageHandler{Env: env}).Add, http.MethodPost, `{"text":"Mine"}`); rec.Code != http.StatusCreated {
		t.Fatalf("written: %d", rec.Code)
	}
	if rec := ask((&MessageHandler{Env: env}).Remove, http.MethodPost, "", "2"); rec.Code != http.StatusNoContent {
		t.Errorf("removing her own: %d", rec.Code)
	}
	if got := bluesky.told(t); got.Action != servicecalls.BlueskyRemove || got.MessageID != 2 || got.PersonID != naomiHere || got.ChatID != chatID {
		t.Errorf("told %+v", got)
	}
	if !b.chats.removed[[2]int64{naomiHere, 2}] {
		t.Error("not removed here")
	}

	b.chats.chats[chatID].LastMessageID = 2
	if rec := ask((&ChatHandler{Env: env}).MarkRead, http.MethodPost, `{"message_id":2}`); rec.Code != http.StatusNoContent {
		t.Errorf("read: %d", rec.Code)
	}
	if got := bluesky.told(t); got.Action != servicecalls.BlueskyRead || got.MessageID != 2 {
		t.Errorf("told %+v", got)
	}

	// Mark all as read: as far as each chat's newest message.
	b.chats.chats[chatID].LastMessageID = 3
	if rec := ask((&ChatHandler{Env: env}).MarkAllRead, http.MethodPost, ""); rec.Code != http.StatusNoContent {
		t.Errorf("all read: %d", rec.Code)
	}
	if got := bluesky.told(t); got.Action != servicecalls.BlueskyRead || got.MessageID != 3 {
		t.Errorf("told %+v", got)
	}
	if got := b.chats.read[[2]int64{chatID, naomiHere}]; got != 3 {
		t.Errorf("read as far as %d", got)
	}

	if rec := ask((&ChatHandler{Env: env}).Leave, http.MethodPost, ""); rec.Code != http.StatusNoContent {
		t.Errorf("left: %d", rec.Code)
	}
	if got := bluesky.told(t); got.Action != servicecalls.BlueskyLeave {
		t.Errorf("told %+v", got)
	}
}

// THE RULE THIS GUARDS: somebody on Bluesky is written to from here in a
// chat of two with the viewer alone, if Bluesky lets the viewer's own
// account write to them, which a profile asks too: in the chat there is
// between them already, or in a new one, kept as theirs on Bluesky, which
// is not kept when its first message does not go there.
func TestAChatWithSomebodyOnBlueskyBeginsHere(t *testing.T) {
	b, bluesky, ask := blueskyChatHere(t)
	env := b.h.Env
	begin := (&ChatHandler{Env: env}).Add
	existing := b.chats.messages[0].ChatID

	// Drummer, whom Naomi has no chat with yet.
	bluesky.convo = servicecalls.BlueskyConvo{ConvoID: "convo-drummer"}
	rec := ask(begin, http.MethodPost, fmt.Sprintf(`{"people":[%d],"text":"Free to talk?"}`, drummerBsky))
	if rec.Code != http.StatusCreated {
		t.Fatalf("begun: %d %s", rec.Code, rec.Body.String())
	}
	if len(bluesky.sent) != 1 || bluesky.sent[0].ConvoID != "convo-drummer" || bluesky.sent[0].Text != "Free to talk?" {
		t.Errorf("sent %+v", bluesky.sent)
	}
	var begun *entities.Chat
	for _, chat := range b.chats.chats {
		if chat.ID != existing {
			begun = chat
		}
	}
	if begun == nil || begun.Network != constants.NetworkATProto || !begun.Direct ||
		begun.Follower(drummerBsky) == nil || !begun.Follower(drummerBsky).Remote {
		t.Fatalf("the chat: %+v", begun)
	}

	// Holden, whom she has one with: written in it.
	bluesky.convo = servicecalls.BlueskyConvo{ConvoID: "convo-holden", ChatID: existing}
	if rec := ask(begin, http.MethodPost, fmt.Sprintf(`{"people":[%d],"text":"Again"}`, holdenBsky)); rec.Code != http.StatusOK {
		t.Errorf("written in the one there is: %d %s", rec.Code, rec.Body.String())
	}
	if len(b.chats.chats) != 2 || bluesky.sent[1].ChatID != existing || bluesky.sent[1].ConvoID != "" {
		t.Errorf("%d chats, sent %+v", len(b.chats.chats), bluesky.sent[1])
	}

	// A first message Bluesky does not take: no chat kept.
	bluesky.convo = servicecalls.BlueskyConvo{ConvoID: "convo-amos"}
	bluesky.refuse = servicecalls.BlueskyRefused
	if rec := ask(begin, http.MethodPost, fmt.Sprintf(`{"people":[%d],"text":"Hello"}`, drummerBsky+1)); rec.Code != http.StatusForbidden {
		t.Errorf("refused: %d %s", rec.Code, rec.Body.String())
	}
	if len(b.chats.chats) != 2 {
		t.Errorf("%d chats kept, want 2", len(b.chats.chats))
	}
	bluesky.refuse = ""

	// Nobody else beside them.
	if rec := ask(begin, http.MethodPost, fmt.Sprintf(`{"people":[%d,%d],"text":"All of us"}`, holdenBsky, amosHere)); rec.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(rec.Body.String(), RefusedBlueskyAlone) {
		t.Errorf("with somebody else: %d %s", rec.Code, rec.Body.String())
	}

	// Whether Bluesky lets her write to them, as a profile asks.
	read := func(id int64) string {
		e := echo.New()
		e.Validator = validators.NewRequestValidator(validator.New())
		rec := httptest.NewRecorder()
		c := e.NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
		c.SetParamNames("id")
		c.SetParamValues(fmt.Sprint(id))
		viewer := an_entities.NewViewer()
		viewer.ID = naomiHere
		c.Set(an_constants.ViewerContextKey, viewer)
		_ = (&PersonHandler{Env: env}).Read(c)
		return strings.TrimSpace(rec.Body.String())
	}
	bluesky.convo = servicecalls.BlueskyConvo{}
	if got := read(drummerBsky); got != `{"may":true}` {
		t.Errorf("may: %s", got)
	}
	bluesky.convo.Refused = servicecalls.BlueskyRefused
	if got := read(drummerBsky); got != `{"may":false}` {
		t.Errorf("refused by Bluesky: %s", got)
	}
	if last := bluesky.asked[len(bluesky.asked)-1]; last.Begin || last.PersonID != naomiHere || last.WithID != drummerBsky {
		t.Errorf("asked %+v", last)
	}
}

func (c *bskyChoices) Allows(ctx context.Context, ids []int64) (map[int64]string, error) {
	allows := map[int64]string{}
	for _, id := range ids {
		allow, err := c.Allow(ctx, id)
		if err != nil {
			return nil, err
		}
		allows[id] = allow
	}
	return allows, nil
}

func (s *bskyChats) Direct(_ context.Context, network string, a, b int64) (*entities.Chat, error) {
	for _, chat := range s.chats {
		if chat.Network == network && chat.Direct && chat.Follower(a) != nil && chat.Follower(b) != nil {
			return chat, nil
		}
	}
	return nil, nil
}

// THE RULE THIS GUARDS: the chat of two with somebody on Bluesky is found
// by them, as with anybody, so that a profile's Message opens it.
func TestTheChatWithSomebodyOnBlueskyIsFoundByThem(t *testing.T) {
	b, _, _ := blueskyChatHere(t)
	e := echo.New()
	e.Validator = validators.NewRequestValidator(validator.New())
	rec := httptest.NewRecorder()
	c := e.NewContext(httptest.NewRequest(http.MethodGet, fmt.Sprintf("/?with=%d", holdenBsky), nil), rec)
	viewer := an_entities.NewViewer()
	viewer.ID = naomiHere
	c.Set(an_constants.ViewerContextKey, viewer)
	_ = (&ChatHandler{Env: b.h.Env}).Browse(c)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total": 1`) && !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}
