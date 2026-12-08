package handlers

import (
	"log"

	an_constants "anahita-libs/constants"
	libs_services "anahita-libs/data/services"
	"anahita-libs/event"
	"notification/data/entities"
)

// NotificationTypeCollectionItemAdd is a post of yours put in somebody's
// collection (roadmap row 66).
const NotificationTypeCollectionItemAdd = "collection_item_add"

// itemAdded tells the author of a post that it was put in a collection.
//
// The notification points at the collection, which is what there is to go
// and see, and from where the author can take their post out of it. Nobody
// is told of putting in their own post, nor of a collection they may not
// see.
func (h *eventHandler) itemAdded(payload *event.EventPayload) error {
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

	// Its author, or a channel's admins. A post from another server: its
	// author is not told here (peopleBehind: nobody).
	for _, recipient := range uniqueOthers(subject.ID, h.peopleBehind(post.CreatedBy)) {
		if !h.mayRead(recipient, collection.ID) {
			continue
		}
		n := entities.NewNotification()
		n.Type = NotificationTypeCollectionItemAdd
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

// itemDeleted takes the news back when the post is taken out, by whoever:
// the subject is still whoever put it in.
func (h *eventHandler) itemDeleted(payload *event.EventPayload) error {
	n := entities.NewNotification()
	n.Type = NotificationTypeCollectionItemAdd
	n.Service = payload.SourceService
	n.Subject.ID = payload.SubjectID
	n.Object.ID = payload.ObjectID
	n.Target.ID = payload.TargetID
	return h.Repos.Notifications.Delete(n)
}

// collectionPublished tells the authors of the posts in a collection that
// has just been published, or made in the open, that their posts are in it:
// while it was a draft they were told nothing, as they could not have
// opened it (decision 50, the user, 2026-12-07). Each post as if it had been
// put in now, by whoever put it in; the list shows a collection's as one
// line for each who reads it (group.go). One that fails is logged, and the
// rest are still told.
func (h *eventHandler) collectionPublished(payload *event.EventPayload, collectionID int64) error {
	if h.Srv.GraphEdgeGRPC == nil {
		return nil
	}
	req := libs_services.NewGraphEdgeRequest().BatchReadByFilters
	req.NodeAID = collectionID
	req.Types = []string{an_constants.EdgeMediumCitationType}
	edges, err := h.Srv.GraphEdgeGRPC.BatchReadByFilters(req)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if edge.CreatedBy <= 0 || edge.NodeBID <= 0 {
			continue
		}
		item := &event.EventPayload{
			Name:          payload.Name,
			SourceService: payload.SourceService,
			SubjectID:     edge.CreatedBy,
			ObjectID:      collectionID,
			TargetID:      edge.NodeBID,
		}
		if err := h.itemAdded(item); err != nil {
			log.Printf("telling the author of %d that it is in collection %d failed: %v", edge.NodeBID, collectionID, err)
		}
	}
	return nil
}
