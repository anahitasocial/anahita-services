package handlers

import (
	"encoding/json"
	"testing"
	"time"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/event"
	"atproto/bsky"
)

// THE RULE THIS GUARDS: a post from Bluesky changed there is changed here
// only as Bluesky allows (roadmap row 219): the first change, in its first
// five minutes, of its words, languages, labels added or alt text.
// Anything else leaves it as it is, as Bluesky still shows it.
func TestAPostFromBlueskyIsChangedOnlyAsBlueskyAllows(t *testing.T) {
	posted := time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC)
	now := posted.Add(time.Minute)

	w := newWorld(t)
	w.h.Now = func() time.Time { return now }
	author := w.alice(true)
	rkey := "3l3edit"
	uri := bsky.PostURI(aliceDID, rkey)
	keep := func(record string) {
		t.Helper()
		if err := w.h.keepPost(author, rkey, aPost(t, record)); err != nil {
			t.Fatal(err)
		}
	}
	body := func() string {
		t.Helper()
		kept := w.keptAt(uri)
		if kept == nil {
			t.Fatal("not kept")
		}
		return kept.Body
	}

	keep(`{"text":"Naomi at Tycho Station","createdAt":"2026-12-16T05:00:00Z","langs":["en"]}`)

	// Another link, where Bluesky lets only the words change: left.
	keep(`{"text":"Naomi at Tycho Station","createdAt":"2026-12-16T05:00:00Z","langs":["en"],
		"embed":{"$type":"app.bsky.embed.external","external":{"uri":"https://tycho.example","title":"Tycho","description":""}}}`)
	if got := body(); got != "Naomi at Tycho Station" {
		t.Fatalf("a change Bluesky does not allow was taken: %q", got)
	}

	// Its words, in its first five minutes: taken.
	keep(`{"text":"Naomi Nagata at Tycho Station","createdAt":"2026-12-16T05:00:00Z","langs":["en"]}`)
	if got := body(); got != "Naomi Nagata at Tycho Station" {
		t.Fatalf("a change Bluesky allows was not taken: %q", got)
	}

	// Heard again as it is now: nothing to change, and not refused.
	keep(`{"text":"Naomi Nagata at Tycho Station","createdAt":"2026-12-16T05:00:00Z","langs":["en"]}`)

	// A second change: left.
	keep(`{"text":"Naomi Nagata, at Tycho Station","createdAt":"2026-12-16T05:00:00Z","langs":["en"]}`)
	if got := body(); got != "Naomi Nagata at Tycho Station" {
		t.Fatalf("a second change was taken: %q", got)
	}

	// Another post, changed after five minutes: left.
	rkey, uri = "3l3late", bsky.PostURI(aliceDID, "3l3late")
	keep(`{"text":"Amos on Ceres","createdAt":"2026-12-16T05:00:00Z","langs":["en"]}`)
	now = posted.Add(6 * time.Minute)
	keep(`{"text":"Amos Burton on Ceres","createdAt":"2026-12-16T05:00:00Z","langs":["en"]}`)
	if got := body(); got != "Amos on Ceres" {
		t.Fatalf("a change after five minutes was taken: %q", got)
	}
}

// THE RULE THIS GUARDS: a post of somebody's own Bluesky account, kept
// here, changed there as Bluesky allows, is changed here too, once.
func TestOnesOwnPostChangedOnBlueskyIsChangedHere(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()
	w.h.Media = &fakeMedia{nodes: w.nodes}
	account := w.accounts.kept[anaID]
	posted := time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC)
	now := posted.Add(time.Minute)
	w.h.Now = func() time.Time { return now }

	if err := w.h.ownPosted(account, "3l3own", aPost(t, `{"text":"Stargate Command, level 28","createdAt":"2026-12-16T05:00:00Z"}`)); err != nil {
		t.Fatal(err)
	}
	kept := w.nodes.kept[len(w.nodes.kept)-1]
	kept.CreatedAt = posted
	id := kept.ID
	body := func() string {
		for _, node := range w.nodes.kept {
			if node.ID == id {
				return node.Body
			}
		}
		t.Fatal("gone")
		return ""
	}

	if err := w.h.ownPosted(account, "3l3own", aPost(t, `{"text":"Stargate Command, level 27","createdAt":"2026-12-16T05:00:00Z"}`)); err != nil {
		t.Fatal(err)
	}
	if got := body(); got != "Stargate Command, level 27" {
		t.Fatalf("not changed: %q", got)
	}
	// A second change: left.
	if err := w.h.ownPosted(account, "3l3own", aPost(t, `{"text":"Stargate Command, level 26","createdAt":"2026-12-16T05:00:00Z"}`)); err != nil {
		t.Fatal(err)
	}
	if got := body(); got != "Stargate Command, level 27" {
		t.Fatalf("changed twice: %q", got)
	}
}

// THE RULE THIS GUARDS: a post that went to Bluesky from here, changed
// here in its first five minutes there, is changed there too, once; later
// it stays there as it was.
func TestAPostChangedHereIsChangedOnBlueskyWhileItMayBe(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()
	posted := time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC)
	now := posted
	w.h.Now = func() time.Time { return now }

	note := &entities.AnahitaNode{
		ID: 80, Type: constants.NodeMediumNoteEntityType, Enabled: true, OwnerID: anaID, CreatedBy: anaID,
		Access: constants.AnahitaAccessPublic, Body: "Rocinante docks at Tycho", CreatedAt: posted,
	}
	w.nodes.kept = append(w.nodes.kept, note)
	payload := event.EventPayload{ObjectType: constants.NodeMediumNoteEntityType, ObjectID: 80}
	heard := func(name string) {
		t.Helper()
		w.heard(name, payload)
		if failed := w.drain(); len(failed) != 0 {
			t.Fatal(failed)
		}
	}
	there := func() string {
		t.Helper()
		out, _ := json.Marshal(w.writer.records["app.bsky.feed.post/"+w.sent.rows[0].RKey])
		post := &bsky.Post{}
		_ = json.Unmarshal(out, post)
		return post.Text
	}

	heard("node.medium.text-service.note.added.v1")
	w.sent.rows[0].CreatedAt = posted
	writes := len(w.writer.written)

	// Heard again unchanged: nothing written.
	now = posted.Add(time.Minute)
	heard("node.medium.text-service.note.edited.v1")
	if len(w.writer.written) != writes {
		t.Fatalf("written again unchanged: %v", w.writer.written)
	}

	// Changed in its first five minutes: written again, under its name.
	note.Body = "The Rocinante docks at Tycho Station"
	heard("node.medium.text-service.note.edited.v1")
	if got := there(); got != "The Rocinante docks at Tycho Station" || len(w.writer.written) != writes+1 {
		t.Fatalf("on Bluesky: %q, %v", got, w.writer.written)
	}

	// Changed again: Bluesky allows one change.
	note.Body = "The Rocinante docks at Tycho Station, at last"
	heard("node.medium.text-service.note.edited.v1")
	if got := there(); got != "The Rocinante docks at Tycho Station" {
		t.Fatalf("changed twice on Bluesky: %q", got)
	}
}

// THE RULE THIS GUARDS: a post changed here after its first five minutes
// on Bluesky stays there as it was.
func TestAPostChangedHereLaterStaysAsItWasOnBluesky(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()
	posted := time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC)
	now := posted
	w.h.Now = func() time.Time { return now }

	note := &entities.AnahitaNode{
		ID: 81, Type: constants.NodeMediumNoteEntityType, Enabled: true, OwnerID: anaID, CreatedBy: anaID,
		Access: constants.AnahitaAccessPublic, Body: "Amos on Ceres", CreatedAt: posted,
	}
	w.nodes.kept = append(w.nodes.kept, note)
	payload := event.EventPayload{ObjectType: constants.NodeMediumNoteEntityType, ObjectID: 81}
	w.heard("node.medium.text-service.note.added.v1", payload)
	if failed := w.drain(); len(failed) != 0 {
		t.Fatal(failed)
	}
	w.sent.rows[0].CreatedAt = posted
	writes := len(w.writer.written)

	now = posted.Add(6 * time.Minute)
	note.Body = "Amos Burton on Ceres"
	w.heard("node.medium.text-service.note.edited.v1", payload)
	if failed := w.drain(); len(failed) != 0 || len(w.writer.written) != writes {
		t.Fatalf("written after five minutes: %v, %v", failed, w.writer.written)
	}
}
