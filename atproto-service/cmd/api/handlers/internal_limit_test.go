package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"atproto/data/repositories"

	"anahita-libs/servicecalls"
)

// THE RULE THIS GUARDS: a profile whose Bluesky account is connected and
// working is held to Bluesky's 300, whoever its posts are for; any other,
// to nothing of this service's (anahita-web row 224); and its videos'
// caption files to Bluesky's 20,000 bytes (row 231).
func TestAConnectedProfilesPostsAreHeldTo300(t *testing.T) {
	w, _ := writingWorld(t)
	broken := time.Now()
	w.accounts.kept[anaID] = &repositories.Account{PersonID: anaID, DID: anaDID, PDS: anaPDS}
	w.accounts.kept[anaID+1] = &repositories.Account{PersonID: anaID + 1, DID: "did:plc:dddddddddddddddddddddddd", PDS: anaPDS, BrokenAt: &broken}
	routes := w.h.InternalRoutes()

	ask := func(profile string) servicecalls.PostLimit {
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, servicecalls.PostLimitsPath+"?profile_id="+profile, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", profile, rec.Code)
		}
		var limit servicecalls.PostLimit
		if err := json.NewDecoder(rec.Body).Decode(&limit); err != nil {
			t.Fatal(err)
		}
		return limit
	}

	held := servicecalls.PostLimit{MaxLength: 300, CaptionMaxBytes: 20000}
	for profile, want := range map[string]servicecalls.PostLimit{
		fmt.Sprint(anaID):     held,
		fmt.Sprint(anaID + 1): {}, // its account no longer works
		fmt.Sprint(anaID + 2): {}, // none connected
		"":                    {},
	} {
		if got := ask(profile); got != want {
			t.Errorf("profile %q: %+v, want %+v", profile, got, want)
		}
	}
}
