package handlers

import (
	"log"

	an_constants "anahita-libs/constants"
	"anahita-libs/event"
	"notification/data/entities"
)

// NotificationTypeCollectionItemRequest is a post somebody asked to put in
// a collection of yours, or of a group or an event you administer, waiting
// for your approval (roadmap row 66, decision 60): Decline or Approve, from
// the notification, while it waits.
const NotificationTypeCollectionItemRequest = "collection_item_request"

// itemRequested tells whoever may change the collection that a post waits
// for it: the person it is on, or the admins of a group or an event. The
// subject is whoever asked, the object the collection, the target the post.
func (h *eventHandler) itemRequested(payload *event.EventPayload) error {
	subject, err := h.Srv.GraphNodeGRPC.Read(payload.SubjectID)
	if err != nil {
		return err
	}
	collection, err := h.Srv.GraphNodeGRPC.Read(payload.ObjectID)
	if err != nil {
		return err
	}
	post, err := h.Srv.GraphNodeGRPC.Read(payload.TargetID)
	if err != nil {
		return err
	}
	for _, recipient := range uniqueOthers(subject.ID, h.whoChanges(collection.OwnerID)) {
		n := entities.NewNotification()
		n.Type = NotificationTypeCollectionItemRequest
		n.Service = payload.SourceService
		n.RecipientID = recipient
		n.Subject.ID = subject.ID
		n.Subject.Type = subject.Type
		n.Object.ID = collection.ID
		n.Object.Type = collection.Type
		n.Target.ID = post.ID
		n.Target.Type = post.Type
		if err := n.Validate(); err != nil {
			return err
		}
		if _, err := h.add(n); err != nil {
			return err
		}
	}
	return nil
}

// itemRequestDeleted takes the news back from everybody it went to, once
// the post waits no more: approved, declined or withdrawn.
func (h *eventHandler) itemRequestDeleted(payload *event.EventPayload) error {
	n := entities.NewNotification()
	n.Type = NotificationTypeCollectionItemRequest
	n.Service = payload.SourceService
	n.Subject.ID = payload.SubjectID
	n.Object.ID = payload.ObjectID
	n.Target.ID = payload.TargetID
	return h.Repos.Notifications.Delete(n)
}

// whoChanges is the people here who may change a profile's collections: the
// person, or the admins of a group, an event or a channel.
func (h *eventHandler) whoChanges(ownerID int64) []int64 {
	if ownerID <= 0 {
		return nil
	}
	owner, err := h.Srv.GraphNodeGRPC.Read(ownerID)
	if err != nil || owner == nil || owner.ID == 0 || owner.IsRemote() {
		return nil
	}
	if owner.Type == an_constants.NodeActorPersonEntityType {
		return []int64{owner.ID}
	}
	admins, err := h.Srv.ActorAdminsGRPC.Browse(owner.ID)
	if err != nil {
		log.Printf("the admins of %d, to tell them: %v", owner.ID, err)
		return nil
	}
	ids := []int64{}
	for _, admin := range admins {
		if admin != nil && admin.ID > 0 && !admin.IsRemote() {
			ids = append(ids, admin.ID)
		}
	}
	return ids
}
