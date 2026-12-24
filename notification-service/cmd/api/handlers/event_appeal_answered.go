package handlers

import (
	"log"

	an_entities "anahita-libs/data/entities"
	"anahita-libs/event"
	"anahita-libs/moderation"
	"notification/data/entities"
)

// NotificationTypeAppealAnswered tells whoever appealed a decision that the
// administrators answered (roadmap row 158 of anahita-web). Its object is
// the decision's entry in the moderation log, as for `moderated`, and the
// decision read with it carries the appeal's answer and note.
const NotificationTypeAppealAnswered = "appeal_answered"

// eventAppealAnswered tells the person who appealed. The subject and the
// target are the profile the decision was about: the person, or the group,
// event or channel; the administrator is not named. No choice turns it off.
func (h *eventHandler) eventAppealAnswered(payload *event.EventPayload) error {
	if payload.ModerationID <= 0 || payload.SubjectID <= 0 || payload.SubjectID == payload.ViewerID {
		return nil
	}

	profileID := payload.SubjectID
	if isActorType(payload.TargetType) {
		profileID = payload.TargetID
	}
	profile, err := h.Srv.ActorsGRPC.Read(profileID, an_entities.NewViewer())
	if err != nil || profile == nil || profile.ID == 0 {
		// Gone since: the person is told of themselves, as they are.
		log.Printf("an appeal's answer, about %d: %v", profileID, err)
		profile = &an_entities.AnahitaNode{ID: payload.SubjectID, Type: payload.SubjectType}
	}

	n := entities.NewNotification()
	n.Type = NotificationTypeAppealAnswered
	n.Service = payload.SourceService
	n.Subject.ID = profile.ID
	n.Subject.Type = profile.Type
	n.Object.ID = payload.ModerationID
	n.Object.Type = moderation.EntryType
	n.Target.ID = profile.ID
	n.Target.Type = profile.Type
	n.RecipientID = payload.SubjectID
	if err := n.Validate(); err != nil {
		return err
	}
	_, err = h.add(n)
	return err
}
