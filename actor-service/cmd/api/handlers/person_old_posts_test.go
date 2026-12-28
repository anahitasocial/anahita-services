package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"actor/data/services"
	"actor/responses"
	libconstants "anahita-libs/constants"
	"anahita-libs/data/entities"
	libservices "anahita-libs/data/services"

	"github.com/labstack/echo/v4"
)

// /people/:id/old-posts (roadmap row 132 of anahita-web): a person's
// choice is theirs alone, what is not one is refused, and an age asked
// about is counted without being saved.

type fakeOldPosts struct {
	libservices.ActorsGRPCInterface

	choice entities.OldPosts
	trying *entities.OldPosts
	saves  int
}

func (f *fakeOldPosts) ReadOldPosts(personID int64, trying *entities.OldPosts) (entities.OldPosts, int64, error) {
	f.trying = trying
	if trying != nil {
		return f.choice, 143, nil
	}
	return f.choice, 0, nil
}

func (f *fakeOldPosts) EditOldPosts(personID int64, choice entities.OldPosts) (entities.OldPosts, int64, error) {
	f.saves++
	choice.StartsAt = time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	f.choice = choice
	return choice, 12, nil
}

func oldPosts(t *testing.T, fake *fakeOldPosts, method, target, body string, viewerID int64) *httptest.ResponseRecorder {
	t.Helper()

	e := echo.New()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues("7")

	viewer := entities.NewViewer()
	viewer.ID = viewerID
	viewer.PersonType = libconstants.PersonTypeRegistered
	c.Set(libconstants.ViewerContextKey, viewer)

	h := NewPersonHandler(&Env{Srv: &services.Services{ActorsGRPC: fake}})
	handle := h.ReadOldPosts
	if method == http.MethodPatch {
		handle = h.EditOldPosts
	}
	if err := handle(c); err != nil {
		t.Fatalf("old posts: %v", err)
	}
	answers.Handler(handle, rec)
	return rec
}

func TestOldPostsAreTheirOwn(t *testing.T) {
	fake := &fakeOldPosts{choice: entities.DefaultOldPosts()}
	if rec := oldPosts(t, fake, http.MethodGet, "/people/7/old-posts", "", 8); rec.Code != http.StatusForbidden {
		t.Errorf("read by another: %d", rec.Code)
	}
	if rec := oldPosts(t, fake, http.MethodPatch, "/people/7/old-posts", `{"after_days":365}`, 8); rec.Code != http.StatusForbidden {
		t.Errorf("changed by another: %d", rec.Code)
	}
	if fake.saves != 0 {
		t.Error("somebody else's choice was saved")
	}
}

func TestOldPostsRefuseWhatIsNotAChoice(t *testing.T) {
	fake := &fakeOldPosts{choice: entities.DefaultOldPosts()}
	for _, body := range []string{
		`{"after_days":7}`,
		`{"after_days":365,"keep":["drafts"]}`,
		`{"after_days":365,"keep":["interactions"],"min_interactions":20000}`,
	} {
		rec := oldPosts(t, fake, http.MethodPatch, "/people/7/old-posts", body, 7)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), ErrOldPostsInvalid) {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	if rec := oldPosts(t, fake, http.MethodGet, "/people/7/old-posts?after_days=7", "", 7); rec.Code != http.StatusBadRequest {
		t.Errorf("an age not offered, counted: %d", rec.Code)
	}
	if fake.saves != 0 {
		t.Error("a choice that is not one was saved")
	}
}

func TestOldPostsAreSavedAndCounted(t *testing.T) {
	fake := &fakeOldPosts{choice: entities.DefaultOldPosts()}

	// Off at first, everything kept, nothing to start.
	rec := oldPosts(t, fake, http.MethodGet, "/people/7/old-posts", "", 7)
	var got responses.OldPosts
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("read: %d %v", rec.Code, err)
	}
	if got.AfterDays != 0 || len(got.Keep) != 4 || got.MinInteractions != 10 || got.StartsAt != nil {
		t.Errorf("default: %+v", got)
	}

	// An age asked about is counted, and nothing is saved.
	rec = oldPosts(t, fake, http.MethodGet, "/people/7/old-posts?after_days=365&keep=pinned&keep=saved", "", 7)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.WouldDelete != 143 {
		t.Errorf("counted: %+v %v", got, err)
	}
	if fake.trying == nil || fake.trying.AfterDays != 365 || !fake.trying.KeepSaved || fake.trying.KeepArticles || fake.trying.MinInteractions != 0 {
		t.Errorf("tried: %+v", fake.trying)
	}
	if fake.saves != 0 {
		t.Error("counting saved it")
	}

	// Saved: interactions kept at 10 when no number is given.
	rec = oldPosts(t, fake, http.MethodPatch, "/people/7/old-posts", `{"after_days":90,"keep":["pinned","interactions"]}`, 7)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("saved: %d %v", rec.Code, err)
	}
	if fake.choice.MinInteractions != 10 || fake.choice.KeepSaved || !fake.choice.KeepPinned {
		t.Errorf("saved as %+v", fake.choice)
	}
	if got.AfterDays != 90 || got.StartsAt == nil || got.WouldDelete != 12 {
		t.Errorf("answer: %+v", got)
	}
}
