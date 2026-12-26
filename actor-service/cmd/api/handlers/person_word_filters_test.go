package handlers

import (
	"encoding/json"
	"fmt"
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

// /people/:id/word-filters (roadmap row 211 of anahita-web): a person's
// filters are theirs alone, what is wrong is refused, Pixelfed's limits
// hold, and a change keeps what it does not name.

type fakeWordFilters struct {
	libservices.ActorsGRPCInterface

	filters []entities.WordFilter
	saves   int
}

func (f *fakeWordFilters) ReadWordFilters(personID int64) ([]entities.WordFilter, error) {
	out := make([]entities.WordFilter, len(f.filters))
	copy(out, f.filters)
	return out, nil
}

func (f *fakeWordFilters) EditWordFilters(personID int64, filters []entities.WordFilter) ([]entities.WordFilter, error) {
	f.saves++
	f.filters = filters
	return filters, nil
}

type filterCall struct {
	method, path, body string
	params             []string
	values             []string
	viewerID           int64
}

func wordFilters(t *testing.T, fake *fakeWordFilters, call filterCall) *httptest.ResponseRecorder {
	t.Helper()

	e := echo.New()
	req := httptest.NewRequest(call.method, call.path, strings.NewReader(call.body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetParamNames(append([]string{"id"}, call.params...)...)
	c.SetParamValues(append([]string{"7"}, call.values...)...)

	viewer := entities.NewViewer()
	viewer.ID = call.viewerID
	viewer.PersonType = libconstants.PersonTypeRegistered
	c.Set(libconstants.ViewerContextKey, viewer)

	h := NewPersonHandler(&Env{Srv: &services.Services{ActorsGRPC: fake}})
	var handle echo.HandlerFunc
	switch {
	case call.method == http.MethodGet:
		handle = h.BrowseWordFilters
	case call.method == http.MethodPost && strings.HasSuffix(call.path, "/posts"):
		handle = h.AddWordFilterPost
	case call.method == http.MethodPost:
		handle = h.AddWordFilter
	case call.method == http.MethodPatch:
		handle = h.EditWordFilter
	case call.method == http.MethodDelete && strings.Contains(call.path, "/posts/"):
		handle = h.DeleteWordFilterPost
	default:
		handle = h.DeleteWordFilter
	}
	if err := handle(c); err != nil {
		t.Fatalf("word filters: %v", err)
	}
	answers.Handler(handle, rec)
	return rec
}

func add(t *testing.T, fake *fakeWordFilters, body string) *httptest.ResponseRecorder {
	return wordFilters(t, fake, filterCall{method: http.MethodPost, path: "/people/7/word-filters", body: body, viewerID: 7})
}

func TestWordFiltersAreTheirOwn(t *testing.T) {
	fake := &fakeWordFilters{}
	calls := []filterCall{
		{method: http.MethodGet, path: "/people/7/word-filters", viewerID: 8},
		{method: http.MethodPost, path: "/people/7/word-filters", body: `{"name":"Spoilers","words":[{"text":"finale"}]}`, viewerID: 8},
		{method: http.MethodPatch, path: "/people/7/word-filters/1", body: `{"name":"x"}`, params: []string{"filter_id"}, values: []string{"1"}, viewerID: 8},
		{method: http.MethodDelete, path: "/people/7/word-filters/1", params: []string{"filter_id"}, values: []string{"1"}, viewerID: 8},
	}
	for _, call := range calls {
		if rec := wordFilters(t, fake, call); rec.Code != http.StatusForbidden {
			t.Errorf("%s by another: %d", call.method, rec.Code)
		}
	}
	if fake.saves != 0 {
		t.Error("somebody else's filters were saved")
	}
}

func TestAWordFilterIsAddedChangedAndDeleted(t *testing.T) {
	fake := &fakeWordFilters{}
	defer func(was func() time.Time) { now = was }(now)
	at := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	now = func() time.Time { return at }

	// Left out, it applies everywhere and warns.
	rec := add(t, fake, `{"name":"Spoilers","words":[{"text":"finale","whole_word":true}]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	made := entities.WordFilter{}
	_ = json.Unmarshal(rec.Body.Bytes(), &made)
	if made.ID != 1 || made.Action != entities.FilterActionWarn || len(made.Places) != len(entities.FilterPlaces) || made.EndsAt != nil || !made.Words[0].WholeWord {
		t.Errorf("made %+v", made)
	}

	// Changed: what is named changes, and the rest stays.
	rec = wordFilters(t, fake, filterCall{method: http.MethodPatch, path: "/people/7/word-filters/1",
		body: `{"action":"hide","places":["feeds","threads"],"ends_in":86400}`, params: []string{"filter_id"}, values: []string{"1"}, viewerID: 7})
	changed := entities.WordFilter{}
	_ = json.Unmarshal(rec.Body.Bytes(), &changed)
	if rec.Code != http.StatusOK || changed.Action != "hide" || len(changed.Places) != 2 || changed.Name != "Spoilers" ||
		changed.EndsAt == nil || !changed.EndsAt.Equal(at.Add(24*time.Hour)) {
		t.Errorf("changed %d %+v", rec.Code, changed)
	}

	// Read back.
	rec = wordFilters(t, fake, filterCall{method: http.MethodGet, path: "/people/7/word-filters", viewerID: 7})
	list := responses.WordFilters{}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Filters) != 1 || list.Filters[0].Action != "hide" {
		t.Errorf("read %+v", list)
	}

	// A post added, and taken out.
	rec = wordFilters(t, fake, filterCall{method: http.MethodPost, path: "/people/7/word-filters/1/posts", body: `{"post_id":42}`,
		params: []string{"filter_id"}, values: []string{"1"}, viewerID: 7})
	if rec.Code != http.StatusOK || len(fake.filters[0].Posts) != 1 {
		t.Errorf("post added: %d %+v", rec.Code, fake.filters[0])
	}
	rec = wordFilters(t, fake, filterCall{method: http.MethodDelete, path: "/people/7/word-filters/1/posts/42",
		params: []string{"filter_id", "post_id"}, values: []string{"1", "42"}, viewerID: 7})
	if rec.Code != http.StatusOK || len(fake.filters[0].Posts) != 0 {
		t.Errorf("post taken out: %d %+v", rec.Code, fake.filters[0])
	}

	// Deleted; a second one is numbered after the first all the same.
	add(t, fake, `{"name":"Second","words":[{"text":"ceres"}]}`)
	rec = wordFilters(t, fake, filterCall{method: http.MethodDelete, path: "/people/7/word-filters/1", params: []string{"filter_id"}, values: []string{"1"}, viewerID: 7})
	if rec.Code != http.StatusNoContent || len(fake.filters) != 1 || fake.filters[0].ID != 2 {
		t.Errorf("deleted: %d %+v", rec.Code, fake.filters)
	}
	rec = wordFilters(t, fake, filterCall{method: http.MethodPatch, path: "/people/7/word-filters/1", body: `{"name":"x"}`,
		params: []string{"filter_id"}, values: []string{"1"}, viewerID: 7})
	if rec.Code != http.StatusNotFound {
		t.Errorf("a deleted one changed: %d", rec.Code)
	}
}

func TestWhatIsWrongWithAWordFilterIsRefused(t *testing.T) {
	fake := &fakeWordFilters{}
	for _, body := range []string{
		`{"words":[{"text":"finale"}]}`,
		`{"name":"A","words":[{"text":"x"}]}`,
		`{"name":"A","words":[{"text":"finale"}],"action":"fold"}`,
		`{"name":"A","words":[{"text":"finale"}],"places":["inbox"]}`,
		`{"name":"A","words":[{"text":"finale"}],"ends_in":60}`,
		`{"name":"A"}`,
	} {
		rec := add(t, fake, body)
		refusal := map[string]string{}
		_ = json.Unmarshal(rec.Body.Bytes(), &refusal)
		if rec.Code != http.StatusBadRequest || refusal["error"] != ErrWordFilterInvalid || refusal["description"] == "" {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	if fake.saves != 0 {
		t.Error("a wrong filter was saved")
	}

	// Twenty at most.
	for i := 0; i < entities.WordFiltersMost; i++ {
		if rec := add(t, fake, fmt.Sprintf(`{"name":"F%d","words":[{"text":"word%d"}]}`, i, i)); rec.Code != http.StatusCreated {
			t.Fatalf("filter %d: %d", i, rec.Code)
		}
	}
	rec := add(t, fake, `{"name":"One more","words":[{"text":"ceres"}]}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), ErrWordFiltersFull) {
		t.Errorf("a twenty-first: %d %s", rec.Code, rec.Body)
	}
}

// Filter this post, with a new filter: it starts with the post, and needs no
// word.
func TestAWordFilterStartsFromAPost(t *testing.T) {
	fake := &fakeWordFilters{}
	rec := add(t, fake, `{"name":"Boozers","post_id":42}`)
	if rec.Code != http.StatusCreated || len(fake.filters) != 1 || len(fake.filters[0].Posts) != 1 || fake.filters[0].Posts[0] != 42 {
		t.Errorf("from a post: %d %s", rec.Code, rec.Body)
	}
	if rec := add(t, fake, `{"name":"Nothing"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("with neither word nor post: %d", rec.Code)
	}
}
