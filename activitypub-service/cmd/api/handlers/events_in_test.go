package handlers

import (
	"net/http"
	"testing"
	"time"

	"activitypub/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/event"
)

const alicesEvent = "https://mastodon.example/events/supper"

func alicesEventSent(kind, starts, status, to string) string {
	return `{"@context":"https://www.w3.org/ns/activitystreams","id":"https://mastodon.example/activities/` + kind + `-` + starts + status +
		`","type":"` + kind + `","actor":"` + aliceID + `","object":{"id":"` + alicesEvent + `","type":"Event","attributedTo":"` + aliceID +
		`","name":"Winter supper","content":"<p>At the hall.</p>","startTime":"` + starts + `","endTime":"2027-01-09T21:00:00Z",` +
		`"timezone":"Europe/London","eventStatus":"https://schema.org/` + status + `","to":["` + to + `"]}}`
}

// eventsElsewhereWorld has Alice kept here, and followed by Ana or not.
func eventsElsewhereWorld(t *testing.T, followed bool) (*inboxWorld, *fakeEventDetails, *repositories.RemoteActor) {
	t.Helper()
	w, details := eventsWorld()
	w.call(w.h.Lookup, http.MethodGet, "/activitypub/lookup?q=@alice@mastodon.example", "", anaID)
	alice, _ := w.actors.ReadByURI(aliceID)
	if alice == nil {
		t.Fatal("alice was not kept")
	}
	if followed {
		_ = w.follows.Save(&repositories.Follow{LocalID: anaID, RemoteID: alice.NodeID, Direction: repositories.FollowOut,
			ActivityID: "https://api.example.org/ap/activities/f", State: repositories.FollowAccepted})
	}
	w.queue.sent = nil
	return w, details, alice
}

func (w *inboxWorld) keptEvent() *entities.AnahitaNode {
	node, _ := w.nodes.ReadByURI(alicesEvent)
	if node == nil || node.ID == 0 {
		return nil
	}
	return node
}

// THE RULE THIS GUARDS (roadmap row 200, phase 3): an event sent by
// somebody elsewhere whom somebody here follows is kept as an event of its
// own kind, hosted by them; its changes follow it, and calling it off or
// moving it tells whoever answered here. Their Delete takes it away.
func TestAnEventFromElsewhereIsKept(t *testing.T) {
	w, details, alice := eventsElsewhereWorld(t, true)

	w.answer(t, alicesEventSent("Create", "2027-01-09T18:00:00Z", "EventScheduled", "https://www.w3.org/ns/activitystreams#Public"))
	kept := w.keptEvent()
	if kept == nil || kept.Type != constants.NodeActorActivityPubEventEntityType || kept.Name != "Winter supper" ||
		kept.Body != "At the hall." || !kept.StartsAt.Equal(time.Date(2027, 1, 9, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("kept %+v", kept)
	}
	if got := details.kept[kept.ID]; got == nil || got.HostID != alice.NodeID || got.TimezoneName != "Europe/London" {
		t.Errorf("details %+v", got)
	}

	// Moved, then called off: told once each.
	w.answer(t, alicesEventSent("Update", "2027-01-09T19:00:00Z", "EventScheduled", "https://www.w3.org/ns/activitystreams#Public"))
	w.answer(t, alicesEventSent("Update", "2027-01-09T19:00:00Z", "EventCancelled", "https://www.w3.org/ns/activitystreams#Public"))
	w.answer(t, alicesEventSent("Update", "2027-01-09T19:00:00Z", "EventCancelled", "https://www.w3.org/ns/activitystreams#Public"))
	if len(details.moved) != 1 || len(details.cancelled) != 1 {
		t.Errorf("moved %v, called off %v", details.moved, details.cancelled)
	}
	if len(w.queue.sent) != 0 {
		t.Errorf("sent %+v", w.queue.sent)
	}

	w.answer(t, `{"id":"https://mastodon.example/activities/delete-1","type":"Delete","actor":"`+aliceID+`","object":"`+alicesEvent+`"}`)
	if w.keptEvent() != nil {
		t.Error("still kept after its Delete")
	}
}

// Nobody here follows the organiser, or it is not for everybody: not kept.
func TestAnEventFromElsewhereNobodyFollows(t *testing.T) {
	w, _, _ := eventsElsewhereWorld(t, false)
	w.answer(t, alicesEventSent("Create", "2027-01-09T18:00:00Z", "EventScheduled", "https://www.w3.org/ns/activitystreams#Public"))
	if w.keptEvent() != nil {
		t.Error("kept, with nobody here following its organiser")
	}

	w, _, _ = eventsElsewhereWorld(t, true)
	w.answer(t, alicesEventSent("Create", "2027-01-09T18:00:00Z", "EventScheduled", aliceID+"/followers"))
	if w.keptEvent() != nil {
		t.Error("kept, though it is for her followers alone")
	}
}

// Answering it from here is sent to its organiser: going as Accept, maybe
// as TentativeAccept, and taken back as the Undo of the last. Heard twice,
// sent once.
func TestAnsweringAnEventElsewhere(t *testing.T) {
	w, details, _ := eventsElsewhereWorld(t, true)
	w.answer(t, alicesEventSent("Create", "2027-01-09T18:00:00Z", "EventScheduled", "https://www.w3.org/ns/activitystreams#Public"))
	kept := w.keptEvent()
	if kept == nil {
		t.Fatal("not kept")
	}
	answered := &event.EventPayload{Name: "event.actor.rsvp.v1", ObjectID: anaID, TargetID: kept.ID}
	hear := func(rsvp string) []queued {
		t.Helper()
		details.answers = map[int64]string{}
		if rsvp != "" {
			details.answers[anaID] = rsvp
		}
		w.queue.sent = nil
		for i := 0; i < 2; i++ {
			if err := w.h.HandleEvent(answered); err != nil {
				t.Fatal(err)
			}
		}
		return w.queue.sent
	}

	sent := hear(constants.EventRsvpGoing)
	if len(sent) != 1 || sent[0].payload["type"] != "Accept" || sent[0].payload["object"] != alicesEvent ||
		sent[0].payload["actor"] != anaActor || sent[0].target != aliceID+"/inbox" {
		t.Fatalf("going: %+v", sent)
	}
	sent = hear(constants.EventRsvpMaybe)
	if len(sent) != 1 || sent[0].payload["type"] != "TentativeAccept" {
		t.Fatalf("maybe: %+v", sent)
	}
	maybeID := sent[0].payload["id"]
	sent = hear("")
	if len(sent) != 1 || sent[0].payload["type"] != "Undo" {
		t.Fatalf("taken back: %+v", sent)
	}
	undone, _ := sent[0].payload["object"].(map[string]any)
	if undone["type"] != "TentativeAccept" || undone["id"] != maybeID || undone["object"] != alicesEvent {
		t.Errorf("undid %v", undone)
	}
	if left, _ := w.follows.Read(anaID, kept.ID, repositories.FollowOut); left != nil {
		t.Errorf("still kept: %+v", left)
	}
}
