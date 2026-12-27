package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	an_constants "anahita-libs/constants"
	"anahita-libs/crypt"
	an_entities "anahita-libs/data/entities"
	"anahita-libs/servicecalls"
	"anahita-libs/validators"
	"message/config"
	"message/constants"
	"message/data/entities"
	"message/seal"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v4"
)

// fakeTranslator is translation-service: French it can tell and
// translate, into capitals; anything else it cannot tell.
type fakeTranslator struct {
	told   int
	down   bool
	asked  []servicecalls.TextToTranslate
	refuse string
}

func (f *fakeTranslator) Translate(_ context.Context, _ string, asked servicecalls.TextToTranslate) (servicecalls.TranslatedText, error) {
	f.asked = append(f.asked, asked)
	if f.down {
		return servicecalls.TranslatedText{}, servicecalls.ErrFailed
	}
	if f.refuse != "" {
		return servicecalls.TranslatedText{}, &servicecalls.TranslationRefused{Code: f.refuse}
	}
	return servicecalls.TranslatedText{Text: strings.ToUpper(asked.Text), From: "fr", Provider: "bergamot"}, nil
}

func (f *fakeTranslator) Languages(_ context.Context, _ string, texts []string) ([]string, error) {
	f.told++
	if f.down {
		return nil, errors.New("down")
	}
	out := make([]string, len(texts))
	for i, text := range texts {
		if strings.Contains(text, "traduire") {
			out[i] = "fr"
		}
	}
	return out, nil
}

const naomiT, amosT = 10, 20

// translatingChat is a chat of two, Naomi and Amos: 1 Naomi's in English,
// 2 Amos's in French, 3 Amos's sharing a post with no words.
func translatingChat(t *testing.T) (*Env, *fakeTranslator) {
	t.Helper()
	server, err := crypt.NewLocalCrypt("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	keys := seal.NewKeyring(server)
	sealed, version, key, err := keys.New()
	if err != nil {
		t.Fatal(err)
	}
	c := &entities.Chat{ID: 1, Direct: true, SealedKey: sealed, KeyVersion: version, Followers: []*entities.Follower{
		{PersonID: naomiT, State: constants.StateAccepted},
		{PersonID: amosT, State: constants.StateAccepted},
	}}
	repo := &stored{c: c}
	for i, m := range []struct {
		author int64
		body   entities.Body
	}{
		{naomiT, entities.Body{Text: "Your message arrived nice and clear"}},
		{amosT, entities.Body{Text: "Pourriez-vous traduire ce message ?"}},
		{amosT, entities.Body{Post: &entities.SharedPost{ID: 5, Type: "note"}}},
	} {
		body, err := seal.Seal(key, c.ID, m.author, m.body)
		if err != nil {
			t.Fatal(err)
		}
		repo.messages = append(repo.messages, &entities.Message{
			ID: int64(i + 1), ChatID: c.ID, AuthorID: m.author, Body: body, CreatedAt: time.Now(),
		})
	}
	tr := &fakeTranslator{}
	return &Env{Chats: repo, Keys: keys, Translator: tr, Config: &config.Config{TranslationHost: "translation-service"}}, tr
}

func askTranslation(env *Env, viewerID, messageID int64, body string) *httptest.ResponseRecorder {
	e := echo.New()
	e.Validator = validators.NewRequestValidator(validator.New())
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("id", "message_id")
	c.SetParamValues("1", fmt.Sprint(messageID))
	viewer := an_entities.NewViewer()
	viewer.ID = viewerID
	c.Set(an_constants.ViewerContextKey, viewer)
	_ = (&MessageHandler{Env: env}).Translate(c)
	return rec
}

// THE RULE THIS GUARDS: a message is translated for somebody in the chat,
// of a message they read, by what translation-service runs here; its
// language as told before goes with it.
func TestAMessageIsTranslatedForWhoeverReadsIt(t *testing.T) {
	env, tr := translatingChat(t)
	viewer := an_entities.NewViewer()
	viewer.ID = naomiT
	env.addLanguages(context.Background(), viewer, []*MessageResponse{{ID: 2, AuthorID: amosT, Text: "Pourriez-vous traduire ce message ?"}})

	rec := askTranslation(env, naomiT, 2, `{"language":"en-CA"}`)
	var got MessageTranslation
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusOK || got.Text != "POURRIEZ-VOUS TRADUIRE CE MESSAGE ?" || got.From != "fr" ||
		got.Provider != "bergamot" || got.MessageID != 2 || got.Language != "en-CA" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if len(tr.asked) != 1 || tr.asked[0].From != "fr" || tr.asked[0].To != "en-CA" {
		t.Fatalf("asked %+v", tr.asked)
	}
}

func TestMessageTranslationRefusals(t *testing.T) {
	for _, c := range []struct {
		name    string
		viewer  int64
		message int64
		body    string
		refuse  string
		down    bool
		status  int
		code    string
	}{
		{"somebody not in the chat", 30, 2, `{"language":"en"}`, "", false, http.StatusNotFound, ""},
		{"no such message", naomiT, 99, `{"language":"en"}`, "", false, http.StatusNotFound, ""},
		{"no words", naomiT, 3, `{"language":"en"}`, "", false, http.StatusUnprocessableEntity, "pair_unsupported"},
		{"no language", naomiT, 2, `{}`, "", false, http.StatusBadRequest, ""},
		{"refused", naomiT, 2, `{"language":"fr"}`, "same_language", false, http.StatusUnprocessableEntity, "same_language"},
		{"translation-service down", naomiT, 2, `{"language":"en"}`, "", true, http.StatusServiceUnavailable, "unavailable"},
	} {
		t.Run(c.name, func(t *testing.T) {
			env, tr := translatingChat(t)
			tr.refuse, tr.down = c.refuse, c.down
			rec := askTranslation(env, c.viewer, c.message, c.body)
			if rec.Code != c.status || (c.code != "" && !strings.Contains(rec.Body.String(), `"`+c.code+`"`)) {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, c.status, c.code)
			}
		})
	}
}

// THE RULE THIS GUARDS: the others' messages say their language, asked
// once for each; one's own and those with no words are not asked about;
// and when translation-service does not answer, it is left alone a while.
func TestMessagesSayTheirLanguage(t *testing.T) {
	env, tr := translatingChat(t)
	viewer := an_entities.NewViewer()
	viewer.ID = naomiT
	page := func() []*MessageResponse {
		return []*MessageResponse{
			{ID: 1, AuthorID: naomiT, Text: "Your message arrived nice and clear"},
			{ID: 2, AuthorID: amosT, Text: "Pourriez-vous traduire ce message ?"},
			{ID: 3, AuthorID: amosT},
			{ID: 4, AuthorID: amosT, Text: "ok"},
		}
	}
	data := page()
	env.addLanguages(context.Background(), viewer, data)
	if data[0].Language != "" || data[1].Language != "fr" || data[3].Language != "" || tr.told != 1 {
		t.Fatalf("got %+v, told %d", data, tr.told)
	}
	data = page()
	env.addLanguages(context.Background(), viewer, data)
	if data[1].Language != "fr" || tr.told != 1 {
		t.Fatalf("asked again: told %d", tr.told)
	}

	down, dtr := translatingChat(t)
	dtr.down = true
	down.addLanguages(context.Background(), viewer, page())
	down.addLanguages(context.Background(), viewer, page())
	if dtr.told != 1 {
		t.Fatalf("asked %d times while down, want 1", dtr.told)
	}
}
