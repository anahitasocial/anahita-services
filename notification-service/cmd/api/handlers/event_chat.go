package handlers

import (
	an_entities "anahita-libs/data/entities"
	"anahita-libs/event"
	"notification/data/entities"
)

// NotificationTypeChatMention tells somebody that a person mentioned them
// in a chat of several (roadmap row 123 of anahita-web): who, and in which
// chat, never the words, which stay sealed in message-service. Its subject
// is who wrote, its object the chat, of type event.ChatObjectType, its
// target whoever was mentioned. Read once they read the chat; gone when
// they leave it. Turned off with chats.
const NotificationTypeChatMention = "chat_mention"

// eventChatMentioned tells whoever was mentioned, when they are a person
// here, and not who wrote.
func (h *eventHandler) eventChatMentioned(payload *event.EventPayload) error {
	if payload.ObjectID <= 0 || payload.SubjectID <= 0 || payload.TargetID <= 0 ||
		payload.SubjectID == payload.TargetID {
		return nil
	}
	person, err := h.Srv.ActorsGRPC.Read(payload.TargetID, an_entities.NewViewer())
	if err != nil {
		return err
	}
	if person == nil || person.ID == 0 || !person.IsPerson() || person.IsRemote() {
		return nil
	}

	n := entities.NewNotification()
	n.Type = NotificationTypeChatMention
	n.Service = payload.SourceService
	n.Subject.ID = payload.SubjectID
	n.Subject.Type = payload.SubjectType
	n.Object.ID = payload.ObjectID
	n.Object.Type = event.ChatObjectType
	n.Target.ID = person.ID
	n.Target.Type = person.Type
	n.RecipientID = person.ID
	if err := n.Validate(); err != nil {
		return err
	}
	_, err = h.add(n)
	return err
}

// eventChatRead marks read what told somebody of being mentioned in a
// chat they have read.
func (h *eventHandler) eventChatRead(payload *event.EventPayload) error {
	if payload.ObjectID <= 0 || payload.SubjectID <= 0 {
		return nil
	}
	return h.Repos.Notifications.ReadAboutChat(payload.SubjectID, payload.ObjectID)
}

// eventChatLeft takes away what told somebody of being mentioned in a
// chat they are no longer in: it leads nowhere now.
func (h *eventHandler) eventChatLeft(payload *event.EventPayload) error {
	if payload.ObjectID <= 0 || payload.SubjectID <= 0 {
		return nil
	}
	return h.Repos.Notifications.DeleteAboutChat(payload.SubjectID, payload.ObjectID)
}

// isChat says whether a notification's object is a chat, kept in
// message-service, and not a node.
func isChat(object *an_entities.AnahitaNode) bool {
	return object != nil && object.Type == event.ChatObjectType
}
