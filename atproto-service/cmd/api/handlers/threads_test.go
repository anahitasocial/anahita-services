package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"atproto/bsky"

	"anahita-libs/constants"
	"anahita-libs/data/entities"

	"github.com/labstack/echo/v4"
)

// threadPost is a reply as getPostThread gives it: by `did` (`handle`),
// answering `parent`, with `labels` on its writer and replies under it.
func threadPost(t *testing.T, did, handle, rkey, parent string, labels []bsky.ProfileLabel, replies ...bsky.ThreadPost) bsky.ThreadPost {
	t.Helper()
	post := bsky.ThreadPost{Type: bsky.ThreadViewPost, Replies: replies}
	post.Post.URI = bsky.PostURI(did, rkey)
	post.Post.Author.DID, post.Post.Author.Handle, post.Post.Author.Labels = did, handle, labels
	post.Post.Record = json.RawMessage(`{"text":"` + rkey + `","reply":{"root":{"uri":"` + parent + `"},"parent":{"uri":"` + parent + `"}}}`)
	return post
}

// THE RULE THIS GUARDS (roadmap row 217): opening a thread from Bluesky
// reads its replies there, everybody's, though nobody here follows whoever
// wrote them, and replies to those in turn; kept with whoever wrote them,
// and only what answers the post it is under, by somebody who does not ask
// to be kept from people who are not signed in, and who is not refused.
func TestAThreadFromBlueskyIsReadWhole(t *testing.T) {
	w := newWorld(t)
	alice := w.alice(true)
	if err := w.h.keepPost(alice, "3l3root", aPost(t, `{"text":"Beans? 1/2"}`)); err != nil {
		t.Fatal(err)
	}
	root := w.keptAt(bsky.PostURI(aliceDID, "3l3root"))
	// As the graph keeps a post from elsewhere.
	stored := w.nodes.find(func(n *entities.AnahitaNode) bool { return n.ID == root.ID })
	stored.Enabled, stored.Access = true, constants.AnahitaAccessPublic
	// Nobody here follows her any more, and nobody ever followed Bob.
	w.actors.followed[alice.NodeID] = false

	const (
		carolDID = "did:plc:cccccccccccccccccccccccc"
		zoeDID   = "did:plc:zzzzzzzzzzzzzzzzzzzzzzzz"
	)
	w.bluesky.profiles[bobDID] = &bsky.Profile{DID: bobDID, Handle: "bob.bsky.social", DisplayName: "Bob"}
	w.bluesky.profiles[carolDID] = &bsky.Profile{DID: carolDID, Handle: "carol.bsky.social"}
	w.bluesky.profiles[zoeDID] = &bsky.Profile{DID: zoeDID, Handle: "zoe.refused.example"}
	w.h.Blocks = fakeBlocks{"refused.example": true}

	bobs := bsky.PostURI(bobDID, "3l3bob")
	gone := bsky.ThreadPost{Type: "app.bsky.feed.defs#notFoundPost"}
	w.bluesky.threads = map[string]*bsky.ThreadPost{root.URI: {
		Type: bsky.ThreadViewPost,
		Replies: []bsky.ThreadPost{
			threadPost(t, aliceDID, "alice.bsky.social", "3l3second", root.URI, nil),
			threadPost(t, bobDID, "bob.bsky.social", "3l3bob", root.URI, nil,
				threadPost(t, aliceDID, "alice.bsky.social", "3l3tobob", bobs, nil)),
			threadPost(t, carolDID, "carol.bsky.social", "3l3carol", root.URI, []bsky.ProfileLabel{{Val: bsky.NotToVisitors}}),
			threadPost(t, zoeDID, "zoe.refused.example", "3l3zoe", root.URI, nil),
			threadPost(t, bobDID, "bob.bsky.social", "3l3stray", bsky.PostURI(bobDID, "3l3other"), nil),
			gone,
		},
	}}

	call := func(id int64) *httptest.ResponseRecorder {
		path := fmt.Sprint("/atproto/threads/", id, "/refresh")
		req := httptest.NewRequest(http.MethodPost, path, nil)
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(req, rec)
		c.SetParamNames("id")
		c.SetParamValues(fmt.Sprint(id))
		viewer := entities.NewViewer()
		viewer.ID, viewer.Authenticated = anaID, true
		c.Set(constants.ViewerContextKey, viewer)
		_ = w.h.RefreshThread(c)
		return rec
	}

	// Done here at once: there is no Later in the tests.
	rec := call(root.ID)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kept":3,"done":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if k := w.keptAt(bsky.PostURI(aliceDID, "3l3second")); k == nil || k.ParentID != root.ID || k.OwnerID != alice.NodeID {
		t.Errorf("her second part: %+v", k)
	}
	bob := w.keptAt("at://" + bobDID)
	kept := w.keptAt(bobs)
	if bob == nil || kept == nil || kept.ParentID != root.ID || kept.OwnerID != bob.ID {
		t.Fatalf("Bob's reply: %+v by %+v", kept, bob)
	}
	if k := w.keptAt(bsky.PostURI(aliceDID, "3l3tobob")); k == nil || k.ParentID != kept.ID {
		t.Errorf("her answer to Bob: %+v", k)
	}
	for what, uri := range map[string]string{
		"by somebody kept from visitors": bsky.PostURI(carolDID, "3l3carol"),
		"by somebody refused":            bsky.PostURI(zoeDID, "3l3zoe"),
		"answering another post":         bsky.PostURI(bobDID, "3l3stray"),
	} {
		if w.keptAt(uri) != nil {
			t.Errorf("a reply %s was kept", what)
		}
	}
	if w.keptAt("at://"+carolDID) != nil || w.keptAt("at://"+zoeDID) != nil {
		t.Error("whoever wrote a reply that is not kept was kept")
	}

	// Asked again, by a reply's id, given its root as the graph does:
	// nothing new, and nothing kept twice.
	w.nodes.find(func(n *entities.AnahitaNode) bool { return n.ID == kept.ID }).RootID = root.ID
	if rec = call(kept.ID); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kept":0`) {
		t.Fatalf("again: %d %s", rec.Code, rec.Body)
	}
	// Nothing at all under that id.
	if rec = call(9999); rec.Code != http.StatusNotFound {
		t.Errorf("nothing: %d", rec.Code)
	}
}
