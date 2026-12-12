package handlers

import (
	"net/http"
	"testing"
	"time"

	"activitypub/data/repositories"

	"anahita-libs/constants"
)

const eventAnswerID = "https://mastodon.example/activities/answer-1"

func eventAnswer(kind string) string {
	return `{"@context":"https://www.w3.org/ns/activitystreams","id":"` + eventAnswerID + `","type":"` + kind +
		`","actor":"` + aliceID + `","object":"` + eventURL + `"}`
}

// alicesAnswer is what Alice, kept here, answered Ana's supper, and
// whether the answer is kept for an Undo.
func (w *inboxWorld) alicesAnswer(t *testing.T, details *fakeEventDetails) (string, bool) {
	t.Helper()
	kept, _ := w.actors.ReadByURI(aliceID)
	if kept == nil {
		return "", false
	}
	follow, _ := w.follows.Read(eventID, kept.NodeID, repositories.FollowIn)
	return details.answers[kept.NodeID], follow != nil && follow.ActivityID == eventAnswerID
}

func (w *inboxWorld) answer(t *testing.T, body string) {
	t.Helper()
	if rec := w.fromAlice(body); rec.Code != http.StatusAccepted {
		t.Fatalf("%d for %s", rec.Code, body)
	}
}

// THE RULE THIS GUARDS (roadmap row 200, phase 2): somebody elsewhere
// answers an event here as Friendica does: Accept is going, TentativeAccept
// maybe, and Reject or an Undo takes the answer back. Nothing is sent back.
func TestAnswersToAnEventFromElsewhere(t *testing.T) {
	w, details := eventsWorld()

	w.answer(t, eventAnswer("Accept"))
	if got, kept := w.alicesAnswer(t, details); got != constants.EventRsvpGoing || !kept {
		t.Fatalf("after Accept: %q, kept %v", got, kept)
	}
	w.answer(t, eventAnswer("TentativeAccept"))
	if got, _ := w.alicesAnswer(t, details); got != constants.EventRsvpMaybe {
		t.Errorf("after TentativeAccept: %q", got)
	}
	w.answer(t, eventAnswer("Reject"))
	if got, kept := w.alicesAnswer(t, details); got != "" || kept {
		t.Errorf("after Reject: %q, kept %v", got, kept)
	}

	// An Undo of the answer, whole or by its address alone.
	for _, object := range []string{eventAnswer("Accept"), `"` + eventAnswerID + `"`} {
		w.answer(t, eventAnswer("Accept"))
		w.answer(t, `{"id":"https://mastodon.example/activities/undo-9","type":"Undo","actor":"`+aliceID+`","object":`+object+`}`)
		if got, kept := w.alicesAnswer(t, details); got != "" || kept {
			t.Errorf("after an Undo of %s: %q, kept %v", object, got, kept)
		}
	}

	if len(w.queue.sent) != 0 {
		t.Errorf("sent %+v", w.queue.sent)
	}
}

// Going when every place is taken is maybe; an event called off, or one
// that does not go out, takes no answer.
func TestAnswersToAnEventFromElsewhereKeepItsRules(t *testing.T) {
	w, details := eventsWorld()
	details.kept[eventID].Capacity = 1
	details.answers = map[int64]string{anaID: constants.EventRsvpGoing}

	w.answer(t, eventAnswer("Accept"))
	if got, _ := w.alicesAnswer(t, details); got != constants.EventRsvpMaybe {
		t.Errorf("going when full: %q, want maybe", got)
	}

	w.answer(t, eventAnswer("Reject"))
	now := time.Now()
	details.kept[eventID].CancelledAt = &now
	w.answer(t, eventAnswer("Accept"))
	if got, kept := w.alicesAnswer(t, details); got != "" || kept {
		t.Errorf("answering one called off: %q, kept %v", got, kept)
	}

	details.kept[eventID].CancelledAt = nil
	w.event().Access = constants.AnahitaAccessFollowers
	w.answer(t, eventAnswer("Accept"))
	if got, _ := w.alicesAnswer(t, details); got != "" {
		t.Errorf("answering one that stays here: %q", got)
	}
}
