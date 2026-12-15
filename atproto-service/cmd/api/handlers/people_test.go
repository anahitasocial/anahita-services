package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"atproto/bsky"

	"anahita-libs/constants"
	"anahita-libs/data/entities"

	"github.com/labstack/echo/v4"
)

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
// on Bluesky whom nobody here follows reads their three latest posts, their
// own, no reply and no repost, so that they can be judged before they are
// followed; once a day at most, and never once somebody here follows them,
// nor for somebody who asks not to be shown to people not signed in.
func TestTheLatestPostsOfSomebodyNobodyFollows(t *testing.T) {
	setup := func(followed bool) (*world, int64) {
		w := newWorld(t)
		alice := w.alice(followed)
		w.h.Limiter = &countingLimiter{}
		reply := feedItem(aliceDID, "3l3reply", "A reply", "")
		reply.Post.Record = json.RawMessage(`{"text":"A reply","reply":{"root":{"uri":"at://x"}}}`)
		w.bluesky.feeds[aliceDID] = []bsky.FeedItem{
			feedItem(aliceDID, "3l3e", "Fifth", ""),
			feedItem(bobDID, "3l3bob", "Bob's", `{"$type":"app.bsky.feed.defs#reasonRepost","uri":"at://`+aliceDID+`/app.bsky.feed.repost/3l3rp","indexedAt":"2026-10-01T08:00:00Z"}`),
			reply,
			feedItem(aliceDID, "3l3d", "Fourth", ""),
			feedItem(aliceDID, "3l3c", "Third", ""),
			feedItem(aliceDID, "3l3b", "Second", ""),
			feedItem(aliceDID, "3l3a", "First", ""),
		}
		return w, alice.NodeID
	}
	call := func(w *world, id, viewerID int64) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, fmt.Sprint("/atproto/people/", id, "/refresh"), nil)
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(fmt.Sprint(id))
		viewer := entities.NewViewer()
		viewer.ID, viewer.Authenticated = viewerID, true
		c.Set(constants.ViewerContextKey, viewer)
		_ = w.h.RefreshPerson(c)
		return rec
	}
	posts := func(w *world, id int64) string {
		var bodies []string
		for _, node := range w.nodes.kept {
			if node.OwnerID == id {
				bodies = append(bodies, node.Body)
			}
		}
		return strings.Join(bodies, ",")
	}

	w, id := setup(false)
	rec := call(w, id, anaID)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kept":3,"done":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if got := posts(w, id); got != "Third,Fourth,Fifth" {
		t.Errorf("kept %q", got)
	}
	if len(w.reposts.made) != 0 || w.keptAt(bsky.PostURI(bobDID, "3l3bob")) != nil {
		t.Error("a repost was read")
	}

	// Opened again the same day, by anybody: not read again.
	w.bluesky.feeds[aliceDID] = append([]bsky.FeedItem{feedItem(aliceDID, "3l3f", "Sixth", "")}, w.bluesky.feeds[aliceDID]...)
	if rec = call(w, id, anaID+1); !strings.Contains(rec.Body.String(), `"kept":0,"done":true`) || w.keptAt(bsky.PostURI(aliceDID, "3l3f")) != nil {
		t.Errorf("again: %s", rec.Body)
	}

	// Followed from here: what they post arrives, nothing is read.
	w, id = setup(true)
	call(w, id, anaID)
	if got := posts(w, id); got != "" {
		t.Errorf("followed: kept %q", got)
	}

	// Somebody who asks not to be shown to people not signed in.
	w, id = setup(false)
	for i := range w.bluesky.feeds[aliceDID] {
		w.bluesky.feeds[aliceDID][i].Post.Author.Labels = []bsky.ProfileLabel{{Val: bsky.NotToVisitors}}
	}
	call(w, id, anaID)
	if got := posts(w, id); got != "" {
		t.Errorf("not to visitors: kept %q", got)
	}

	// Nobody under that id.
	if rec = call(w, 99999, anaID); rec.Code != http.StatusNotFound {
		t.Errorf("nobody: %d", rec.Code)
	}
}
