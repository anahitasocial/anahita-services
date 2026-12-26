package handlers

import (
	"net/http"
	"reflect"
	"testing"

	"anahita-libs/moderation"
)

// What a super administrator does to the servers goes in the moderation
// log, one entry each; what is refused leaves none (roadmap row 232 of
// anahita-web).
func TestServersInTheModerationLog(t *testing.T) {
	w := newInboxWorld()
	var kept []moderation.Entry
	w.h.ModerationLog = func(entry moderation.Entry) { kept = append(kept, entry) }

	w.callAs("administrator", w.h.AddBlock, http.MethodPost, `{"domain":"ceres.example"}`)
	if len(kept) != 0 {
		t.Fatalf("refused, and kept: %+v", kept)
	}

	steps := []struct {
		call   func() int
		action string
		name   string
	}{
		{func() int {
			return w.callAs("super-administrator", w.h.AddBlock, http.MethodPost,
				`{"domain":"ceres.example","severity":"limit","reason":"Spam from the Belt"}`).Code
		}, moderation.ServerLimited, "ceres.example"},
		{func() int {
			return w.callAs("super-administrator", w.h.DeleteBlock, http.MethodDelete, "", "domain", "ceres.example").Code
		}, moderation.ServerUnrefused, "ceres.example"},
		{func() int {
			return w.callAs("super-administrator", w.h.AddBlock, http.MethodPost, `{"domain":"eros.example"}`).Code
		}, moderation.ServerRefused, "eros.example"},
		{func() int {
			return w.callAs("super-administrator", w.h.AddAllow, http.MethodPost, `{"domain":"tycho.example"}`).Code
		}, moderation.ServerAllowed, "tycho.example"},
		{func() int {
			return w.callAs("super-administrator", w.h.EditOnlyAllowed, http.MethodPut, `{"only":true}`).Code
		}, moderation.AllowOnlyChanged, ""},
		{func() int {
			return w.callAs("super-administrator", w.h.EditOnlyAllowed, http.MethodPut, `{"only":false}`).Code
		}, moderation.AllowOnlyChanged, ""},
		{func() int {
			return w.callAs("super-administrator", w.h.DeleteAllow, http.MethodDelete, "", "domain", "tycho.example").Code
		}, moderation.ServerUnallowed, "tycho.example"},
	}
	for i, step := range steps {
		code := step.call()
		if code >= 300 {
			t.Fatalf("step %d (%s): %d", i, step.action, code)
		}
		if len(kept) != i+1 {
			t.Fatalf("step %d (%s): %d entries", i, step.action, len(kept))
		}
		entry := kept[i]
		if entry.ActorID != 2 || entry.Action != step.action || entry.TargetType != moderation.TargetServer ||
			entry.TargetName != step.name {
			t.Errorf("step %d: %+v", i, entry)
		}
	}
	if want := map[string]any{"reason": "Spam from the Belt"}; !reflect.DeepEqual(kept[0].Details, want) {
		t.Errorf("limited: %v", kept[0].Details)
	}
	if want := map[string]any{"only": true}; !reflect.DeepEqual(kept[4].Details, want) {
		t.Errorf("only: %v", kept[4].Details)
	}
}
