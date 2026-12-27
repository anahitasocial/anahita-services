package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"translation/data/services"
	"translation/providers"

	libs_constants "anahita-libs/constants"
	"anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	"anahita-libs/validators"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v4"
)

// graph is the graph as a test needs it: the posts, and who may read each.
type graph struct {
	libs_services.GraphNodeGRPCInterface
	posts map[int64]*entities.AnahitaNode
	// readers of each post: 0 is somebody who is not signed in.
	readers map[int64][]int64
}

func (g *graph) Read(id int64) (*entities.AnahitaNode, error) {
	return g.posts[id], nil
}

func (g *graph) FilterVisible(ids []int64, viewer *entities.Viewer) ([]int64, error) {
	var out []int64
	for _, id := range ids {
		for _, reader := range g.readers[id] {
			if reader == viewer.ID {
				out = append(out, id)
			}
		}
	}
	return out, nil
}

func (g *graph) BatchRead(req *libs_services.GraphNodeBatchReadRequest) ([]*entities.AnahitaNode, error) {
	var out []*entities.AnahitaNode
	for _, id := range req.IDs {
		if node, ok := g.posts[id]; ok {
			out = append(out, node)
		}
	}
	return out, nil
}

// detector tells a language by a word in the text, and counts what it was
// asked.
type detector struct{ asked int }

func (d *detector) Language(texts []string, among []string) string {
	d.asked++
	text := strings.Join(texts, " ")
	switch {
	case strings.Contains(text, "Rechtsanwältin"):
		return "de"
	case strings.Contains(text, "Bibliothécaire"), strings.Contains(text, "Sans langue"):
		return "fr"
	}
	return ""
}

type media struct {
	libs_services.MediaGRPCInterface
	files []*entities.PhotoFile
}

func (m *media) BrowsePhotoFiles([]int64) ([]*entities.PhotoFile, error) { return m.files, nil }

// translator says what it was given, and answers each text in capitals.
type translator struct {
	asked int
	open  bool
	texts []string
}

func (t *translator) Languages(context.Context) providers.Languages {
	return providers.Languages{From: []string{"de", "fr"}, To: []string{"en"}}
}

// LocalLanguages: the fake's provider runs here.
func (t *translator) LocalLanguages(ctx context.Context) providers.Languages {
	return t.Languages(ctx)
}

func (t *translator) Translate(_ context.Context, texts []string, from, to string, open bool) (providers.Translated, error) {
	t.asked++
	t.open = open
	t.texts = texts
	if providers.Base(to) != "en" {
		return providers.Translated{}, providers.ErrPair
	}
	out := make([]string, len(texts))
	for i, s := range texts {
		out[i] = strings.ToUpper(s)
	}
	return providers.Translated{Texts: out, Provider: "deepl"}, nil
}

type cache map[string]string

func (c cache) Get(key string) (string, bool, error) { v, ok := c[key]; return v, ok, nil }
func (c cache) Set(key, value string, _ time.Duration) error {
	c[key] = value
	return nil
}

type counter struct{ n int64 }

func (c *counter) Incr(string, time.Duration) (int64, error) { c.n++; return c.n, nil }
func (c *counter) Del(...string) error                       { return nil }

const reader = 7

func setUp() (*Handlers, *graph, *translator, cache) {
	updated := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	g := &graph{
		posts: map[int64]*entities.AnahitaNode{
			1: {ID: 1, Type: libs_constants.NodeMediumNoteEntityType, Language: "fr",
				Body: "Bonjour @amos", Name: "Bonjour", UpdatedAt: updated},
			2: {ID: 2, Type: libs_constants.NodeMediumArticleEntityType, Language: "fr",
				Name: "Le titre", Body: "Le texte", UpdatedAt: updated},
			3: {ID: 3, Type: libs_constants.NodeMediumNoteEntityType, Body: "Sans langue"},
			4: {ID: 4, Type: libs_constants.NodeMediumPhotoEntityType, Language: "fr", UpdatedAt: updated},
			5: {ID: 5, Type: libs_constants.NodeMediumNoteEntityType, Body: "Rien à dire"},
			// Profiles: from another server, saying no language; from
			// here, its owner's own; and one whose words cannot be told.
			10: {ID: 10, Type: "node.actor.activitypub-service.person.v1",
				Body: "Bibliothécaire à **Tycho**", UpdatedAt: updated},
			11: {ID: 11, Type: "node.actor.person-service.person.v1", Language: "en",
				Body: "Rechtsanwältin in Berlin", UpdatedAt: updated},
			12: {ID: 12, Type: "node.actor.person-service.person.v1", Language: "fr",
				Body: "Moin", UpdatedAt: updated},
			13: {ID: 13, Type: "node.actor.group-service.group.v1", Body: "Moin"},
		},
		readers: map[int64][]int64{1: {0, reader}, 2: {reader}, 3: {reader}, 4: {0, reader}, 5: {reader},
			10: {0, reader, 8}, 11: {reader}, 12: {reader}, 13: {reader}},
	}
	tr := &translator{}
	c := cache{}
	h := NewHandlers(&Env{
		Srv: &services.Services{GraphNodeGRPC: g, MediaGRPC: &media{files: []*entities.PhotoFile{
			{Position: 0, AltText: "Un chat"}, {Position: 1}, {Position: 2, AltText: "Un chien"},
		}}},
		Translator: tr,
		Detector:   &detector{},
		Cache:      c,
		Limiter:    &counter{},
	})
	return h, g, tr, c
}

func ask(h *Handlers, body string, viewer *entities.Viewer) *httptest.ResponseRecorder {
	return call(h.Translations.Translate, http.MethodPost, "/translations", body, viewer)
}

func call(route echo.HandlerFunc, method, target, body string, viewer *entities.Viewer) *httptest.ResponseRecorder {
	e := echo.New()
	e.Validator = validators.NewRequestValidator(validator.New())
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	if viewer != nil {
		c.Set(libs_constants.ViewerContextKey, viewer)
	}
	route(c)
	return rec
}

func signedIn() *entities.Viewer {
	v := entities.NewViewer()
	v.ID = reader
	v.Authenticated = true
	v.Scopes = []string{libs_constants.OAuthScopeMediaRead}
	return v
}

func TestANoteIsTranslatedAndKept(t *testing.T) {
	h, _, tr, kept := setUp()
	rec := ask(h, `{"post_id":1,"language":"en-ca"}`, signedIn())
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	var got Translation
	json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Content != "BONJOUR @amos" || got.Title != "" || got.Language != "en-CA" || got.From != "fr" ||
		got.Provider != "deepl" {
		t.Fatalf("got %+v", got)
	}
	if !tr.open {
		t.Fatal("a public post was not said to be open to everybody")
	}
	if len(kept) != 1 {
		t.Fatal("the translation was not kept")
	}

	ask(h, `{"post_id":1,"language":"en-CA"}`, signedIn())
	if tr.asked != 1 {
		t.Fatal("a kept translation was made again")
	}
}

func TestAPostForSomeIsNotOpen(t *testing.T) {
	h, _, tr, _ := setUp()
	rec := ask(h, `{"post_id":2,"language":"en"}`, signedIn())
	if rec.Code != http.StatusOK || tr.open {
		t.Fatalf("got %d, open %v", rec.Code, tr.open)
	}
	var got Translation
	json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Title != "LE TITRE" || got.Content != "LE TEXTE" {
		t.Fatalf("got %+v", got)
	}
}

func TestAMembersOnlyServerSendsNothingOut(t *testing.T) {
	h, _, tr, _ := setUp()
	h.Translations.MembersOnly = true
	ask(h, `{"post_id":1,"language":"en"}`, signedIn())
	if tr.open {
		t.Fatal("a post on a members-only server was said to be open to everybody")
	}
}

func TestPicturesDescriptions(t *testing.T) {
	h, _, _, _ := setUp()
	rec := ask(h, `{"post_id":4,"language":"en"}`, signedIn())
	var got Translation
	json.Unmarshal(rec.Body.Bytes(), &got)
	if len(got.AltTexts) != 2 || got.AltTexts[1] != (AltText{Position: 2, AltText: "UN CHIEN"}) {
		t.Fatalf("got %d %+v", rec.Code, got)
	}
}

func TestRefusals(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		viewer *entities.Viewer
		status int
		code   string
	}{
		{"nobody signed in", `{"post_id":1,"language":"en"}`, nil, http.StatusUnauthorized, ""},
		{"a post one may not read", `{"post_id":2,"language":"en"}`, func() *entities.Viewer {
			v := signedIn()
			v.ID = 8
			return v
		}(), http.StatusNotFound, ""},
		{"no such post", `{"post_id":99,"language":"en"}`, signedIn(), http.StatusNotFound, ""},
		{"not a language", `{"post_id":1,"language":"english"}`, signedIn(), http.StatusBadRequest, "language_invalid"},
		{"a post whose language cannot be told", `{"post_id":5,"language":"en"}`, signedIn(), http.StatusUnprocessableEntity, "language_unknown"},
		{"the same language", `{"post_id":1,"language":"fr-CA"}`, signedIn(), http.StatusUnprocessableEntity, "same_language"},
		{"a pair nobody has", `{"post_id":1,"language":"de"}`, signedIn(), http.StatusUnprocessableEntity, "pair_unsupported"},
		{"no scope", `{"post_id":1,"language":"en"}`, func() *entities.Viewer {
			v := signedIn()
			v.Scopes = nil
			return v
		}(), http.StatusForbidden, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, _, _, _ := setUp()
			rec := ask(h, c.body, c.viewer)
			if rec.Code != c.status || (c.code != "" && !strings.Contains(rec.Body.String(), `"`+c.code+`"`)) {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, c.status, c.code)
			}
		})
	}
}

func TestTooMany(t *testing.T) {
	h, _, _, _ := setUp()
	h.Translations.Limiter = &counter{n: translateLimit.Max}
	if rec := ask(h, `{"post_id":1,"language":"en"}`, signedIn()); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("got %d", rec.Code)
	}
}
