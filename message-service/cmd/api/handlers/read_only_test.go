package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	an_constants "anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	"anahita-libs/servicecalls"
	"anahita-libs/validators"
	"message/constants"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v4"
)

// THE RULE THIS GUARDS: a chat on Bluesky is read here and written in
// Bluesky's app, until what is written here goes to Bluesky: nothing is
// written, reacted to, deleted or changed in it, and each is refused as
// such (409 `bluesky`), so that nothing looks sent that never left; what
// changes only the viewer's own view, as reading it, still does.
func TestABlueskyChatIsReadOnlyHere(t *testing.T) {
	b := newBskyTest(t)
	b.settings.allow[naomiHere] = constants.AllowAnyone
	got, _ := b.add(servicecalls.BlueskyMessage{Reader: naomiHere, People: []int64{holdenBsky}, AuthorID: holdenBsky,
		Text: "Hello"})
	b.chats.chats[got.ChatID].Followers[0].Role = constants.RoleAdmin

	ask := func(do func(echo.Context) error, method, body string, names, values []string) *httptest.ResponseRecorder {
		t.Helper()
		e := echo.New()
		e.Validator = validators.NewRequestValidator(validator.New())
		req := httptest.NewRequest(method, "/", strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetParamNames(names...)
		c.SetParamValues(values...)
		viewer := an_entities.NewViewer()
		viewer.ID = naomiHere
		c.Set(an_constants.ViewerContextKey, viewer)
		_ = do(c)
		return rec
	}
	chat := "1"
	message := "1"
	env := b.h.Env
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"write":       ask((&MessageHandler{Env: env}).Add, http.MethodPost, `{"text":"Hi"}`, []string{"id"}, []string{chat}),
		"delete":      ask((&MessageHandler{Env: env}).Delete, http.MethodDelete, "", []string{"id", "message_id"}, []string{chat, message}),
		"react":       ask((&ReactionHandler{Env: env}).Add, http.MethodPut, `{"emoji":"👍"}`, []string{"id", "message_id"}, []string{chat, message}),
		"unreact":     ask((&ReactionHandler{Env: env}).Delete, http.MethodDelete, "", []string{"id", "message_id"}, []string{chat, message}),
		"rename":      ask((&ChatHandler{Env: env}).Edit, http.MethodPatch, `{"name":"Rocinante"}`, []string{"id"}, []string{chat}),
		"add someone": ask((&ChatHandler{Env: env}).FollowersAdd, http.MethodPost, `{"people":[20]}`, []string{"id"}, []string{chat}),
	} {
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), RefusedBluesky) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if len(b.chats.messages) != 1 {
		t.Errorf("%d messages, want the one from Bluesky", len(b.chats.messages))
	}
	// Reading it is the viewer's own.
	if rec := ask((&ChatHandler{Env: env}).MarkRead, http.MethodPost, `{}`, []string{"id"}, []string{chat}); rec.Code == http.StatusConflict {
		t.Errorf("reading it refused: %d", rec.Code)
	}
}
