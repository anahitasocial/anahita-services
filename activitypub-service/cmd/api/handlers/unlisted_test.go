package handlers

import (
	"strings"
	"testing"

	"anahita-libs/data/entities"
)

// THE RULE THIS GUARDS (roadmap row 229 of anahita-web): a post addressed
// to everybody only in `cc`, unlisted, is kept as such, and an Update
// keeps it as its author addresses it now.
func TestAnUnlistedPostIsKeptAsSuch(t *testing.T) {
	w, _ := settledWorld()
	unlisted := strings.Replace(
		received(alicesNote, "<p>Quietly</p>", ""),
		`"to":["https://www.w3.org/ns/activitystreams#Public"],"cc":["`+aliceID+`/followers"]`,
		`"to":["`+aliceID+`/followers"],"cc":["https://www.w3.org/ns/activitystreams#Public"]`, 1)
	if unlisted == received(alicesNote, "<p>Quietly</p>", "") {
		t.Fatal("the addressing was not changed")
	}
	w.fromAlice(unlisted)
	kept, _ := w.nodes.find(func(n *entities.AnahitaNode) bool { return n.URI == alicesNote })
	if kept == nil || !kept.Unlisted {
		t.Fatalf("kept as %+v", kept)
	}

	// Its author makes it public: an Update says so.
	update := strings.Replace(received(alicesNote, "<p>Loudly</p>", `,"updated":"2026-09-02T12:00:00Z"`), `"type":"Create"`, `"type":"Update"`, 1)
	w.fromAlice(update)
	kept, _ = w.nodes.find(func(n *entities.AnahitaNode) bool { return n.URI == alicesNote })
	if kept == nil || kept.Unlisted || !strings.Contains(kept.Body, "Loudly") {
		t.Errorf("after the Update: %+v", kept)
	}

	other := "https://mastodon.example/users/alice/statuses/7"
	w.fromAlice(received(other, "<p>Out loud</p>", ""))
	if public, _ := w.nodes.find(func(n *entities.AnahitaNode) bool { return n.URI == other }); public == nil || public.Unlisted {
		t.Errorf("a public post: %+v", public)
	}
}
