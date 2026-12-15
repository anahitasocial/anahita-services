package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"activitypub/data/repositories"

	"anahita-libs/constants"
)

// THE RULE THIS GUARDS (roadmap row 130): opening the profile of somebody
// elsewhere reads them again when what was kept is more than an hour old, so
// that a change there (approving followers, or no longer) is seen here
// without anybody knowing to look them up; and not more often than that.
func TestAnOldProfileFromElsewhereIsReadAgain(t *testing.T) {
	w := newInboxWorld()
	w.call(w.h.Lookup, http.MethodGet, "/activitypub/lookup?q=@alice@mastodon.example", "", anaID)
	var alice *repositories.RemoteActor
	for _, kept := range w.actors.kept {
		alice = kept
	}
	if alice == nil {
		t.Fatal("alice was not kept")
	}
	id := fmt.Sprint(alice.NodeID)

	// Kept a moment ago, as not approving her followers: left as it is.
	alice.Locked, alice.FetchedAt = false, time.Now()
	rec := w.call(w.h.RefreshPerson, http.MethodPost, "/activitypub/people/"+id+"/refresh", "", anaID, "id", id)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"refreshed":false`) {
		t.Fatalf("fresh: %d %s", rec.Code, rec.Body)
	}
	if w.actors.kept[alice.NodeID].Locked {
		t.Error("a profile kept a moment ago was read again")
	}

	// Kept two hours ago: read again, and her server says she approves them.
	w.actors.kept[alice.NodeID].FetchedAt = time.Now().Add(-2 * time.Hour)
	rec = w.call(w.h.RefreshPerson, http.MethodPost, "/activitypub/people/"+id+"/refresh", "", anaID, "id", id)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"refreshed":true`) {
		t.Fatalf("old: %d %s", rec.Code, rec.Body)
	}
	if !w.actors.kept[alice.NodeID].Locked {
		t.Error("what her server says now was not kept")
	}

	// Nobody from elsewhere under that id.
	if rec = w.call(w.h.RefreshPerson, http.MethodPost, "/activitypub/people/9999/refresh", "", anaID, "id", "9999"); rec.Code != http.StatusNotFound {
		t.Errorf("nobody: %d", rec.Code)
	}
}

// countingLimiter counts as the session store does, without expiring.
type countingLimiter struct{ counts map[string]int64 }

func (l *countingLimiter) Incr(key string, _ time.Duration) (int64, error) {
	if l.counts == nil {
		l.counts = map[string]int64{}
	}
	l.counts[key]++
	return l.counts[key], nil
}
func (l *countingLimiter) Del(keys ...string) error {
	for _, key := range keys {
		delete(l.counts, key)
	}
	return nil
}

// THE RULE THIS GUARDS (roadmap row 218): opening the profile of somebody
// elsewhere whom nobody here follows reads their three latest posts, their
// own and public, no reply and no repost, so that they can be judged
// before they are followed; once a day at most, and never once somebody
// here follows them or their server is refused.
func TestTheLatestPostsOfSomebodyNobodyFollows(t *testing.T) {
	note := func(n, extra string) string {
		id := aliceID + "/statuses/" + n
		return `{"id":"` + id + `/activity","type":"Create","actor":"` + aliceID + `","object":{"id":"` + id + `","type":"Note","attributedTo":"` + aliceID + `","content":"<p>Post ` + n + `</p>","to":["https://www.w3.org/ns/activitystreams#Public"]` + extra + `}}`
	}
	pages := map[string]string{
		aliceID + "/outbox": `{"type":"OrderedCollection","orderedItems":[` +
			note("6", "") + `,` +
			`{"id":"b","type":"Announce","actor":"` + aliceID + `","published":"2026-12-01T09:00:00Z","object":"https://other.example/n/2"},` +
			note("5", `,"inReplyTo":"https://other.example/n/1"`) + `,` +
			note("4", "") + `,` +
			note("3", `,"cc":["https://mastodon.example/users/alice/followers"],"to":[]`) + `,` +
			note("2", "") + `,` +
			note("1", "") +
			`]}`,
	}
	world := func() (*inboxWorld, *repositories.RemoteActor, string) {
		w := newInboxWorld()
		w.call(w.h.Lookup, http.MethodGet, "/activitypub/lookup?q=@alice@mastodon.example", "", anaID)
		var alice *repositories.RemoteActor
		for _, kept := range w.actors.kept {
			alice = kept
		}
		alice.FetchedAt = time.Now()
		w.fetcher.pages = pages
		w.withReposts()
		w.h.Limiter = &countingLimiter{}
		return w, alice, fmt.Sprint(alice.NodeID)
	}
	posts := func(w *inboxWorld, alice *repositories.RemoteActor) string {
		var kept []string
		for _, node := range w.nodes.people {
			if node.OwnerID == alice.NodeID && node.Type != constants.NodeBaseRepostType {
				kept = append(kept, node.Body)
			}
		}
		return strings.Join(kept, ", ")
	}

	w, alice, id := world()
	rec := w.call(w.h.RefreshPerson, http.MethodPost, "/activitypub/people/"+id+"/refresh", "", anaID, "id", id)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kept":3,"done":true`) {
		t.Fatalf("first: %d %s", rec.Code, rec.Body)
	}
	if got := posts(w, alice); got != "Post 6, Post 4, Post 2" {
		t.Errorf("kept %q", got)
	}

	// Opened again the same day, by anybody: not read again.
	w.nodes.people = nil
	rec = w.call(w.h.RefreshPerson, http.MethodPost, "/activitypub/people/"+id+"/refresh", "", anaID+1, "id", id)
	if !strings.Contains(rec.Body.String(), `"kept":0,"done":true`) || posts(w, alice) != "" {
		t.Errorf("again: %s, kept %q", rec.Body, posts(w, alice))
	}

	// Followed from here: what they post arrives, nothing is read.
	w, alice, id = world()
	w.follows.kept["out"] = &repositories.Follow{LocalID: anaID, RemoteID: alice.NodeID, Direction: repositories.FollowOut}
	w.call(w.h.RefreshPerson, http.MethodPost, "/activitypub/people/"+id+"/refresh", "", anaID, "id", id)
	if got := posts(w, alice); got != "" {
		t.Errorf("followed: kept %q", got)
	}

	// Their server refused.
	w, alice, id = world()
	w.blocks.domains = map[string]string{"mastodon.example": "spam"}
	w.call(w.h.RefreshPerson, http.MethodPost, "/activitypub/people/"+id+"/refresh", "", anaID, "id", id)
	if got := posts(w, alice); got != "" {
		t.Errorf("refused: kept %q", got)
	}
}
