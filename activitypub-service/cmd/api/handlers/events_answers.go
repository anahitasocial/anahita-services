package handlers

import (
	"context"
	"log"

	"activitypub/ap"
	"activitypub/data/repositories"
	"activitypub/remote"

	an_handlers "anahita-libs/handlers"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/permissions"
)

// Answers from the fediverse to an event here (roadmap row 200, phase 2),
// as Friendica sends them, to the event's address: `Accept` is going,
// `TentativeAccept` maybe, and `Reject`, or an `Undo` of either, takes the
// answer back. An answer is a follow of the event, as one from here is,
// made through the same rules: the event goes out and may be answered,
// the places are given under the graph's lock, and going when every place
// is taken is maybe. Nobody is sent anything back.

// isEventAnswer says whether an activity answers an event here.
func (h *Handlers) isEventAnswer(activity *ap.Activity) bool {
	return h.addresses.EventUUIDOf(activity.ObjectID()) != ""
}

// rsvpOf is the answer an activity gives an event: going, maybe, or ""
// for none.
func rsvpOf(kind string) string {
	switch kind {
	case "Accept":
		return constants.EventRsvpGoing
	case "TentativeAccept":
		return constants.EventRsvpMaybe
	}
	return ""
}

// eventAnswered is somebody elsewhere answering an event here.
func (h *Handlers) eventAnswered(ctx context.Context, from *remote.Actor, activity *ap.Activity) error {
	event := h.personByUUID(h.addresses.EventUUIDOf(activity.ObjectID()))
	if !isEventHere(event) {
		return nil
	}
	rsvp := rsvpOf(activity.Type)
	if rsvp == "" {
		return h.eventUnanswered(from, event)
	}
	if activity.ID == "" || len(activity.ID) > 512 {
		return nil
	}
	if host, _ := h.eventGoesOut(event); host == nil {
		return nil
	}

	answerer, err := h.known(ctx, from)
	if err != nil {
		return err
	}
	relation, err := h.Relations.Read(event.ID, answerer.ID)
	if err != nil {
		return err
	}
	if relation != nil && relation.IsServerBlocked {
		return nil
	}
	viewer := entities.NewViewer()
	viewer.ID, viewer.Authenticated = answerer.ID, true
	if !permissions.CanRsvp(viewer, event, relation) {
		return nil
	}

	result, err := h.Events.Rsvp(event.ID, answerer.ID, rsvp)
	if result == constants.EventRsvpFull {
		result, err = h.Events.Rsvp(event.ID, answerer.ID, constants.EventRsvpMaybe)
	}
	if an_handlers.IsRulesNotAgreed(err) {
		// An event with rules, which nobody elsewhere can agree to here.
		log.Printf("%s answers %s, which has rules: not taken", from.ID, event.Alias)
		return nil
	}
	if err != nil || result != constants.EventRsvpSaved {
		// Over, called off or gone: nothing to answer.
		return err
	}

	// Kept, so that an Undo naming only the answer finds the event.
	return h.Follows.Save(&repositories.Follow{
		LocalID: event.ID, RemoteID: answerer.ID, Direction: repositories.FollowIn,
		ActivityID: activity.ID, State: repositories.FollowAccepted,
	})
}

// eventAnswerUndone is an Undo of an answer: of the activity itself, or of
// its address alone, found by what was kept.
func (h *Handlers) eventAnswerUndone(from *remote.Actor, undone *ap.Activity, undoneID string) (bool, error) {
	if undone != nil && h.isEventAnswer(undone) {
		if undone.ActorID() != "" && undone.ActorID() != from.ID {
			return true, nil
		}
		event := h.personByUUID(h.addresses.EventUUIDOf(undone.ObjectID()))
		if !isEventHere(event) {
			return true, nil
		}
		return true, h.eventUnanswered(from, event)
	}
	if undoneID == "" {
		return false, nil
	}
	kept, err := h.Follows.ReadByActivity(undoneID)
	if err != nil || kept == nil || kept.Direction != repositories.FollowIn {
		return false, err
	}
	event, err := h.Nodes.Read(kept.LocalID)
	if err != nil || !isEventHere(event) {
		return false, err
	}
	return true, h.eventUnanswered(from, event)
}

// eventUnanswered takes back the answer of somebody elsewhere to an event
// here: always theirs to do, whatever has become of the event.
func (h *Handlers) eventUnanswered(from *remote.Actor, event *entities.AnahitaNode) error {
	kept, err := h.Actors.ReadByURI(from.ID)
	if err != nil || kept == nil {
		return err
	}
	if err := h.Follows.Delete(event.ID, kept.NodeID, repositories.FollowIn); err != nil {
		return err
	}
	_, err = h.Events.Rsvp(event.ID, kept.NodeID, "")
	return err
}
