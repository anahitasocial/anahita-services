package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// A note of Alice's as her server gives it when asked: answering `to`,
// open to everybody unless `public` is false, with `replies` as its list.
func alicesReplyAt(id, to string, public bool, replies string) string {
	audience := `"to":["https://www.w3.org/ns/activitystreams#Public"]`
	if !public {
		audience = `"to":["` + aliceID + `/followers"]`
	}
	extra := ""
	if to != "" {
		extra += `,"inReplyTo":"` + to + `"`
	}
	if replies != "" {
		extra += `,"replies":` + replies
	}
	return `{"id":"` + id + `","type":"Note","attributedTo":"` + aliceID + `","content":"<p>` + id + `</p>","published":"2026-09-01T12:00:00Z",` + audience + extra + `}`
}

// THE RULE THIS GUARDS (roadmap row 217): opening a thread that began on
// another server reads its public replies from there, everybody's, though
// nobody here follows whoever wrote them, and replies to those in turn; and
// keeps only what the thread's own server, or the reply's, says is a
// public reply to the post that lists it.
func TestAThreadFromElsewhereIsReadWhole(t *testing.T) {
	w, alice := settledWorld()
	w.fromAlice(received(alicesNote, "<p>Beans? 1/3</p>", ""))
	root := w.keptAt(alicesNote)
	if root == nil {
		t.Fatal("her note was not kept")
	}
	// Nobody here follows her any more: her replies would not be sent here.
	_ = w.follows.Delete(anaID, alice.NodeID, "out")

	const (
		second    = "https://mastodon.example/users/alice/statuses/2"
		under     = "https://mastodon.example/users/alice/statuses/3"
		private   = "https://mastodon.example/users/alice/statuses/4"
		elsewhere = "https://mastodon.example/users/alice/statuses/5"
		refused   = "https://refused.example/users/zoe/statuses/6"
	)
	w.blocks.domains["refused.example"] = ""
	w.fetcher.pages = map[string]string{
		// Mastodon's: the first page given whole, the next by its address.
		alicesNote: alicesReplyAt(alicesNote, "", true, `{"id":"`+alicesNote+`/replies","type":"Collection",`+
			`"first":{"type":"CollectionPage","items":["`+second+`"],"next":"`+alicesNote+`/replies?page=2"}}`),
		alicesNote + "/replies?page=2": `{"type":"CollectionPage","items":["` + private + `","` + elsewhere + `","` + refused + `"]}`,
		second:                         alicesReplyAt(second, alicesNote, true, `"`+second+`/replies"`),
		second + "/replies":            `{"type":"OrderedCollection","orderedItems":["` + under + `"]}`,
		under:                          alicesReplyAt(under, second, true, ""),
		private:                        alicesReplyAt(private, alicesNote, false, ""),
		elsewhere:                      alicesReplyAt(elsewhere, "https://mastodon.example/users/alice/statuses/99", true, ""),
		refused:                        `{"id":"` + refused + `","type":"Note","attributedTo":"https://refused.example/users/zoe","inReplyTo":"` + alicesNote + `","to":["https://www.w3.org/ns/activitystreams#Public"],"content":"<p>no</p>"}`,
	}

	id := fmt.Sprint(root.ID)
	rec := w.call(w.h.RefreshThread, http.MethodPost, "/activitypub/threads/"+id+"/refresh", "", anaID, "id", id)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kept":2,"done":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	kept := w.keptAt(second)
	if kept == nil || kept.ParentID != root.ID {
		t.Fatalf("her second part: %+v", kept)
	}
	if k := w.keptAt(under); k == nil || k.ParentID != kept.ID {
		t.Errorf("the reply to it: %+v", k)
	}
	for what, address := range map[string]string{
		"for her followers only": private, "answering another post": elsewhere, "from a refused server": refused,
	} {
		if w.keptAt(address) != nil {
			t.Errorf("a reply %s was kept", what)
		}
	}
	for _, asked := range w.fetcher.asked {
		if strings.HasPrefix(asked, "https://refused.example") {
			t.Error("a refused server was asked")
		}
	}

	// Asked again, by the reply's id: nothing new, and nothing kept twice.
	id = fmt.Sprint(kept.ID)
	rec = w.call(w.h.RefreshThread, http.MethodPost, "/activitypub/threads/"+id+"/refresh", "", anaID, "id", id)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kept":0`) {
		t.Fatalf("again: %d %s", rec.Code, rec.Body)
	}

	// A post here, or nothing at all: not a thread from elsewhere.
	here := fmt.Sprint(noteID)
	if rec = w.call(w.h.RefreshThread, http.MethodPost, "/activitypub/threads/"+here+"/refresh", "", anaID, "id", here); rec.Code != http.StatusNotFound {
		t.Errorf("a post here: %d", rec.Code)
	}
	if rec = w.call(w.h.RefreshThread, http.MethodPost, "/activitypub/threads/9999/refresh", "", anaID, "id", "9999"); rec.Code != http.StatusNotFound {
		t.Errorf("nothing: %d", rec.Code)
	}
}
