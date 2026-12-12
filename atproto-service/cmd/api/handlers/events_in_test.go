package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"atproto/bsky"
	"atproto/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/event"
)

// fakeAnswers is atproto_answers: which RSVP record of whose gave which
// answer to which event.
type fakeAnswers struct {
	kept map[string]int64
}

func (f *fakeAnswers) Save(actorID int64, rkey string, eventID int64) error {
	f.kept[fmt.Sprint(actorID, "/", rkey)] = eventID
	return nil
}

func (f *fakeAnswers) Take(actorID int64, rkey string) (int64, bool, error) {
	key := fmt.Sprint(actorID, "/", rkey)
	eventID := f.kept[key]
	delete(f.kept, key)
	if eventID == 0 {
		return 0, false, nil
	}
	prefix := fmt.Sprint(actorID, "/")
	for other, id := range f.kept {
		if id == eventID && len(other) > len(prefix) && other[:len(prefix)] == prefix {
			return eventID, true, nil
		}
	}
	return eventID, false, nil
}

// answersWorld is Ana's supper written to Bluesky, and Alice, on Bluesky,
// who is not followed from here.
type answersWorld struct {
	*writing
	events  *fakeEvents
	answers *fakeAnswers
	graph   *fakeGraph
	// The supper's record, as an RSVP names it.
	eventURI string
}

func newAnswersWorld(t *testing.T) *answersWorld {
	w, events, _ := eventsWorld(t)
	graph := &fakeGraph{likes: map[string]bool{}, follows: map[string]bool{}, blocked: map[string]bool{}}
	answers := &fakeAnswers{kept: map[string]int64{}}
	w.h.Relations, w.h.Answers = fakeRelations{fakeGraph: graph}, answers
	w.heard("event.actor.saved.v1", event.EventPayload{ObjectID: anasEventID, TargetID: anasEventID})
	w.settle()
	a := &answersWorld{writing: w, events: events, answers: answers, graph: graph}
	for _, row := range w.sent.rows {
		if row.Kind == repositories.SentEvent {
			a.eventURI = bsky.RecordURI(anaDID, bsky.CalendarEventCollection, row.RKey)
		}
	}
	if a.eventURI == "" {
		t.Fatal("the supper was not written")
	}
	return a
}

// rsvp is Alice's record `rkey` heard: made with a status, or deleted
// when the status is empty.
func (a *answersWorld) rsvp(rkey, status, subject string) {
	a.t.Helper()
	commit := map[string]any{"operation": "delete", "collection": bsky.CalendarRsvpCollection, "rkey": rkey}
	if status != "" {
		commit["operation"] = "create"
		commit["record"] = bsky.OutRsvp{
			Type: bsky.CalendarRsvpCollection, Status: status,
			Subject: bsky.Ref{URI: subject, CID: "cid-x"},
		}
	}
	raw, _ := json.Marshal(map[string]any{"did": aliceDID, "kind": "commit", "commit": commit})
	var heard bsky.Event
	if err := json.Unmarshal(raw, &heard); err != nil {
		a.t.Fatal(err)
	}
	a.h.HeardAnswer(context.Background(), &heard)
}

func (a *answersWorld) alicesAnswer() string {
	kept, _ := a.actors.ReadByDID(aliceDID)
	if kept == nil {
		return "nobody kept"
	}
	return a.events.answers[kept.NodeID]
}

// THE RULE THIS GUARDS (roadmap row 200, phase 5): an RSVP on Bluesky that
// names an event's record written from here is an answer to the event,
// by whoever made it, followed from here or not: going, interested as
// maybe, not going or the record deleted taking it back.
func TestAnswersFromBluesky(t *testing.T) {
	a := newAnswersWorld(t)
	if wanted, _ := a.h.AnswersWanted(); len(wanted) != 1 {
		t.Fatalf("answers are not listened for: %v", wanted)
	}

	a.rsvp("3lrsvp1", bsky.RsvpGoing, a.eventURI)
	if got := a.alicesAnswer(); got != constants.EventRsvpGoing {
		t.Fatalf("going: %q", got)
	}
	a.rsvp("3lrsvp1", bsky.RsvpInterested, a.eventURI)
	if got := a.alicesAnswer(); got != constants.EventRsvpMaybe {
		t.Errorf("interested: %q", got)
	}
	a.rsvp("3lrsvp1", bsky.RsvpNotGoing, a.eventURI)
	if got := a.alicesAnswer(); got != "" {
		t.Errorf("not going: %q", got)
	}

	// Deleted: taken back, but not while another of hers still answers.
	a.rsvp("3lrsvp1", bsky.RsvpGoing, a.eventURI)
	a.rsvp("3lrsvp2", bsky.RsvpGoing, a.eventURI)
	a.rsvp("3lrsvp1", "", "")
	if got := a.alicesAnswer(); got != constants.EventRsvpGoing {
		t.Errorf("one of two deleted: %q", got)
	}
	a.rsvp("3lrsvp2", "", "")
	if got := a.alicesAnswer(); got != "" {
		t.Errorf("both deleted: %q", got)
	}
}

// An RSVP to anything not written from here, or one written from here, is
// not an answer.
func TestOnlyAnswersToEventsFromHere(t *testing.T) {
	a := newAnswersWorld(t)
	elsewhere := bsky.RecordURI(bobDID, bsky.CalendarEventCollection, "3lsomeevent")
	a.rsvp("3lrsvp1", bsky.RsvpGoing, elsewhere)
	if len(a.events.answers) != 0 {
		t.Errorf("an answer to an event elsewhere was kept: %v", a.events.answers)
	}

	// Ana's own, written from here when she answered here.
	a.sent.rows = append(a.sent.rows, &repositories.Sent{ID: 99, Kind: repositories.SentRsvp, DID: aliceDID, RKey: "3lours"})
	a.rsvp("3lours", bsky.RsvpGoing, a.eventURI)
	if len(a.events.answers) != 0 {
		t.Errorf("a record written from here was taken as an answer: %v", a.events.answers)
	}
}

// Going, when every place is taken, is maybe; the event's host blocking
// them, or rules to agree to, take no answer.
func TestAnswersFromBlueskyFollowTheRules(t *testing.T) {
	a := newAnswersWorld(t)
	a.events.places = 1
	a.events.answers[7] = constants.EventRsvpGoing
	a.rsvp("3lrsvp1", bsky.RsvpGoing, a.eventURI)
	if got := a.alicesAnswer(); got != constants.EventRsvpMaybe {
		t.Errorf("full: %q", got)
	}

	a = newAnswersWorld(t)
	a.events.rules = true
	a.rsvp("3lrsvp1", bsky.RsvpGoing, a.eventURI)
	if len(a.answers.kept) != 0 || len(a.events.answers) != 0 {
		t.Errorf("an event with rules took an answer: %v", a.events.answers)
	}

	a = newAnswersWorld(t)
	alice := a.alice(false)
	a.graph.blocked[fmt.Sprint(anasEventID, ">", alice.NodeID)] = true
	a.rsvp("3lrsvp1", bsky.RsvpGoing, a.eventURI)
	if len(a.events.answers) != 0 {
		t.Errorf("a blocked profile answered: %v", a.events.answers)
	}
}

// Nothing written to Bluesky from here: nothing is listened for.
func TestNoAnswersWantedWithoutEvents(t *testing.T) {
	w, _, _ := eventsWorld(t)
	w.h.Answers = &fakeAnswers{kept: map[string]int64{}}
	if wanted, _ := w.h.AnswersWanted(); len(wanted) != 0 {
		t.Errorf("wanted %v", wanted)
	}
}
