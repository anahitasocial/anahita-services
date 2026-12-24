package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	libconstants "anahita-libs/constants"
	lib_entities "anahita-libs/data/entities"
	"anahita-libs/moderation"

	"auth/data/repositories"

	"github.com/labstack/echo/v4"
)

// GET /moderation-log. The query is MySQL's; what is pinned here is who
// may read it and how the query string becomes a filter.

type fakeModerationLog struct {
	asked *repositories.ModerationLogFilter
	// An appeal's answer, and the decision's action.
	status, note, action string
	// The decisions about people, for the sign-in page.
	standings []*repositories.Standing
	// Standing fails.
	broken bool
}

func (f *fakeModerationLog) Log(moderation.Entry) {}

func (f *fakeModerationLog) Browse(filter repositories.ModerationLogFilter, limit, offset int) ([]*repositories.ModerationLogEntry, int, error) {
	f.asked = &filter
	return []*repositories.ModerationLogEntry{{
		ID: 3, ActorID: 42, Action: moderation.ServerLimited, TargetType: moderation.TargetServer,
		TargetName: "ceres.example", Details: `{"reason":"Spam from the Belt"}`, CreatedAt: time.Now(),
	}}, 1, nil
}

func (f *fakeModerationLog) Actors() ([]int64, error) { return []int64{42}, nil }

func (f *fakeModerationLog) Answer(appealID int64) (string, string, string, error) {
	return f.status, f.note, f.action, nil
}

// Standing is the latest of the given decisions about anybody: the tests
// have one person at a time.
func (f *fakeModerationLog) Standing(personID int64, actions ...string) (*repositories.Standing, error) {
	if f.broken {
		return nil, errors.New("the log is down")
	}
	var latest *repositories.Standing
	for _, s := range f.standings {
		if slices.Contains(actions, s.Action) && (latest == nil || s.LogID > latest.LogID) {
			latest = s
		}
	}
	return latest, nil
}

func (f *fakeModerationLog) Why(id int64) (lib_entities.Moderation, error) {
	return lib_entities.Moderation{Rule: "Be kind", Reason: "Insults in replies."}, nil
}

func browseModerationLog(t *testing.T, personType string, scopes []string, query string) (*httptest.ResponseRecorder, *fakeModerationLog) {
	t.Helper()

	te := newTestEnv()
	logged := &fakeModerationLog{}
	te.Repos.ModerationLog = logged

	req := httptest.NewRequest(http.MethodGet, "/moderation-log?"+query, nil)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)

	viewer := lib_entities.NewViewer()
	viewer.ID = 42
	viewer.PersonType = personType
	viewer.Scopes = scopes
	c.Set(libconstants.ViewerContextKey, viewer)

	handler := newModerationLogHandler(te.Env).Browse
	if err := handler(c); err != nil {
		t.Fatalf("browse: %v", err)
	}
	answers.Handler(handler, rec)
	return rec, logged
}

func TestTheModerationLogIsForAdministrators(t *testing.T) {
	for _, tc := range []struct {
		personType string
		scopes     []string
		want       int
	}{
		{libconstants.PersonTypeRegistered, readScope, http.StatusForbidden},
		{libconstants.PersonTypeAdmin, nil, http.StatusForbidden},
		{libconstants.PersonTypeAdmin, readScope, http.StatusOK},
		{libconstants.PersonTypeSuperAdmin, readScope, http.StatusOK},
	} {
		rec, _ := browseModerationLog(t, tc.personType, tc.scopes, "")
		if rec.Code != tc.want {
			t.Errorf("%s %v: %d, want %d", tc.personType, tc.scopes, rec.Code, tc.want)
		}
	}
}

func TestTheModerationLogFilters(t *testing.T) {
	rec, logged := browseModerationLog(t, libconstants.PersonTypeAdmin, readScope,
		"actor_id=7&kind=servers&subject_id=9")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if logged.asked.ActorID != 7 || logged.asked.SubjectID != 9 ||
		!slices.Contains(logged.asked.Actions, moderation.ServerLimited) ||
		slices.Contains(logged.asked.Actions, moderation.PostDeleted) {
		t.Errorf("asked %+v", logged.asked)
	}
	body := rec.Body.String()
	for _, want := range []string{`"action":"server-limited"`, `"kind":"servers"`,
		`"name":"ceres.example"`, `"reason":"Spam from the Belt"`} {
		if !strings.Contains(body, want) {
			t.Errorf("no %s in %s", want, body)
		}
	}

	rec, _ = browseModerationLog(t, libconstants.PersonTypeAdmin, readScope, "kind=accounts")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "kind_unknown") {
		t.Errorf("unknown kind: %d %s", rec.Code, rec.Body.String())
	}
}
