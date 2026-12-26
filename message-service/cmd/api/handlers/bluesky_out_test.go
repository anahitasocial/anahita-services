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
// is not done here, and is refused as such (409 `bluesky`): its people,
// its name, reactions; and a message there is removed, never deleted, for
// Bluesky deletes for its writer alone.
func TestWhatBlueskyManagesIsNotDoneHere(t *testing.T) {
	b, _, ask := blueskyChatHere(t)
	env := b.h.Env
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"delete":      ask((&MessageHandler{Env: env}).Delete, http.MethodDelete, "", "1"),
		"react":       ask((&ReactionHandler{Env: env}).Add, http.MethodPut, `{"emoji":"👍"}`, "1"),
		"unreact":     ask((&ReactionHandler{Env: env}).Delete, http.MethodDelete, "", "1"),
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

	if rec := ask((&ChatHandler{Env: env}).Leave, http.MethodPost, ""); rec.Code != http.StatusNoContent {
		t.Errorf("left: %d", rec.Code)
	}
	if got := bluesky.told(t); got.Action != servicecalls.BlueskyLeave {
		t.Errorf("told %+v", got)
	}
}
