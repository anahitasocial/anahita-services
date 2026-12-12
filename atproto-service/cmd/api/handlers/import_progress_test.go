package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"atproto/bsky"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/event"

	"github.com/labstack/echo/v4"
)

// fakeProgress is Valkey, for how far imports have got.
type fakeProgress map[string]string

func (f fakeProgress) Get(key string) (string, bool, error) {
	value, found := f[key]
	return value, found, nil
}

func (f fakeProgress) Set(key, value string, _ time.Duration) error {
	f[key] = value
	return nil
}

// THE RULE THIS GUARDS: whoever brings their followers from Bluesky sees
// how far it has got, wherever they ask from, and is told when it ends;
// a second one is not begun while the first goes, unless it stopped.
func TestAnImportFromBlueskySaysHowFarItHasGot(t *testing.T) {
	w, _ := writingWorld(t)
	graph := &fakeGraph{likes: map[string]bool{}, follows: map[string]bool{}, blocked: map[string]bool{}}
	w.h.FollowEdges, w.h.Relations = fakeFollows{fakeGraph: graph}, fakeRelations{fakeGraph: graph}
	store := fakeProgress{}
	w.h.Progress = store
	var told []*event.EventPayload
	w.h.Announce = func(payload *event.EventPayload, _ string) error {
		told = append(told, payload)
		return nil
	}
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	w.h.Now = func() time.Time { return now }
	w.connect()

	const carolDID = "did:plc:dddddddddddddddddddddddd"
	// Bluesky counts 626 and lists three: the three are how many there are.
	w.bluesky.profiles[anaDID] = &bsky.Profile{DID: anaDID, Handle: "ana.example.org", FollowersCount: 626}
	w.bluesky.followers = map[string][]bsky.Profile{
		anaDID + "|": {
			{DID: bobDID, Handle: "bob.bsky.social"},
			{DID: carolDID, Handle: "carol.bsky.social"},
			{DID: "not-a-did", Handle: "x.example"},
		},
	}

	call := func(method, path string, handler func(echo.Context) error) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(req, rec)
		viewer := entities.NewViewer()
		viewer.ID, viewer.Authenticated = anaID, true
		c.Set(constants.ViewerContextKey, viewer)
		_ = handler(c)
		return rec
	}
	progress := func() ImportProgresses {
		found := ImportProgresses{}
		_ = json.Unmarshal(call(http.MethodGet, "/atproto/settings/import-progress", w.h.ImportProgressOf).Body.Bytes(), &found)
		return found
	}

	if found := progress(); found.Followers != nil || found.Follows != nil {
		t.Fatalf("before any: %+v", found)
	}

	// Done here at once: there is no Later in the tests.
	if rec := call(http.MethodPost, "/atproto/settings/import-followers", w.h.ImportFollowers); rec.Code != http.StatusAccepted {
		t.Fatalf("asked: %d %s", rec.Code, rec.Body)
	}
	found := progress().Followers
	if found == nil || found.State != progressDone || found.Done != 3 || found.Total != 3 || found.Added != 2 || found.Asker != 0 {
		t.Errorf("after it: %+v", found)
	}
	if len(told) != 1 || told[0].Name != event.EventBlueskyFollowersImported || told[0].TargetID != anaID || told[0].ViewerID != anaID {
		t.Errorf("told %+v", told)
	}

	// One going: not begun again.
	w.h.beginImport(partFollowers, anaID, anaID, 3)
	if rec := call(http.MethodPost, "/atproto/settings/import-followers", w.h.ImportFollowers); rec.Code != http.StatusConflict {
		t.Errorf("while one goes: %d", rec.Code)
	}
	// One that has not moved for minutes stopped, as by a restart.
	now = now.Add(3 * time.Minute)
	if found := progress().Followers; found.State != progressStopped {
		t.Errorf("not moving: %+v", found)
	}
	if rec := call(http.MethodPost, "/atproto/settings/import-followers", w.h.ImportFollowers); rec.Code != http.StatusAccepted {
		t.Errorf("after it stopped: %d", rec.Code)
	}
}
