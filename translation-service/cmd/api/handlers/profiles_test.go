package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"anahita-libs/data/entities"
)

func askProfile(h *Handlers, body string, viewer *entities.Viewer) *httptest.ResponseRecorder {
	return call(h.Translations.TranslateProfile, http.MethodPost, "/translations/profiles", body, viewer)
}

func TestAPostWithNoLanguageIsDetected(t *testing.T) {
	h, _, _, _ := setUp()
	rec := ask(h, `{"post_id":3,"language":"en"}`, signedIn())
	var got Translation
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusOK || got.From != "fr" || got.Content != "SANS LANGUE" {
		t.Fatalf("got %d %+v", rec.Code, got)
	}
}

func TestAProfileFromElsewhereIsTranslated(t *testing.T) {
	h, _, tr, kept := setUp()
	rec := askProfile(h, `{"profile_id":10,"language":"en-CA"}`, signedIn())
	var got ProfileTranslation
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusOK || got.From != "fr" || got.Content != "BIBLIOTHÉCAIRE À **TYCHO**" ||
		got.ProfileID != 10 || got.Language != "en-CA" || got.Provider != "deepl" {
		t.Fatalf("got %d %+v", rec.Code, got)
	}
	if !tr.open {
		t.Fatal("a profile open to everybody was not said to be")
	}
	// The language told and the translation.
	if len(kept) != 2 {
		t.Fatalf("kept %d, want 2", len(kept))
	}
	askProfile(h, `{"profile_id":10,"language":"en-CA"}`, signedIn())
	if tr.asked != 1 {
		t.Fatal("a kept translation was made again")
	}
}

func TestAProfileIsInTheLanguageDetected(t *testing.T) {
	// Its owner posts in English, and wrote about themselves in German.
	h, _, tr, _ := setUp()
	rec := askProfile(h, `{"profile_id":11,"language":"en"}`, signedIn())
	var got ProfileTranslation
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusOK || got.From != "de" || tr.open {
		t.Fatalf("got %d %+v, open %v", rec.Code, got, tr.open)
	}
}

func TestAProfileThatCannotBeToldIsInItsOwnersLanguage(t *testing.T) {
	h, _, _, _ := setUp()
	rec := askProfile(h, `{"profile_id":12,"language":"en"}`, signedIn())
	var got ProfileTranslation
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusOK || got.From != "fr" {
		t.Fatalf("got %d %+v", rec.Code, got)
	}
}

func TestProfileRefusals(t *testing.T) {
	for _, c := range []struct {
		name   string
		body   string
		viewer *entities.Viewer
		status int
		code   string
	}{
		{"nobody signed in", `{"profile_id":10,"language":"en"}`, nil, http.StatusUnauthorized, ""},
		{"a post", `{"profile_id":1,"language":"en"}`, signedIn(), http.StatusNotFound, ""},
		{"one the reader may not see", `{"profile_id":11,"language":"en"}`, func() *entities.Viewer {
			v := signedIn()
			v.ID = 8
			return v
		}(), http.StatusNotFound, ""},
		{"no language told nor its own", `{"profile_id":13,"language":"en"}`, signedIn(), http.StatusUnprocessableEntity, "language_unknown"},
		{"the same language", `{"profile_id":10,"language":"fr"}`, signedIn(), http.StatusUnprocessableEntity, "same_language"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, _, _, _ := setUp()
			rec := askProfile(h, c.body, c.viewer)
			if rec.Code != c.status || (c.code != "" && !strings.Contains(rec.Body.String(), `"`+c.code+`"`)) {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, c.status, c.code)
			}
		})
	}
}

func browse(h *Handlers, ids string, viewer *entities.Viewer) *httptest.ResponseRecorder {
	return call(h.Translations.BrowseDetections, http.MethodGet, "/translations/detections?ids="+ids, "", viewer)
}

func TestDetections(t *testing.T) {
	h, _, _, _ := setUp()
	other := signedIn()
	other.ID = 8
	rec := browse(h, "1,3,5,10,11,12,13,99", signedIn())
	var got []Detection
	json.Unmarshal(rec.Body.Bytes(), &got)
	want := map[int64]string{1: "fr", 3: "fr", 10: "fr", 11: "de", 12: "fr"}
	if rec.Code != http.StatusOK || len(got) != len(want) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	for _, d := range got {
		if want[d.ID] != d.Language {
			t.Errorf("%d: got %q, want %q", d.ID, d.Language, want[d.ID])
		}
	}

	// What the reader may not see is left out.
	rec = browse(h, "10,11", other)
	json.Unmarshal(rec.Body.Bytes(), &got)
	if len(got) != 1 || got[0].ID != 10 {
		t.Fatalf("got %s", rec.Body)
	}
}

func TestDetectionsAreKept(t *testing.T) {
	h, _, _, _ := setUp()
	d := h.Translations.Detector.(*detector)
	browse(h, "10,13", signedIn())
	browse(h, "10,13", signedIn())
	if d.asked != 2 {
		t.Fatalf("told %d times, want 2: once for each, what could not be told too", d.asked)
	}
}

func TestDetectionRefusals(t *testing.T) {
	h, _, _, _ := setUp()
	many := strings.Repeat("1,", mostDetected) + "1"
	for _, ids := range []string{"", "a", "1,-2", many} {
		if rec := browse(h, ids, signedIn()); rec.Code != http.StatusBadRequest {
			t.Errorf("%q: got %d", ids, rec.Code)
		}
	}
	if rec := browse(h, "1", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("nobody signed in: got %d", rec.Code)
	}
}
