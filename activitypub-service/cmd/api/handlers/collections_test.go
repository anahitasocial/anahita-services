package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"activitypub/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/event"
	"anahita-libs/timelines"
)

const (
	collectionID   = 600
	collectionUUID = "4f1c0a52-9a3e-4d8b-8f2c-2b6d7e1a9c31"
	collectionURL  = "https://api.example.org/ap/collections/" + collectionUUID
	// A post of Ana's nobody but her followers may see, and one of hers that
	// never went out.
	hiddenPostID, unsentPostID = 501, 502
)

// The citations from a collection to each post in it, as the graph keeps
// them, and what was taken away.
type citationEdges struct {
	services.GraphEdgeGRPCInterface
	edges   []*entities.AnahitaEdge
	deleted []int64
}

func (f *citationEdges) BatchReadByFilters(req *services.GraphEdgeBatchReadByFiltersRequest) ([]*entities.AnahitaEdge, error) {
	out := []*entities.AnahitaEdge{}
	for _, edge := range f.edges {
		if (req.NodeAID == 0 || edge.NodeAID == req.NodeAID) && (req.NodeBID == 0 || edge.NodeBID == req.NodeBID) {
			out = append(out, edge)
		}
	}
	return out, nil
}

func (f *citationEdges) BatchDelete(ids []int64) error {
	f.deleted = append(f.deleted, ids...)
	kept := []*entities.AnahitaEdge{}
	for _, edge := range f.edges {
		gone := false
		for _, id := range ids {
			gone = gone || edge.ID == id
		}
		if !gone {
			kept = append(kept, edge)
		}
	}
	f.edges = kept
	return nil
}

// collectionWorld is Ana with a follower elsewhere, Alice, whose note is
// kept here; and Ana's collection holding, in this order, Alice's note,
// Ana's note that went out, one that went out once and visitors may no
// longer see, and one that never went out.
func collectionWorld(t *testing.T) (*inboxWorld, *citationEdges, *repositories.RemoteActor) {
	t.Helper()
	w, alice := settledWorld()
	w.fromAlice(received(alicesNote, "<p>hi</p>", ""))
	hers, _ := w.nodes.find(func(n *entitiesNode) bool { return n.URI == alicesNote })
	if hers == nil {
		t.Fatal("her note was not kept")
	}

	post := func(id int64) *entities.AnahitaNode {
		n := anasNote()
		n.ID, n.UUID = id, ""
		return n
	}
	collection := anasNote()
	collection.ID, collection.UUID = collectionID, collectionUUID
	collection.Type = constants.NodeMediumCollectionEntityType
	collection.Name = "Beans"
	collection.Body = "What grew, **in order**."
	w.nodes.people = append(w.nodes.people, post(hiddenPostID), post(unsentPostID), collection)
	w.nodes.hidden = map[int64]bool{hiddenPostID: true}
	// The hidden one went out once, before it was closed to visitors: its
	// address is known, and still not listed.
	w.objects.kept[hiddenPostID] = &repositories.Object{NodeID: hiddenPostID, UUID: "0b7d3e1a-5c2f-4a6b-9d8e-1f2a3b4c5d6e", ActorID: anaID}

	citations := &citationEdges{}
	for place, id := range []int64{hers.ID, noteID, hiddenPostID, unsentPostID} {
		citations.edges = append(citations.edges, &entities.AnahitaEdge{
			ID: int64(900 + place), Type: constants.EdgeMediumCitationType,
			NodeAID: collectionID, NodeBID: id, Ordering: int32(place + 1),
		})
	}
	w.h.Edges = citations
	w.queue.sent = nil
	return w, citations, alice
}

func collectionEvent(action string) *event.EventPayload {
	return &event.EventPayload{
		Name:     "node.medium.curation-service.collection." + action + ".v1",
		ObjectID: collectionID, ObjectType: constants.NodeMediumCollectionEntityType,
	}
}

func itemEvent(action string, postID int64) *event.EventPayload {
	return &event.EventPayload{Name: "edge.item.curation." + action + ".v1", ObjectID: collectionID, TargetID: postID}
}

// createdOf are the Creates sent of one type of object.
func createdOf(w *inboxWorld, objectType string) []queued {
	out := []queued{}
	for _, each := range sentOfType(w, "Create") {
		if object, _ := each.payload["object"].(map[string]any); object["type"] == objectType {
			out = append(out, each)
		}
	}
	return out
}

func sentOfType(w *inboxWorld, kind string) []queued {
	out := []queued{}
	for _, each := range w.queue.sent {
		if each.payload["type"] == kind {
			out = append(out, each)
		}
	}
	return out
}

// THE RULE THIS GUARDS (roadmap row 66): a public collection goes to its
// author's followers as an OrderedCollection of the addresses of the posts
// in it, in its order, of the ones a visitor could see and other servers
// have; and a server that asks for it is given the same, at its own
// address, not as a note.
func TestACollectionGoesOutAsAnOrderedCollection(t *testing.T) {
	w, _, _ := collectionWorld(t)
	if err := w.h.HandleEvent(collectionEvent("added")); err != nil {
		t.Fatal(err)
	}
	created := createdOf(w, "OrderedCollection")
	if len(created) != 2 {
		t.Fatalf("queued %+v, want a Create for each server", w.queue.sent)
	}
	object, _ := created[0].payload["object"].(map[string]any)
	if created[0].payload["id"] != collectionURL+"/activity" || created[0].payload["actor"] != anaActor {
		t.Errorf("sent %v", created[0].payload)
	}
	if object["id"] != collectionURL || object["type"] != "OrderedCollection" || object["name"] != "Beans" ||
		object["attributedTo"] != anaActor || object["url"] != "https://example.org/collections/600" ||
		object["summary"] != "<p>What grew, <strong>in order</strong>.</p>" || object["totalItems"] != float64(2) {
		t.Errorf("the collection sent: %v", object)
	}
	items, _ := json.Marshal(object["orderedItems"])
	if string(items) != `["`+alicesNote+`","`+noteURL+`"]` {
		t.Errorf("items %s; want Alice's note, then Ana's", items)
	}
	if known := w.objects.kept[collectionID]; known == nil || known.Kind != repositories.KindCollection {
		t.Errorf("recorded %+v", known)
	}

	rec := w.get(w.h.Collection, "/ap/collections/"+collectionUUID, "uuid", collectionUUID)
	var served map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &served)
	if rec.Code != http.StatusOK || served["id"] != collectionURL || served["type"] != "OrderedCollection" || served["@context"] == nil {
		t.Errorf("served %d %v", rec.Code, served)
	}
	if rec := w.get(w.h.Note, "/ap/notes/"+collectionUUID, "uuid", collectionUUID); rec.Code != http.StatusNotFound {
		t.Errorf("served as a note: %d", rec.Code)
	}
	if rec := w.get(w.h.Collection, "/ap/collections/"+noteUUID, "uuid", noteUUID); rec.Code != http.StatusNotFound {
		t.Errorf("a note served as a collection: %d", rec.Code)
	}
}

// THE RULE THIS GUARDS: a post put in a collection that went out is an Add,
// and taken out a Remove, the collection its target, to its author's
// followers and to the post's author's server; then the collection again,
// as it now is. A post other servers do not have is told of to nobody.
func TestAPostPutInOrTakenOutIsAnAddOrARemove(t *testing.T) {
	w, citations, alice := collectionWorld(t)
	_ = w.h.HandleEvent(collectionEvent("added"))
	w.queue.sent = nil

	hers, _ := w.nodes.find(func(n *entitiesNode) bool { return n.URI == alicesNote })
	if err := w.h.HandleEvent(itemEvent("added", hers.ID)); err != nil {
		t.Fatal(err)
	}
	added := sentOfType(w, "Add")
	if len(added) == 0 {
		t.Fatalf("queued %+v, want an Add", w.queue.sent)
	}
	if added[0].payload["object"] != alicesNote || added[0].payload["target"] != collectionURL || added[0].payload["actor"] != anaActor {
		t.Errorf("the Add: %v", added[0].payload)
	}
	aliceInbox := alice.SharedInbox
	if aliceInbox == "" {
		aliceInbox = alice.Inbox
	}
	toAlice := false
	for _, each := range added {
		toAlice = toAlice || each.target == aliceInbox
	}
	if !toAlice {
		t.Errorf("Alice's server not told: %+v", added)
	}
	if cc, _ := added[0].payload["cc"].([]any); len(cc) != 2 || cc[1] != aliceID {
		t.Errorf("cc %v; want Ana's followers and Alice", added[0].payload["cc"])
	}
	if len(sentOfType(w, "Update")) == 0 {
		t.Error("the collection was not sent again")
	}

	// Taken out: a Remove.
	w.queue.sent = nil
	citations.edges = citations.edges[1:]
	_ = w.h.HandleEvent(itemEvent("deleted", hers.ID))
	if removed := sentOfType(w, "Remove"); len(removed) == 0 || removed[0].payload["object"] != alicesNote {
		t.Errorf("queued %+v, want a Remove of Alice's note", w.queue.sent)
	}
	update := sentOfType(w, "Update")
	if len(update) == 0 {
		t.Fatal("the collection was not sent again")
	}
	object, _ := update[0].payload["object"].(map[string]any)
	if items, _ := json.Marshal(object["orderedItems"]); string(items) != `["`+noteURL+`"]` {
		t.Errorf("items after %s", items)
	}

	// Put in, a post other servers do not have, or a visitor may not see.
	for _, id := range []int64{unsentPostID, hiddenPostID} {
		w.queue.sent = nil
		_ = w.h.HandleEvent(itemEvent("added", id))
		if len(w.queue.sent) != 0 {
			t.Errorf("post %d told of: %+v", id, w.queue.sent)
		}
	}
}

// THE RULE THIS GUARDS: an author elsewhere takes their own post out of a
// collection here with a Remove, as an author here can; nobody takes out
// somebody else's, and a Remove of anything else is theirs.
func TestAnAuthorElsewhereTakesTheirPostOut(t *testing.T) {
	w, citations, _ := collectionWorld(t)
	_ = w.h.HandleEvent(collectionEvent("added"))
	w.queue.sent = nil
	remove := func(post, target string) string {
		return `{"id":"https://mastodon.example/r/` + time.Now().Format("150405.000000") + `","type":"Remove","actor":"` + aliceID +
			`","object":"` + post + `","target":"` + target + `"}`
	}

	// Bob's note, from another server, is in it too.
	const bobsNote = "https://other.example/notes/9"
	bobs := anasNote()
	bobs.ID, bobs.UUID, bobs.URI, bobs.OwnerID, bobs.CreatedBy = 503, "", bobsNote, 4242, 4242
	w.nodes.people = append(w.nodes.people, bobs)
	citations.edges = append(citations.edges, &entities.AnahitaEdge{ID: 950, Type: constants.EdgeMediumCitationType, NodeAID: collectionID, NodeBID: 503, Ordering: 5})

	// Somebody else's post, here or elsewhere, and a Remove from her own
	// profile's pins.
	w.fromAlice(remove(noteURL, collectionURL))
	w.fromAlice(remove(bobsNote, collectionURL))
	w.fromAlice(remove(alicesNote, aliceID+"/collections/featured"))
	if len(citations.deleted) != 0 {
		t.Fatalf("taken out: %v", citations.deleted)
	}

	if rec := w.fromAlice(remove(alicesNote, collectionURL)); rec.Code != http.StatusAccepted {
		t.Fatalf("%d", rec.Code)
	}
	if len(citations.deleted) != 1 || citations.deleted[0] != 900 {
		t.Errorf("taken out %v; want her note's citation", citations.deleted)
	}
	if len(sentOfType(w, "Remove")) == 0 {
		t.Error("Ana's followers not told")
	}
}

// THE RULE THIS GUARDS: a collection deleted is a Delete of its own
// address.
func TestACollectionDeletedIsADelete(t *testing.T) {
	w, _, _ := collectionWorld(t)
	_ = w.h.HandleEvent(collectionEvent("added"))
	w.queue.sent = nil
	_ = w.h.HandleEvent(collectionEvent("deleted"))
	deleted := sentOfType(w, "Delete")
	if len(deleted) == 0 {
		t.Fatalf("queued %+v", w.queue.sent)
	}
	if gone, _ := deleted[0].payload["object"].(map[string]any); gone["id"] != collectionURL {
		t.Errorf("deleted %v", deleted[0].payload["object"])
	}
	// Its announcement with it (decision 55).
	announced := false
	for _, each := range deleted {
		if gone, _ := each.payload["object"].(map[string]any); gone["id"] == collectionURL+"/announcement" {
			announced = true
		}
	}
	if !announced {
		t.Errorf("its announcement was not deleted: %+v", deleted)
	}
}

// THE RULE THIS GUARDS (decision 55, the user, 2026-12-07): the servers
// that show no OrderedCollection are told of a collection by a post, once,
// when it first goes out: its title, its description, its page and its
// cover, with the collection's own address as an object link (FEP-e232),
// by which an Anahita server knows the two are one. A change to the
// collection sends no second post.
func TestACollectionIsAnnouncedOnceByAPost(t *testing.T) {
	w, _, _ := collectionWorld(t)
	for _, n := range w.nodes.people {
		if n.ID == collectionID {
			n.CoverFilename = "cover.jpg"
		}
	}
	if err := w.h.HandleEvent(collectionEvent("added")); err != nil {
		t.Fatal(err)
	}
	announced := createdOf(w, "Note")
	if len(announced) != 2 {
		t.Fatalf("queued %+v, want an announcement for each server", w.queue.sent)
	}
	if announced[0].payload["id"] != collectionURL+"/announcement/activity" {
		t.Errorf("sent %v", announced[0].payload)
	}
	note, _ := announced[0].payload["object"].(map[string]any)
	page := "https://example.org/collections/600"
	want := `<p><strong>Beans</strong></p><p>What grew, <strong>in order</strong>.</p><p><a href="` + page + `">` + page + `</a></p>`
	if note["id"] != collectionURL+"/announcement" || note["attributedTo"] != anaActor || note["content"] != want || note["url"] != page {
		t.Errorf("the announcement: %v", note)
	}
	tags, _ := note["tag"].([]any)
	link, _ := tags[len(tags)-1].(map[string]any)
	if len(tags) != 1 || link["type"] != "Link" || link["href"] != collectionURL || link["name"] != "Beans" ||
		link["mediaType"] != `application/ld+json; profile="https://www.w3.org/ns/activitystreams"` {
		t.Errorf("tags %v", note["tag"])
	}
	pictures, _ := note["attachment"].([]any)
	if len(pictures) != 1 {
		t.Errorf("its cover: %v", note["attachment"])
	}

	// Changed, the collection is sent again; the announcement is not.
	w.queue.sent = nil
	if err := w.h.HandleEvent(itemEvent("added", noteID)); err != nil {
		t.Fatal(err)
	}
	if len(createdOf(w, "Note")) != 0 {
		t.Errorf("announced again: %+v", w.queue.sent)
	}

	rec := w.get(w.h.CollectionAnnouncement, "/ap/collections/"+collectionUUID+"/announcement", "uuid", collectionUUID)
	var served map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &served)
	if rec.Code != http.StatusOK || served["id"] != collectionURL+"/announcement" || served["type"] != "Note" || served["@context"] == nil {
		t.Errorf("served %d %v", rec.Code, served)
	}
	if rec := w.get(w.h.CollectionAnnouncement, "/ap/collections/"+noteUUID+"/announcement", "uuid", noteUUID); rec.Code != http.StatusNotFound {
		t.Errorf("a note's announcement served: %d", rec.Code)
	}
}

// THE RULE THIS GUARDS (decisions 50 and 51, the user, 2026-12-07): a draft
// collection is sent nowhere, not when a post is put in it and not by the
// sweep; published, it goes out as it is then, with what it holds.
func TestADraftCollectionGoesNowhereUntilPublished(t *testing.T) {
	w, _, _ := collectionWorld(t)
	// The node the store keeps, not a copy of it.
	var collection *entitiesNode
	for _, n := range w.nodes.people {
		if n.ID == collectionID {
			collection = n
		}
	}
	if collection == nil {
		t.Fatal("no collection")
	}
	collection.Draft = true

	if err := w.h.HandleEvent(itemEvent("added", noteID)); err != nil {
		t.Fatal(err)
	}
	if err := w.h.HandleEvent(collectionEvent("edited")); err != nil {
		t.Fatal(err)
	}
	if len(w.queue.sent) != 0 || w.objects.kept[collectionID] != nil {
		t.Fatalf("a draft was sent: %+v", w.queue.sent)
	}

	collection.Draft = false
	if err := w.h.HandleEvent(collectionEvent("added")); err != nil {
		t.Fatal(err)
	}
	if len(sentOfType(w, "Create")) == 0 {
		t.Errorf("published, it was not sent: %+v", w.queue.sent)
	}
}

// THE RULE THIS GUARDS (the user, 2026-12-08, after the first collection
// on banu.io): a reply to a collection goes out, answering its
// announcement, the post every server was sent of it, so that a server
// that shows no collection shows the reply under that post; and a reply
// from elsewhere to the announcement, or to the collection itself, is kept
// under the collection.
func TestARepliedCollectionIsAnsweredAtItsAnnouncement(t *testing.T) {
	w, _, _ := collectionWorld(t)
	var collection *entities.AnahitaNode
	for _, n := range w.nodes.people {
		if n.ID == collectionID {
			collection = n
		}
	}
	collection.CommentStatus = true

	reply := anasReply(collectionID, collectionID)
	reply.ID = 701
	w.nodes.people = append(w.nodes.people, reply)

	// Before the collection went out, the reply stays here too.
	_ = w.h.HandleEvent(made(reply.ID))
	if len(w.queue.sent) != 0 {
		t.Fatalf("a reply under a collection that stayed here was sent: %+v", w.queue.sent)
	}

	if err := w.h.HandleEvent(collectionEvent("added")); err != nil {
		t.Fatal(err)
	}
	w.queue.sent = nil
	_ = w.h.HandleEvent(made(reply.ID))
	created := createdOf(w, "Note")
	if len(created) != 2 {
		t.Fatalf("queued %+v, want the reply for each server", w.queue.sent)
	}
	object, _ := created[0].payload["object"].(map[string]any)
	if object["id"] != replyURL || object["inReplyTo"] != collectionURL+"/announcement" {
		t.Errorf("sent as %v, answering %v", object["id"], object["inReplyTo"])
	}
	asked := w.get(w.h.Note, "/", "uuid", replyUUID)
	if asked.Code != http.StatusOK || !strings.Contains(asked.Body.String(), `"inReplyTo":"`+collectionURL+`/announcement"`) {
		t.Errorf("served %d %s", asked.Code, asked.Body.String())
	}

	// Alice answers the announcement, as Mastodon shows it: kept under the
	// collection.
	if rec := w.fromAlice(answerTo(collectionURL + "/announcement")); rec.Code != http.StatusAccepted {
		t.Fatalf("%d", rec.Code)
	}
	kept := w.keptAt(alicesAnswer)
	if kept == nil || kept.ParentID != collectionID || kept.RootID != collectionID {
		t.Fatalf("kept as %+v", kept)
	}
}

func TestAReplyToACollectionFromElsewhere(t *testing.T) {
	cases := map[string]struct {
		answers string
		kept    bool
	}{
		"the collection itself":               {collectionURL, true},
		"its announcement":                    {collectionURL + "/announcement", true},
		"the collection, at a note's address": {"https://api.example.org/ap/notes/" + collectionUUID, false},
		"a note, at a collection's address":   {"https://api.example.org/ap/collections/" + noteUUID, false},
		"something else under the collection": {collectionURL + "/announcement/activity", false},
	}
	for name, c := range cases {
		w, _, _ := collectionWorld(t)
		for _, n := range w.nodes.people {
			if n.ID == collectionID {
				n.CommentStatus = true
			}
		}
		_ = w.h.HandleEvent(collectionEvent("added"))
		_ = w.h.HandleEvent(made(noteID))
		w.fromAlice(answerTo(c.answers))
		if kept := w.keptAt(alicesAnswer) != nil; kept != c.kept {
			t.Errorf("%s: kept %v, want %v", name, kept, c.kept)
		}
	}
}

// THE RULE THIS GUARDS (decisions 47 and 58): a timeline goes out as a
// collection does, an OrderedCollection, each of its items an object of
// its own: the post its object, its caption the summary, its date the startTime from the
// first moment of what it names, with datePrecision, Anahita's own word,
// declared in the context. A server that knows none of it finds the posts
// through object.
func TestATimelineGoesOutWithEachItemsDate(t *testing.T) {
	w, citations, _ := collectionWorld(t)
	for _, node := range w.nodes.people {
		if node.ID == collectionID {
			node.Type = constants.NodeMediumTimelineEntityType
		}
	}
	citations.edges[0].Meta = timelines.Meta(&timelines.Item{Date: "1912", Precision: timelines.Year, Caption: "The Titanic leaves Southampton.\nFour days later, the ice."})
	citations.edges[1].Meta = timelines.Meta(&timelines.Item{Date: "1969-07-20T16:17-04:00", Precision: timelines.Minute})

	event := collectionEvent("added")
	event.Name = "node.medium.curation-service.timeline.added.v1"
	event.ObjectType = constants.NodeMediumTimelineEntityType
	if err := w.h.HandleEvent(event); err != nil {
		t.Fatal(err)
	}
	created := createdOf(w, "OrderedCollection")
	if len(created) != 2 {
		t.Fatalf("queued %+v, want a Create for each server", w.queue.sent)
	}
	object, _ := created[0].payload["object"].(map[string]any)
	items, _ := json.Marshal(object["orderedItems"])
	want := `[{"type":"Object","object":"` + alicesNote + `","summary":"The Titanic leaves Southampton.\nFour days later, the ice.","startTime":"1912-01-01T00:00:00Z","datePrecision":"year"},` +
		`{"type":"Object","object":"` + noteURL + `","startTime":"1969-07-20T16:17:00-04:00","datePrecision":"minute"}]`
	var got, wanted any
	_ = json.Unmarshal(items, &got)
	_ = json.Unmarshal([]byte(want), &wanted)
	if gotJSON, _ := json.Marshal(got); string(gotJSON) != func() string { w, _ := json.Marshal(wanted); return string(w) }() {
		t.Errorf("items %s\nwant  %s", items, want)
	}
	context, _ := json.Marshal(created[0].payload["@context"])
	if !strings.Contains(string(context), `"datePrecision":"anahita:datePrecision"`) {
		t.Errorf("context %s", context)
	}

	rec := w.get(w.h.Collection, "/ap/collections/"+collectionUUID, "uuid", collectionUUID)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"datePrecision":"year"`) {
		t.Errorf("served %d %s", rec.Code, rec.Body.String())
	}
}
