package handlers

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/event"
)

const (
	eventID   = 700
	eventUUID = "6a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"
	eventURL  = "https://api.example.org/ap/events/" + eventUUID
)

// fakeEventDetails is what only an event has, as the graph keeps it, and
// the answers to it, by who answered.
type fakeEventDetails struct {
	kept    map[int64]*entities.EventDetails
	answers map[int64]string
	// What was called off, and what whoever answered was told had moved.
	cancelled, moved []int64
}

func (f *fakeEventDetails) Save(details *entities.EventDetails) error {
	saved := *details
	if was := f.kept[details.NodeID]; was != nil {
		saved.CancelledAt = was.CancelledAt
		if was.HostID > 0 {
			saved.HostID = was.HostID
		}
	}
	f.kept[details.NodeID] = &saved
	return nil
}

func (f *fakeEventDetails) Cancel(eventID, _ int64) (bool, error) {
	details := f.kept[eventID]
	if details == nil || details.CancelledAt != nil {
		return false, nil
	}
	now := time.Now()
	details.CancelledAt = &now
	f.cancelled = append(f.cancelled, eventID)
	return true, nil
}

func (f *fakeEventDetails) AnnounceChange(eventID, _ int64) error {
	f.moved = append(f.moved, eventID)
	return nil
}

func (f *fakeEventDetails) Rsvp(eventID, personID int64, rsvp string) (string, error) {
	if f.answers == nil {
		f.answers = map[int64]string{}
	}
	details := f.kept[eventID]
	if rsvp == "" {
		delete(f.answers, personID)
		return constants.EventRsvpSaved, nil
	}
	if details == nil {
		return constants.EventRsvpMissing, nil
	}
	if details.CancelledAt != nil {
		return constants.EventRsvpClosed, nil
	}
	going := uint32(0)
	for who, answer := range f.answers {
		if who != personID && answer == constants.EventRsvpGoing {
			going++
		}
	}
	if rsvp == constants.EventRsvpGoing && details.Capacity > 0 && going >= details.Capacity {
		return constants.EventRsvpFull, nil
	}
	f.answers[personID] = rsvp
	return constants.EventRsvpSaved, nil
}

func (f *fakeEventDetails) Read(ids []int64, personID int64) (map[int64]*entities.EventDetails, error) {
	out := map[int64]*entities.EventDetails{}
	for _, id := range ids {
		if details, ok := f.kept[id]; ok {
			copied := *details
			copied.ViewerRsvp = f.answers[personID]
			out[id] = &copied
		}
	}
	return out, nil
}

// anasEvent is a supper Ana made, in London's time: its address and
// where to join it online are for whoever is going alone.
func anasEvent() *entities.AnahitaNode {
	e := entities.NewAnahitaNode()
	e.ID, e.UUID, e.Alias = eventID, eventUUID, "harvest-supper"
	e.Type = constants.NodeActorEventEntityType
	e.Name = "Harvest supper"
	e.Body = "Bring a dish. #garden"
	e.Access, e.Enabled = "public", true
	e.CreatedBy = anaID
	e.StartsAt = time.Date(2026, 12, 19, 18, 0, 0, 0, time.UTC)
	e.EndsAt = time.Date(2026, 12, 19, 21, 0, 0, 0, time.UTC)
	e.GeoAddress = "12 Cedar Lane"
	e.CreatedAt = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	e.UpdatedAt = e.CreatedAt
	return e
}

func eventsWorld() (*inboxWorld, *fakeEventDetails) {
	w := notesWorld()
	w.nodes.people = append(w.nodes.people, anasEvent())
	details := &fakeEventDetails{kept: map[int64]*entities.EventDetails{
		eventID: {NodeID: eventID, TimezoneName: "Europe/London", OnlineURL: "https://meet.example/secret"},
	}}
	w.h.Events = details
	w.queue.sent = nil
	return w, details
}

func eventSaved() *event.EventPayload {
	return &event.EventPayload{Name: "event.actor.saved.v1", ObjectID: eventID, TargetID: eventID}
}

// activities are what was sent, each once however many inboxes it went to.
func activities(sent []queued) []queued {
	seen := map[any]bool{}
	out := []queued{}
	for _, each := range sent {
		if !seen[each.payload["id"]] {
			seen[each.payload["id"]] = true
			out = append(out, each)
		}
	}
	return out
}

func (w *inboxWorld) event() *entities.AnahitaNode {
	for _, node := range w.nodes.people {
		if node.ID == eventID {
			return node
		}
	}
	return nil
}

// THE RULE THIS GUARDS (roadmap row 200, phase 1): an event anybody may see
// goes out with its host, as an `Event` saying when it is in its own zone,
// and never where it is held, where to join it online, or who is going.
// Heard of twice, it is sent once.
func TestAnEventGoesOutWithItsHost(t *testing.T) {
	w, _ := eventsWorld()

	for i := 0; i < 2; i++ {
		if err := w.h.HandleEvent(eventSaved()); err != nil {
			t.Fatal(err)
		}
	}

	created := activities(createdOf(w, "Event"))
	if len(created) != 1 || len(activities(w.queue.sent)) != 1 {
		t.Fatalf("sent %+v", w.queue.sent)
	}
	object := created[0].payload["object"].(map[string]any)
	if object["id"] != eventURL || object["attributedTo"] != anaActor || object["name"] != "Harvest supper" {
		t.Errorf("sent %v", object)
	}
	if object["startTime"] != "2026-12-19T18:00:00Z" || object["timezone"] != "Europe/London" ||
		object["eventStatus"] != "https://schema.org/EventScheduled" {
		t.Errorf("when: %v", object)
	}
	content, _ := object["content"].(string)
	if !strings.HasPrefix(content, "<p>Saturday 19 December 2026, 18:00 to 21:00, Europe/London</p>") ||
		!strings.Contains(content, "Bring a dish.") {
		t.Errorf("content %q", content)
	}
	whole, _ := json.Marshal(created[0].payload)
	for _, secret := range []string{"Cedar Lane", "meet.example"} {
		if strings.Contains(string(whole), secret) {
			t.Errorf("%s was sent: %s", secret, whole)
		}
	}

	// A server that asks for it is given the same.
	rec := w.get(w.h.Event, "/ap/events/"+eventUUID, "uuid", eventUUID)
	var served map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &served)
	if rec.Code != 200 || served["id"] != eventURL || served["type"] != "Event" || served["@context"] == nil {
		t.Errorf("served %d %v", rec.Code, served)
	}
}

// Changed, it goes again as an Update; called off, as an Update saying so;
// deleted, as a Delete. Archived, nothing is sent.
func TestAnEventsChangesFollowIt(t *testing.T) {
	w, details := eventsWorld()
	_ = w.h.HandleEvent(eventSaved())

	// The profile's own edit, then its details saved, of one change: sent
	// once.
	w.event().Name = "Harvest supper, moved"
	_ = w.h.HandleEvent(&event.EventPayload{Name: "node.actor.actor.event.edited.v1", ObjectID: eventID, TargetID: eventID})
	_ = w.h.HandleEvent(eventSaved())
	if updates := activities(sentOfType(w, "Update")); len(updates) != 1 {
		t.Fatalf("updates %+v", updates)
	}

	// Called off.
	now := time.Now()
	details.kept[eventID].CancelledAt = &now
	_ = w.h.HandleEvent(eventSaved())
	updates := activities(sentOfType(w, "Update"))
	if len(updates) != 2 {
		t.Fatalf("updates %+v", updates)
	}
	object := updates[1].payload["object"].(map[string]any)
	content, _ := object["content"].(string)
	if object["eventStatus"] != "https://schema.org/EventCancelled" || !strings.HasPrefix(content, "<p>Cancelled. It was Saturday") {
		t.Errorf("called off: %v", object)
	}

	// Archived: nothing.
	archived := time.Now()
	w.event().ArchivedAt = &archived
	before := len(w.queue.sent)
	_ = w.h.HandleEvent(&event.EventPayload{Name: "node.actor.actor.event.archived.v1", ObjectID: eventID})
	_ = w.h.HandleEvent(eventSaved())
	if len(w.queue.sent) != before {
		t.Errorf("sent of an archived event: %+v", w.queue.sent[before:])
	}

	// Deleted.
	w.event().ArchivedAt = nil
	w.event().Enabled = false
	_ = w.h.HandleEvent(&event.EventPayload{Name: "node.actor.actor.event.deleted.v1", ObjectID: eventID})
	deletes := activities(sentOfType(w, "Delete"))
	if len(deletes) != 1 {
		t.Fatalf("deletes %+v", deletes)
	}
	if gone, _ := deletes[0].payload["object"].(map[string]any); gone["id"] != eventURL || deletes[0].payload["actor"] != anaActor {
		t.Errorf("deleted %v", deletes[0].payload)
	}
}

// An event nobody but its followers may see, or whose host is not on the
// fediverse, stays here, and is not served.
func TestAnEventThatStaysHere(t *testing.T) {
	for name, change := range map[string]func(*inboxWorld){
		"open to its followers alone": func(w *inboxWorld) { w.event().Access = "followers" },
		"by somebody not on it":       func(w *inboxWorld) { w.accounts.enabled[anaID] = false },
	} {
		t.Run(name, func(t *testing.T) {
			w, _ := eventsWorld()
			change(w)
			_ = w.h.HandleEvent(eventSaved())
			if len(w.queue.sent) != 0 {
				t.Errorf("sent %+v", w.queue.sent)
			}
			if rec := w.get(w.h.Event, "/ap/events/"+eventUUID, "uuid", eventUUID); rec.Code != 404 {
				t.Errorf("served: %d", rec.Code)
			}
		})
	}
}

// An event a group here hosts goes out from the group, to its followers,
// with the group as its audience.
func TestAGroupsEventGoesOutFromTheGroup(t *testing.T) {
	w, bajor := groupHereWorld()
	w.nodes.people = append(w.nodes.people, anasEvent())
	w.h.Events = &fakeEventDetails{kept: map[int64]*entities.EventDetails{
		eventID: {NodeID: eventID, TimezoneName: "Europe/London", HostID: bajor.ID},
	}}
	w.follows.byActor = map[int64][]string{bajorID: {lemmyInbox}}

	_ = w.h.HandleEvent(eventSaved())

	created := activities(createdOf(w, "Event"))
	if len(created) != 1 || created[0].actorID != bajorID || created[0].target != lemmyInbox {
		t.Fatalf("sent %+v", w.queue.sent)
	}
	object := created[0].payload["object"].(map[string]any)
	if object["attributedTo"] != bajorActor || object["audience"] != bajorActor {
		t.Errorf("sent %v", object)
	}
}
