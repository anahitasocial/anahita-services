package handlers

import (
	"anahita-libs/federation"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"testing"
)

// fakeAllows keeps the servers allowed and the switch (roadmap row 209).
type fakeAllows struct {
	allowed map[string]bool
	only    bool
}

func (f *fakeAllows) BrowseAllowed(search string, limit, offset int) ([]*federation.DomainAllow, int, error) {
	all := []*federation.DomainAllow{}
	for domain := range f.allowed {
		if strings.Contains(domain, search) {
			all = append(all, &federation.DomainAllow{Domain: domain})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Domain < all[j].Domain })
	return all, len(all), nil
}
func (f *fakeAllows) CountAllowed() (int, error) { return len(f.allowed), nil }
func (f *fakeAllows) Allow(allow *federation.DomainAllow) error {
	f.allowed[allow.Domain] = true
	return nil
}
func (f *fakeAllows) Disallow(domain string) error {
	delete(f.allowed, domain)
	return nil
}
func (f *fakeAllows) ReadOnlyAllowed() (bool, error) { return f.only, nil }
func (f *fakeAllows) EditOnlyAllowed(only bool, _ int64) error {
	f.only = only
	return nil
}

func TestOnlyASuperAdministratorChoosesTheServers(t *testing.T) {
	w := newInboxWorld()

	for _, who := range []string{"registered", "administrator"} {
		for name, code := range map[string]int{
			"read":   w.callAs(who, w.h.BrowseAllows, http.MethodGet, "").Code,
			"add":    w.callAs(who, w.h.AddAllow, http.MethodPost, `{"domain":"school.example"}`).Code,
			"switch": w.callAs(who, w.h.EditOnlyAllowed, http.MethodPut, `{"only":true}`).Code,
			"delete": w.callAs(who, w.h.DeleteAllow, http.MethodDelete, "", "domain", "school.example").Code,
		} {
			if code != http.StatusForbidden {
				t.Errorf("%s by %s: %d", name, who, code)
			}
		}
	}
	if len(w.allows.allowed) != 0 || w.allows.only {
		t.Fatal("changed by somebody who may not")
	}
}

// The switch cannot end federation by accident: not on with nobody
// allowed, and the last one not taken off while it is on.
func TestOnlyChosenServersNeverNone(t *testing.T) {
	w := newInboxWorld()
	admin := func(handler func(c echoContext) error, method, body string, params ...string) (int, string) {
		rec := w.callAs("super-administrator", handler, method, body, params...)
		return rec.Code, rec.Body.String()
	}

	if code, answer := admin(w.h.EditOnlyAllowed, http.MethodPut, `{"only":true}`); code != http.StatusConflict ||
		!strings.Contains(answer, "allowlist_empty") || w.allows.only {
		t.Errorf("on with none: %d %s", code, answer)
	}

	// However it is typed, it is kept as the server's name; not this one.
	for typed, kept := range map[string]string{
		"School.Example":           "school.example",
		"@bob@other.example":       "other.example",
		"https://bsky.app/profile": "bsky.app",
	} {
		body, _ := json.Marshal(map[string]string{"domain": typed})
		if code, answer := admin(w.h.AddAllow, http.MethodPost, string(body)); code != http.StatusCreated || !w.allows.allowed[kept] {
			t.Errorf("%q: %d %s", typed, code, answer)
		}
	}
	for _, typed := range []string{"", "not a domain", "example.org", "api.example.org"} {
		body, _ := json.Marshal(map[string]string{"domain": typed})
		if code, _ := admin(w.h.AddAllow, http.MethodPost, string(body)); code != http.StatusBadRequest {
			t.Errorf("%q: %d", typed, code)
		}
	}

	if code, _ := admin(w.h.EditOnlyAllowed, http.MethodPut, `{"only":true}`); code != http.StatusOK || !w.allows.only {
		t.Fatalf("on: %d", code)
	}
	if code, answer := admin(w.h.BrowseAllows, http.MethodGet, ""); code != http.StatusOK ||
		!strings.Contains(answer, `"only":true`) || !strings.Contains(answer, `"total":3`) {
		t.Errorf("list: %d %s", code, answer)
	}

	for _, domain := range []string{"school.example", "other.example"} {
		if code, _ := admin(w.h.DeleteAllow, http.MethodDelete, "", "domain", domain); code != http.StatusNoContent {
			t.Errorf("delete %s: %d", domain, code)
		}
	}
	if code, answer := admin(w.h.DeleteAllow, http.MethodDelete, "", "domain", "bsky.app"); code != http.StatusConflict ||
		!strings.Contains(answer, "allowlist_last") || !w.allows.allowed["bsky.app"] {
		t.Errorf("the last: %d %s", code, answer)
	}

	// Off, the last may go.
	if code, _ := admin(w.h.EditOnlyAllowed, http.MethodPut, `{"only":false}`); code != http.StatusOK || w.allows.only {
		t.Fatalf("off: %d", code)
	}
	if code, _ := admin(w.h.DeleteAllow, http.MethodDelete, "", "domain", "bsky.app"); code != http.StatusNoContent || len(w.allows.allowed) != 0 {
		t.Errorf("the last, off: %d", code)
	}
}

// A server is refused or limited, and changed from one to the other.
func TestAServerRefusedOrLimited(t *testing.T) {
	w := newInboxWorld()
	admin := func(body string) int {
		return w.callAs("super-administrator", w.h.AddBlock, http.MethodPost, body).Code
	}
	if code := admin(`{"domain":"loud.example","severity":"limit","reason":"Loud"}`); code != http.StatusCreated ||
		!w.blocks.IsLimited("loud.example") || w.blocks.IsBlocked("loud.example") {
		t.Errorf("limited: %d", code)
	}
	if code := admin(`{"domain":"loud.example","severity":"refuse"}`); code != http.StatusCreated ||
		w.blocks.IsLimited("loud.example") || !w.blocks.IsBlocked("loud.example") {
		t.Errorf("refused: %d", code)
	}
	if code := admin(`{"domain":"x.example","severity":"silence"}`); code != http.StatusBadRequest {
		t.Errorf("unknown severity: %d", code)
	}
	rec := w.callAs("super-administrator", w.h.BrowseBlocks, http.MethodGet, "")
	if !strings.Contains(rec.Body.String(), `"severity":"refuse"`) {
		t.Errorf("list: %s", rec.Body.String())
	}
}
