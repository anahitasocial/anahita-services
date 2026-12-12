package handlers

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"atproto/bsky"
	"atproto/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/event"
	an_handlers "anahita-libs/handlers"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const anasEventID = 90

// fakeEvents is what only an event has, as the graph keeps it, and who
// answered what.
type fakeEvents struct {
	kept    map[int64]*entities.EventDetails
	answers map[int64]string
	// Places for those going, none meaning as many as come, and whether
	// the event has rules to agree to.
	places int
	rules  bool
}

func (f *fakeEvents) Rsvp(eventID, personID int64, rsvp string) (string, error) {
	if f.rules && rsvp != "" {
		return "", status.Error(codes.FailedPrecondition, an_handlers.RulesNotAgreed)
	}
	if rsvp == constants.EventRsvpGoing && f.places > 0 && f.answers[personID] != rsvp {
		going := 0
		for _, answer := range f.answers {
			if answer == constants.EventRsvpGoing {
				going++
			}
		}
		if going >= f.places {
			return constants.EventRsvpFull, nil
		}
	}
	if rsvp == "" {
		delete(f.answers, personID)
	} else {
		f.answers[personID] = rsvp
	}
	return constants.EventRsvpSaved, nil
}

func (f *fakeEvents) Read(ids []int64, personID int64) (map[int64]*entities.EventDetails, error) {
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

// eventsWorld is Ana, with a Bluesky account connected, and a supper she
// made, in London's time, held at her home.
func eventsWorld(t *testing.T) (*writing, *fakeEvents, *entities.AnahitaNode) {
	w, _ := writingWorld(t)
	w.connect()
	events := &fakeEvents{
		kept:    map[int64]*entities.EventDetails{anasEventID: {NodeID: anasEventID, TimezoneName: "Europe/London"}},
		answers: map[int64]string{},
	}
	w.h.Events = events
	supper := &entities.AnahitaNode{
		ID: anasEventID, Type: constants.NodeActorEventEntityType, Enabled: true, CreatedBy: anaID,
		Access: constants.AnahitaAccessPublic, Name: "Winter supper", Body: "Bring a dish.", GeoAddress: "12 Cedar Lane",
		StartsAt:  time.Date(2027, 1, 9, 18, 0, 0, 0, time.UTC),
		EndsAt:    time.Date(2027, 1, 9, 21, 0, 0, 0, time.UTC),
		CreatedAt: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC),
	}
	w.nodes.kept = append(w.nodes.kept, supper)
	return w, events, supper
}

func (w *writing) recordsOf(collection string) []string {
	var out []string
	for key, record := range w.writer.records {
		if strings.HasPrefix(key, collection+"/") {
			raw, _ := json.Marshal(record)
			out = append(out, string(raw))
		}
	}
	return out
}

func (w *writing) settle() {
	w.t.Helper()
	if failed := w.drain(); len(failed) != 0 {
		w.t.Fatal(failed)
	}
}

// THE RULE THIS GUARDS (roadmap row 200, phase 4): an event anybody may see
// is written as its host's calendar record, with a post leading to its
// page, saying in person and never where; changed, the record is written
// again and the post stays; deleted, both go.
func TestAnEventGoesToBlueskyWithItsHost(t *testing.T) {
	w, events, supper := eventsWorld(t)
	saved := event.EventPayload{ObjectID: anasEventID, TargetID: anasEventID}

	w.heard("event.actor.saved.v1", saved)
	w.heard("event.actor.saved.v1", saved)
	w.settle()

	records := w.recordsOf(bsky.CalendarEventCollection)
	if len(records) != 1 {
		t.Fatalf("event records %v", records)
	}
	for _, want := range []string{
		`"$type":"community.lexicon.calendar.event"`, `"name":"Winter supper"`, `"description":"Bring a dish."`,
		`"startsAt":"2027-01-09T18:00:00.000Z"`, `"mode":"community.lexicon.calendar.event#inperson"`,
		`"status":"community.lexicon.calendar.event#scheduled"`, `"uri":"https://anahita.example/events/90"`,
	} {
		if !strings.Contains(records[0], want) {
			t.Errorf("the record lacks %s:\n%s", want, records[0])
		}
	}
	if strings.Contains(records[0], "Cedar") {
		t.Errorf("where it is held was written: %s", records[0])
	}
	posts := w.recordsOf(bsky.PostCollection)
	if len(posts) != 1 || !strings.Contains(posts[0], `Winter supper\nSaturday 9 January 2027, 18:00 to 21:00, Europe/London`) ||
		!strings.Contains(posts[0], `"uri":"https://anahita.example/events/90"`) {
		t.Fatalf("posts %v", posts)
	}

	// Called off: the record says so; the post stays as it was.
	now := time.Now()
	events.kept[anasEventID].CancelledAt = &now
	w.heard("event.actor.saved.v1", saved)
	w.settle()
	if records := w.recordsOf(bsky.CalendarEventCollection); len(records) != 1 || !strings.Contains(records[0], "#cancelled") {
		t.Errorf("after it was called off: %v", records)
	}
	if len(w.recordsOf(bsky.PostCollection)) != 1 {
		t.Error("the post was written again")
	}

	// Deleted: both go.
	deleted := time.Now()
	supper.DeletedAt = &deleted
	w.heard("node.actor.actor.event.deleted.v1", event.EventPayload{ObjectID: anasEventID})
	w.settle()
	if left := len(w.recordsOf(bsky.CalendarEventCollection)) + len(w.recordsOf(bsky.PostCollection)); left != 0 {
		t.Errorf("%d left after it was deleted", left)
	}
}

// One for followers alone is not written.
func TestAnEventForFollowersStaysOffBluesky(t *testing.T) {
	w, _, supper := eventsWorld(t)
	supper.Access = constants.AnahitaAccessFollowers
	w.heard("event.actor.saved.v1", event.EventPayload{ObjectID: anasEventID, TargetID: anasEventID})
	w.settle()
	if len(w.writer.records) != 0 {
		t.Errorf("written: %v", w.writer.records)
	}
}

// An answer here, by somebody who connected an account, is an RSVP record
// in theirs naming the event's record: going, maybe as interested, and
// taken away with the answer.
func TestAnAnswerGoesToBluesky(t *testing.T) {
	w, events, _ := eventsWorld(t)
	w.heard("event.actor.saved.v1", event.EventPayload{ObjectID: anasEventID, TargetID: anasEventID})
	w.settle()
	answered := event.EventPayload{ObjectID: anaID, TargetID: anasEventID}

	events.answers[anaID] = constants.EventRsvpGoing
	w.heard("event.actor.rsvp.v1", answered)
	w.settle()
	rsvps := w.recordsOf(bsky.CalendarRsvpCollection)
	var eventRKey string
	for _, row := range w.sent.rows {
		if row.Kind == repositories.SentEvent {
			eventRKey = row.RKey
		}
	}
	if len(rsvps) != 1 || !strings.Contains(rsvps[0], `"status":"community.lexicon.calendar.rsvp#going"`) ||
		!strings.Contains(rsvps[0], `"cid":"cid-`+eventRKey+`"`) ||
		!strings.Contains(rsvps[0], `"uri":"at://`+anaDID+`/community.lexicon.calendar.event/`+eventRKey+`"`) {
		t.Fatalf("rsvps %v", rsvps)
	}

	events.answers[anaID] = constants.EventRsvpMaybe
	w.heard("event.actor.rsvp.v1", answered)
	w.settle()
	if rsvps := w.recordsOf(bsky.CalendarRsvpCollection); len(rsvps) != 1 || !strings.Contains(rsvps[0], "#interested") {
		t.Errorf("maybe: %v", rsvps)
	}

	delete(events.answers, anaID)
	w.heard("event.actor.rsvp.v1", answered)
	w.settle()
	if rsvps := w.recordsOf(bsky.CalendarRsvpCollection); len(rsvps) != 0 {
		t.Errorf("taken back: %v", rsvps)
	}
}
