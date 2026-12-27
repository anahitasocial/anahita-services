package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"anahita-libs/servicecalls"
)

func internal(h *Handlers, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.Internal.Routes().ServeHTTP(rec, req)
	return rec
}

func TestAMessageIsTranslatedHereAlone(t *testing.T) {
	h, _, tr, kept := setUp()
	rec := internal(h, servicecalls.TranslationsPath, `{"text":"Sans langue, **merci**","to":"en-CA"}`)
	var got servicecalls.TranslatedText
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusOK || got.From != "fr" || got.Text != "SANS LANGUE, **MERCI**" || got.Provider != "deepl" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if tr.open {
		t.Fatal("a message was said to be open to everybody")
	}
	if len(kept) != 0 {
		t.Fatal("something of a message was kept")
	}
}

func TestAMessagesLanguageMayBeSaid(t *testing.T) {
	h, _, tr, _ := setUp()
	rec := internal(h, servicecalls.TranslationsPath, `{"text":"Bonjour","from":"fr","to":"en"}`)
	if rec.Code != http.StatusOK || tr.texts[0] != "Bonjour" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestMessageRefusals(t *testing.T) {
	for _, c := range []struct {
		name, body string
		status     int
		code       string
	}{
		{"not told", `{"text":"Moin","to":"en"}`, http.StatusUnprocessableEntity, "language_unknown"},
		{"the same language", `{"text":"Sans langue","to":"fr-CA"}`, http.StatusUnprocessableEntity, "same_language"},
		{"a pair nobody has", `{"text":"Sans langue","to":"ja"}`, http.StatusUnprocessableEntity, "pair_unsupported"},
		{"not a language", `{"text":"Sans langue","to":"french"}`, http.StatusBadRequest, ""},
		{"too long", `{"text":"` + strings.Repeat("a", mostText+1) + `","to":"en"}`, http.StatusBadRequest, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, _, _, _ := setUp()
			rec := internal(h, servicecalls.TranslationsPath, c.body)
			if rec.Code != c.status || (c.code != "" && !strings.Contains(rec.Body.String(), `"`+c.code+`"`)) {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, c.status, c.code)
			}
		})
	}
}

func TestMessagesLanguages(t *testing.T) {
	h, _, _, _ := setUp()
	rec := internal(h, servicecalls.LanguagesPath, `{"texts":["Sans langue","Moin","Rechtsanwältin"]}`)
	var got servicecalls.ToldLanguages
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusOK || strings.Join(got.Languages, ",") != "fr,,de" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}

	many := `{"texts":[` + strings.TrimSuffix(strings.Repeat(`"a",`, servicecalls.MostToTell+1), ",") + `]}`
	if rec := internal(h, servicecalls.LanguagesPath, many); rec.Code != http.StatusBadRequest {
		t.Fatalf("too many: got %d", rec.Code)
	}
}
