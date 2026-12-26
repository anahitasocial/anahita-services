package handlers

import (
	"log"

	an_entities "anahita-libs/data/entities"
	"anahita-libs/event"
	"anahita-libs/moderation"
	"notification/data/entities"
)

// NotificationTypeRemovedByGroup tells somebody that a group's or an
// event's admins removed what they wrote in it, here or as a group of
// another server (roadmap row 158 of anahita-web, item 9). Its object is
// the removal, of type moderation.GroupRemovalType, which names the post
// and says why, when a group elsewhere said; its subject and target are
// the group. Not the server's decision, and not appealed here. A choice
// like any other turns it off (removals).
const NotificationTypeRemovedByGroup = "removed_by_group"

// eventGroupPostRemoved tells the author, when they are here.
func (h *eventHandler) eventGroupPostRemoved(payload *event.EventPayload) error {
	if payload.ObjectID <= 0 || payload.SubjectID <= 0 || payload.TargetID <= 0 ||
		payload.SubjectID == payload.ViewerID {
		return nil
	}
	author, err := h.Srv.ActorsGRPC.Read(payload.SubjectID, an_entities.NewViewer())
	if err != nil {
		log.Printf("a removal for %d: %v", payload.SubjectID, err)
		return nil
	}
	if author == nil || author.ID == 0 || !author.IsPerson() || author.IsRemote() {
		return nil
	}

	n := entities.NewNotification()
	n.Type = NotificationTypeRemovedByGroup
	n.Service = payload.SourceService
	n.Subject.ID = payload.TargetID
	n.Subject.Type = payload.TargetType
	n.Object.ID = payload.ObjectID
	n.Object.Type = moderation.GroupRemovalType
	n.Target.ID = payload.TargetID
	n.Target.Type = payload.TargetType
	n.RecipientID = author.ID
	if err := n.Validate(); err != nil {
		return err
	}
	_, err = h.add(n)
	return err
}

// isRemoval says whether a notification's object is a group's removal,
// and not a node.
func isRemoval(object *an_entities.AnahitaNode) bool {
	return object != nil && object.Type == moderation.GroupRemovalType
}

// isRecord says whether a notification's object is a record kept of what
// was done, a decision or a removal, and not a node to be read: there is
// nothing to read once it is gone, and it is its reader's own. A chat is
// none of the graph's either: message-service says who may read it.
func isRecord(object *an_entities.AnahitaNode) bool {
	return isDecision(object) || isRemoval(object) || isChat(object)
}

// fillRemovals puts in each notification that tells of a removal what was
// removed, and why.
func fillRemovals(env *Env, items []*entities.Notification) {
	if env.Repos == nil || env.Repos.GroupRemovals == nil {
		return
	}
	ids := []int64{}
	for _, item := range items {
		if isRemoval(item.Object) {
			ids = append(ids, item.Object.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	removals, err := env.Repos.GroupRemovals.Read(ids)
	if err != nil {
		log.Println("notifications: reading the removals they tell of:", err)
		return
	}
	for _, item := range items {
		if isRemoval(item.Object) {
			item.Removal = removals[item.Object.ID]
		}
	}
}
