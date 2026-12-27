package handlers

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	libs_constants "anahita-libs/constants"
	"anahita-libs/moderation"

	libs_entities "anahita-libs/data/entities"

	"moderation/data/repositories"
)

// GET /moderation-log. The query is MySQL's; what is pinned here is who
// may read it and how the query string becomes a filter.

type fakeModerationLog struct {
	asked *repositories.ModerationLogFilter
}

func (f *fakeModerationLog) Log(moderation.Entry) {}

func (f *fakeModerationLog) Browse(filter repositories.ModerationLogFilter, limit, offset int) ([]*repositories.ModerationLogEntry, int, error) {
	f.asked = &filter
	return []*repositories.ModerationLogEntry{{
		ID: 3, ActorID: moderatorID, Action: moderation.ServerLimited, TargetType: moderation.TargetServer,
		TargetName: "ceres.example", Details: `{"reason":"Spam from the Belt"}`, CreatedAt: time.Now(),
	}}, 1, nil
}

func (f *fakeModerationLog) Actors() ([]int64, error) { return []int64{moderatorID, 404}, nil }

func (f *fixture) moderationLog() *fakeModerationLog {
	return f.h.ModerationLog.Repos.ModerationLog.(*fakeModerationLog)
}

func TestTheModerationLogIsForAdministrators(t *testing.T) {
	f := newFixture(t)
	noScope := admin()
	noScope.Scopes = []string{libs_constants.OAuthScopeAccountWrite}
	superAdmin := admin()
	superAdmin.PersonType = libs_constants.PersonTypeSuperAdmin

	for _, tc := range []struct {
		name   string
		viewer *libs_entities.Viewer
		want   int
	}{
		{"a member", member(adaID), http.StatusForbidden},
		{"an administrator without actors:read", noScope, http.StatusForbidden},
		{"an administrator", admin(), http.StatusOK},
		{"a super administrator", superAdmin, http.StatusOK},
	} {
		if rec := f.call(http.MethodGet, "/moderation-log", "", tc.viewer, nil, f.h.ModerationLog.Browse); rec.Code != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, rec.Code, tc.want)
		}
		if rec := f.call(http.MethodGet, "/moderation-log/actors", "", tc.viewer, nil, f.h.ModerationLog.Actors); rec.Code != tc.want {
			t.Errorf("%s, actors: %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
}

func TestTheModerationLogFilters(t *testing.T) {
	f := newFixture(t)
	rec := f.call(http.MethodGet, "/moderation-log?actor_id=7&kind=servers&subject_id=9", "", admin(), nil, f.h.ModerationLog.Browse)
	wantStatus(t, rec, http.StatusOK)
	asked := f.moderationLog().asked
	if asked.ActorID != 7 || asked.SubjectID != 9 ||
		!slices.Contains(asked.Actions, moderation.ServerLimited) ||
		slices.Contains(asked.Actions, moderation.PostDeleted) {
		t.Errorf("asked %+v", asked)
	}
	body := rec.Body.String()
	for _, want := range []string{`"action":"server-limited"`, `"kind":"servers"`,
		`"name":"ceres.example"`, `"reason":"Spam from the Belt"`, `"name":"Moderator"`} {
		if !strings.Contains(body, want) {
			t.Errorf("no %s in %s", want, body)
		}
	}

	rec = f.call(http.MethodGet, "/moderation-log?kind=accounts", "", admin(), nil, f.h.ModerationLog.Browse)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "kind_unknown") {
		t.Errorf("unknown kind: %d %s", rec.Code, rec.Body.String())
	}
}

// Who has done something, while their profile can be read: one that cannot
// is left out.
func TestTheModerationLogNamesWhoActed(t *testing.T) {
	f := newFixture(t)
	rec := f.call(http.MethodGet, "/moderation-log/actors", "", admin(), nil, f.h.ModerationLog.Actors)
	wantStatus(t, rec, http.StatusOK)
	if body := rec.Body.String(); !strings.Contains(body, `"name":"Moderator"`) || !strings.Contains(body, `"total":1`) {
		t.Errorf("actors: %s", body)
	}
}
