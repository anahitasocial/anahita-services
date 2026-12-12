package handlers

import (
	"context"
	"encoding/json"
	"log"

	"atproto/bsky"
	"atproto/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/permissions"
)

// Answers from Bluesky to events here (roadmap row 200, phase 5). An RSVP
// record, community.lexicon.calendar.rsvp, is heard from every account,
// since whoever answers is not somebody followed from here, on a listener
// of its own. One is kept only when it names an event's record written
// from here: `#going` is going, `#interested` maybe, and `#notgoing` or the
// record taken away takes the answer back. Each is made through the same
// rules as an answer here, for the profile kept for whoever answered:
// the event still goes to Bluesky, it has not blocked them, and its places
// are given under the graph's lock, going when every place is taken being
// maybe. An event with rules takes no answer from Bluesky.

// AnswersWanted says whether answers are listened for: when an event was
// written to Bluesky from here. With anything, it is not whose answers.
func (h *Handlers) AnswersWanted() ([]string, error) {
	if !h.canWrite() || h.Events == nil || h.Answers == nil {
		return nil, nil
	}
	written, err := h.Sent.AnyOf(repositories.SentEvent)
	if err != nil || !written {
		return nil, err
	}
	return []string{"events"}, nil
}

// rsvpOfStatus is what an RSVP's status says here: going, maybe, or "" for
// not going. False for a status that is not known.
func rsvpOfStatus(status string) (string, bool) {
	switch status {
	case bsky.RsvpGoing:
		return constants.EventRsvpGoing, true
	case bsky.RsvpInterested:
		return constants.EventRsvpMaybe, true
	case bsky.RsvpNotGoing:
		return "", true
	}
	return "", false
}

// HeardAnswer deals with one answer heard.
func (h *Handlers) HeardAnswer(ctx context.Context, heard *bsky.Event) {
	if heard == nil || !bsky.ValidDID(heard.DID) || heard.Kind != "commit" || heard.Commit == nil ||
		heard.Commit.Collection != bsky.CalendarRsvpCollection || h.Answers == nil || h.Events == nil {
		return
	}
	// Written from here, or by somebody here with their own account, whose
	// answers here are theirs; or by an account that is refused.
	if h.ours(heard.DID, repositories.SentRsvp, heard.Commit.RKey) || h.connectedPerson(heard.DID) != nil ||
		h.refusedAccount(heard.DID) {
		return
	}
	var err error
	if heard.Commit.Operation == "delete" {
		err = h.answerTakenAway(heard.DID, heard.Commit.RKey)
	} else {
		err = h.answered(ctx, heard.DID, heard.Commit.RKey, heard.Commit.Record)
	}
	if err != nil {
		log.Printf("heard an answer by %s: %v", heard.DID, err)
	}
}

// answerTakenAway is an RSVP record taken away: the answer goes, unless
// another of theirs to the same event is still kept.
func (h *Handlers) answerTakenAway(did, rkey string) error {
	kept, err := h.Actors.ReadByDID(did)
	if err != nil || kept == nil {
		return err
	}
	eventID, more, err := h.Answers.Take(kept.NodeID, rkey)
	if err != nil || eventID == 0 || more {
		return err
	}
	_, err = h.Events.Rsvp(eventID, kept.NodeID, "")
	return err
}

// answered is an RSVP record made or changed.
func (h *Handlers) answered(ctx context.Context, did, rkey string, raw json.RawMessage) error {
	var record bsky.OutRsvp
	if json.Unmarshal(raw, &record) != nil {
		return nil
	}
	rsvp, known := rsvpOfStatus(record.Status)
	if !known {
		return nil
	}
	host, collection, eventRKey, ok := bsky.ParseRecordURI(record.Subject.URI)
	if !ok || collection != bsky.CalendarEventCollection {
		return nil
	}
	written, err := h.Sent.ReadByName(host, repositories.SentEvent, eventRKey)
	if err != nil || written == nil {
		return err
	}
	event, err := h.Nodes.Read(written.LocalID)
	if isGone(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if account, _ := h.eventGoes(event); account == nil {
		return nil
	}

	kept, err := h.Actors.ReadByDID(did)
	if err == nil && kept == nil {
		if err = h.refresh(ctx, did); err == nil {
			kept, err = h.Actors.ReadByDID(did)
		}
	}
	if err != nil || kept == nil {
		return err
	}

	if rsvp == "" {
		if _, _, err := h.Answers.Take(kept.NodeID, rkey); err != nil {
			return err
		}
		_, err = h.Events.Rsvp(event.ID, kept.NodeID, "")
		return err
	}

	relation, err := h.Relations.Read(event.ID, kept.NodeID)
	if err != nil {
		return err
	}
	if relation != nil && relation.IsServerBlocked {
		return nil
	}
	viewer := entities.NewViewer()
	viewer.ID, viewer.Authenticated = kept.NodeID, true
	if !permissions.CanRsvp(viewer, event, relation) {
		return nil
	}

	result, err := h.Events.Rsvp(event.ID, kept.NodeID, rsvp)
	if result == constants.EventRsvpFull {
		result, err = h.Events.Rsvp(event.ID, kept.NodeID, constants.EventRsvpMaybe)
	}
	if an_handlers.IsRulesNotAgreed(err) {
		log.Printf("%s answers %d, which has rules: not taken", did, event.ID)
		return nil
	}
	if err != nil || result != constants.EventRsvpSaved {
		return err
	}
	return h.Answers.Save(kept.NodeID, rkey, event.ID)
}
