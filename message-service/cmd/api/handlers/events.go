package handlers

import (
	"context"
	"fmt"
	"log"

	"anahita-libs/constants"
	"anahita-libs/event"
)

// EventsHandler hears what the other services tell of.
type EventsHandler struct {
	*Env
}

// PurgedTopic is a person purged: the second half of deleting an account,
// once its 30 days are over (docs/account-lifecycle.md).
var PurgedTopic = fmt.Sprintf(event.EventFormatNodeActorPurged, constants.PersonService, "person")

// Handle takes a purged person out of every conversation, deletes every
// message they wrote and their settings, and deletes each conversation
// with nobody left in it, its key with it. A copy in a report stays, in
// abuse-report-service: a case outlives what it was about.
func (h *EventsHandler) Handle(payload *event.EventPayload) error {
	if payload == nil || payload.ObjectID == 0 || payload.Name != PurgedTopic {
		return nil
	}
	ctx := context.Background()
	person := payload.ObjectID

	ids, err := h.Conversations.Purge(ctx, person)
	if err != nil {
		log.Printf("message: could not purge the messages of %d: %v", person, err)
		return err
	}
	gone := 0
	for _, id := range ids {
		deleted, err := h.Conversations.DeleteIfEmpty(ctx, id)
		if err != nil {
			log.Printf("message: conversation %d, after purging %d: %v", id, person, err)
			continue
		}
		if deleted {
			h.Keys.Forget(id)
			gone++
		}
	}
	if err := h.Settings.Delete(ctx, person); err != nil {
		log.Printf("message: could not delete the settings of %d: %v", person, err)
		return err
	}
	log.Printf("message: %d was purged: out of %d conversation(s), %d of them deleted", person, len(ids), gone)
	return nil
}
