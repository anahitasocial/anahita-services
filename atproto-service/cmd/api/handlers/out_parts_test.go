package handlers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/event"
	"anahita-libs/federation"

	"atproto/bsky"
)

// A note too long for one post on Bluesky, as the web app no longer sends
// one: 433 letters, in three sentences.
const tooLong = "Did you know that Anahita's privacy levels rest on two questions: is the viewer signed in, and how are they connected to you? A post, profile, collection or timeline can be visible to everyone, to people signed in to your server, to your followers, to people you follow, to mutual followers, or to you alone. The idea of “Local-only content” has been part of the design since Anahita was first written in PHP, more than 15 years ago."

// textOn is the words of a post on Bluesky, and what it answers.
func textOn(t *testing.T, w *writing, rkey string) (string, string) {
	t.Helper()
	record, ok := w.writer.records[bsky.PostCollection+"/"+rkey]
	if !ok {
		return "", ""
	}
	out, _ := json.Marshal(record)
	post := &bsky.Post{}
	if err := json.Unmarshal(out, post); err != nil {
		t.Fatal(err)
	}
	return post.Text, post.Answers()
}

// THE RULE THIS GUARDS (roadmap row 224 of anahita-web): a note too long
// for one post on Bluesky goes there as a thread of its own, each part
// answering the one before, with nothing cut and no link back; and it
// goes from there whole when it is deleted here.
func TestALongNoteGoesToBlueskyAsAThread(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()

	w.nodes.kept = append(w.nodes.kept, &entities.AnahitaNode{
		ID: 130, Type: constants.NodeMediumNoteEntityType, Enabled: true, OwnerID: anaID, CreatedBy: anaID,
		Access: constants.AnahitaAccessPublic, Body: tooLong,
	})
	note := event.EventPayload{ObjectType: constants.NodeMediumNoteEntityType, ObjectID: 130}
	w.heard("node.medium.text-service.note.added.v1", note)
	if failed := w.drain(); len(failed) != 0 {
		t.Fatal(failed)
	}

	head, _ := w.sent.Read("post", 130, 0)
	parts, _ := w.sent.Parts(130, 0)
	if head == nil || len(parts) != 2 {
		t.Fatalf("written as %v and %d parts", head, len(parts))
	}
	words, answers := textOn(t, w, head.RKey)
	all := []string{words}
	if answers != "" {
		t.Errorf("the post itself answers %s", answers)
	}
	previous := head.RKey
	for _, part := range parts {
		words, answers := textOn(t, w, part.RKey)
		if answers != bsky.PostURI(anaDID, previous) {
			t.Errorf("part %d answers %q, not the one before it", part.Part, answers)
		}
		all = append(all, words)
		previous = part.RKey
	}
	for _, words := range all {
		if len([]rune(words)) > bsky.PostMax || strings.Contains(words, "…") || strings.Contains(words, "/notes/130") {
			t.Errorf("a part was cut or links back: %q", words)
		}
	}
	if strings.Join(all, " ") != tooLong {
		t.Errorf("words were lost:\n%q", all)
	}

	// Deleted here, every part goes from there.
	w.heard("node.medium.text-service.note.deleted.v1", note)
	if failed := w.drain(); len(failed) != 0 || len(w.writer.records) != 0 {
		t.Errorf("after it was deleted: %v, %d there", failed, len(w.writer.records))
	}
	if parts, _ := w.sent.Parts(130, 0); len(parts) != 0 {
		t.Errorf("%d parts still remembered", len(parts))
	}
}

// THE RULE THIS GUARDS: a write that stops partway through, tried again,
// writes the same parts under the same names, none twice.
func TestALongNoteTriedAgainWritesEachPartOnce(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()

	w.nodes.kept = append(w.nodes.kept, &entities.AnahitaNode{
		ID: 131, Type: constants.NodeMediumNoteEntityType, Enabled: true, OwnerID: anaID, CreatedBy: anaID,
		Access: constants.AnahitaAccessPublic, Body: tooLong,
	})
	w.heard("node.medium.text-service.note.added.v1", event.EventPayload{ObjectType: constants.NodeMediumNoteEntityType, ObjectID: 131})
	waiting := append([]federation.Delivery(nil), w.queue.waiting...)
	w.queue.waiting = nil
	if len(waiting) != 1 {
		t.Fatalf("%d waiting", len(waiting))
	}

	// The post and its first part written, then the server stops.
	w.writer.failAfter = w.writer.creates + 2
	if err := w.h.Write(context.Background(), waiting[0]); err == nil {
		t.Fatal("a write that stopped partway through did not fail")
	}
	if err := w.h.Write(context.Background(), waiting[0]); err != nil {
		t.Fatal(err)
	}
	if parts, _ := w.sent.Parts(131, 0); len(parts) != 2 || len(w.writer.records) != 3 {
		t.Errorf("%d parts remembered, %d records there", len(parts), len(w.writer.records))
	}
}

// THE RULE THIS GUARDS: an answer from here to a note that went as a
// thread of its own goes under its last part, where the thread goes on.
func TestAnAnswerToALongNoteGoesUnderItsLastPart(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()

	w.nodes.kept = append(w.nodes.kept,
		&entities.AnahitaNode{
			ID: 132, Type: constants.NodeMediumNoteEntityType, Enabled: true, OwnerID: anaID, CreatedBy: anaID,
			Access: constants.AnahitaAccessPublic, Body: tooLong,
		},
		&entities.AnahitaNode{
			ID: 133, Type: constants.NodeMediumNoteEntityType, Enabled: true, OwnerID: anaID, CreatedBy: anaID,
			ParentID: 132, RootID: 132, Body: "And it federates.",
		},
	)
	for _, id := range []int64{132, 133} {
		w.heard("node.medium.text-service.note.added.v1", event.EventPayload{ObjectType: constants.NodeMediumNoteEntityType, ObjectID: id, Part: int(id - 131)})
		if failed := w.drain(); len(failed) != 0 {
			t.Fatal(failed)
		}
	}
	parts, _ := w.sent.Parts(132, 0)
	answer, _ := w.sent.Read("post", 133, 0)
	if len(parts) != 2 || answer == nil {
		t.Fatalf("%d parts, answer %v", len(parts), answer)
	}
	if _, answers := textOn(t, w, answer.RKey); answers != bsky.PostURI(anaDID, parts[1].RKey) {
		t.Errorf("the answer goes under %q, not the last part", answers)
	}
}

// THE RULE THIS GUARDS: a long note changed here while Bluesky allows has
// as many parts there as its words now need: those no longer needed are
// taken away.
func TestALongNoteChangedHereHasThePartsItNeeds(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()
	posted := time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC)
	now := posted
	w.h.Now = func() time.Time { return now }

	note := &entities.AnahitaNode{
		ID: 134, Type: constants.NodeMediumNoteEntityType, Enabled: true, OwnerID: anaID, CreatedBy: anaID,
		Access: constants.AnahitaAccessPublic, Body: tooLong, CreatedAt: posted,
	}
	w.nodes.kept = append(w.nodes.kept, note)
	payload := event.EventPayload{ObjectType: constants.NodeMediumNoteEntityType, ObjectID: 134}
	w.heard("node.medium.text-service.note.added.v1", payload)
	if failed := w.drain(); len(failed) != 0 {
		t.Fatal(failed)
	}
	for _, row := range w.sent.rows {
		row.CreatedAt = posted
	}

	now = posted.Add(time.Minute)
	note.Body = "Did you know that Anahita's privacy levels rest on two questions?"
	w.heard("node.medium.text-service.note.edited.v1", payload)
	if failed := w.drain(); len(failed) != 0 {
		t.Fatal(failed)
	}
	head, _ := w.sent.Read("post", 134, 0)
	if words, _ := textOn(t, w, head.RKey); words != note.Body {
		t.Errorf("on Bluesky: %q", words)
	}
	if parts, _ := w.sent.Parts(134, 0); len(parts) != 0 || len(w.writer.records) != 1 {
		t.Errorf("%d parts remembered, %d records there", len(parts), len(w.writer.records))
	}
	if head.EditedAt == nil {
		t.Error("the change was not remembered")
	}
}
