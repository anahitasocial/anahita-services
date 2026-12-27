package providers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// stub is a provider that says what it was asked.
type stub struct {
	name      string
	local     bool
	languages Languages
	err       error
	asked     int
}

func (s *stub) Name() string { return s.name }
func (s *stub) Local() bool  { return s.local }
func (s *stub) Languages(context.Context) (Languages, error) {
	return s.languages, nil
}
func (s *stub) Translate(_ context.Context, texts []string, _, _ string) ([]string, error) {
	s.asked++
	if s.err != nil {
		return nil, s.err
	}
	out := make([]string, len(texts))
	for i, t := range texts {
		out[i] = s.name + ":" + t
	}
	return out, nil
}

var frEn = Languages{From: []string{"fr", "en"}, To: []string{"fr", "en"}}

func TestTheFirstThatCanTranslates(t *testing.T) {
	first := &stub{name: "bergamot", local: true, languages: frEn}
	second := &stub{name: "deepl", languages: frEn}
	got, err := NewChain(first, second).Translate(context.Background(), []string{"Bonjour"}, "fr", "en-CA", true)
	if err != nil || got.Provider != "bergamot" || got.Texts[0] != "bergamot:Bonjour" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if second.asked != 0 {
		t.Fatal("the second was asked though the first answered")
	}
}

func TestTheNextIsTriedWhenOneFails(t *testing.T) {
	for _, why := range []error{ErrQuota, ErrBusy, ErrDown} {
		first := &stub{name: "deepl", languages: frEn, err: why}
		second := &stub{name: "bergamot", local: true, languages: frEn}
		got, err := NewChain(first, second).Translate(context.Background(), []string{"Bonjour"}, "fr", "en", true)
		if err != nil || got.Provider != "bergamot" {
			t.Fatalf("after %v: got %+v, %v", why, got, err)
		}
	}
}

func TestAPostNotOpenToEverybodyStaysHere(t *testing.T) {
	deepl := &stub{name: "deepl", languages: frEn}
	_, err := NewChain(deepl).Translate(context.Background(), []string{"Bonjour"}, "fr", "en", false)
	if !errors.Is(err, ErrPair) || deepl.asked != 0 {
		t.Fatalf("a post for followers went to DeepL: %v, asked %d", err, deepl.asked)
	}
}

func TestAPairNobodyHas(t *testing.T) {
	_, err := NewChain(&stub{name: "deepl", languages: frEn}).
		Translate(context.Background(), []string{"x"}, "fa", "en", true)
	if !errors.Is(err, ErrPair) {
		t.Fatalf("got %v, want ErrPair", err)
	}
}

func TestAllDown(t *testing.T) {
	_, err := NewChain(&stub{name: "deepl", languages: frEn, err: ErrDown}).
		Translate(context.Background(), []string{"x"}, "fr", "en", true)
	if !errors.Is(err, ErrDown) {
		t.Fatalf("got %v, want ErrDown", err)
	}
}

func TestLanguagesTogether(t *testing.T) {
	a := &stub{name: "a", languages: Languages{From: []string{"fr"}, To: []string{"en"}}}
	b := &stub{name: "b", languages: Languages{From: []string{"de", "fr"}, To: []string{"en", "es"}}}
	got := NewChain(a, b).Languages(context.Background())
	want := Languages{From: []string{"de", "fr"}, To: []string{"en", "es"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestDeepLTargets(t *testing.T) {
	has := []string{"DE", "EN-GB", "EN-US", "ES", "ES-419", "FR", "PT-BR", "PT-PT", "ZH-HANS", "ZH-HANT"}
	cases := map[string]string{
		"en": "EN-US", "en-US": "EN-US", "en-CA": "EN-GB", "en-GB": "EN-GB",
		"pt": "PT-BR", "pt-BR": "PT-BR", "pt-PT": "PT-PT",
		"zh": "ZH-HANS", "zh-TW": "ZH-HANT",
		"es": "ES", "es-419": "ES-419", "es-MX": "ES-419", "es-ES": "ES",
		"fr-FR": "FR", "de-DE": "DE", "fa": "",
	}
	for tag, want := range cases {
		if got := deeplTarget(tag, has); got != want {
			t.Errorf("%s: got %q, want %q", tag, got, want)
		}
	}
	if got := deeplTarget("es-MX", []string{"ES"}); got != "ES" {
		t.Errorf("without ES-419: got %q", got)
	}
}

func TestDeepL(t *testing.T) {
	var asked map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "DeepL-Auth-Key k:fx" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch {
		case r.URL.Path == "/v2/languages" && r.URL.Query().Get("type") == "source":
			w.Write([]byte(`[{"language":"FR"},{"language":"EN"}]`))
		case r.URL.Path == "/v2/languages":
			w.Write([]byte(`[{"language":"FR"},{"language":"EN-GB"},{"language":"EN-US"}]`))
		case r.URL.Path == "/v2/translate":
			json.NewDecoder(r.Body).Decode(&asked)
			texts := asked["text"].([]any)
			var out []string
			for _, t := range texts {
				out = append(out, `{"text":"EN `+t.(string)+`"}`)
			}
			w.Write([]byte(`{"translations":[` + strings.Join(out, ",") + `]}`))
		}
	}))
	defer server.Close()

	d := NewDeepL("k:fx", server.URL)
	languages, err := d.Languages(context.Background())
	if err != nil || !languages.Has("fr", "en-CA") {
		t.Fatalf("languages %+v, %v", languages, err)
	}

	got, err := d.Translate(context.Background(), []string{"un", "deux"}, "fr", "en-CA")
	if err != nil || !reflect.DeepEqual(got, []string{"EN un", "EN deux"}) {
		t.Fatalf("got %q, %v", got, err)
	}
	if asked["source_lang"] != "FR" || asked["target_lang"] != "EN-GB" || asked["tag_handling"] != "html" {
		t.Fatalf("asked %v", asked)
	}
}

func TestDeepLQuota(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/languages" {
			w.Write([]byte(`[{"language":"FR"},{"language":"EN-US"}]`))
			return
		}
		w.WriteHeader(456)
	}))
	defer server.Close()

	_, err := NewDeepL("k", server.URL).Translate(context.Background(), []string{"un"}, "fr", "en")
	if !errors.Is(err, ErrQuota) {
		t.Fatalf("got %v, want ErrQuota", err)
	}
}

func TestTheKeySaysWhichAddress(t *testing.T) {
	if NewDeepL("abc:fx", "").base != deeplFree || NewDeepL("abc", "").base != deeplPaid {
		t.Fatal("a free key goes to the free address, a paid one to the other")
	}
}

func TestLocalLanguagesLeaveOthersOut(t *testing.T) {
	here := &stub{name: "bergamot", local: true, languages: Languages{From: []string{"fr"}, To: []string{"en"}}}
	there := &stub{name: "deepl", languages: Languages{From: []string{"de", "fr"}, To: []string{"en", "es"}}}
	got := NewChain(there, here).LocalLanguages(context.Background())
	want := Languages{From: []string{"fr"}, To: []string{"en"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
