package handlers

import (
	"log"
	"strings"

	an_constants "anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	"anahita-libs/event"
	"anahita-libs/moderation"
	"notification/data/entities"
)

// NotificationTypeModerated tells somebody that the server's administrators
// made a decision about them, or about a group, an event or a channel they
// are an admin of (roadmap row 158 of anahita-web): a post taken down or
// given a warning, a profile disabled, deleted or archived. Its object is
// the decision's entry in the moderation log, which says what and why, and
// which they may appeal. It took the place of medium_warned, still told of
// a warning given by an administrator who is an admin of the group the post
// is in, and so not logged.
const NotificationTypeModerated = "moderated"

// eventModerationDecided tells whoever a decision is about. A person's
// decisions go to them, a group's, an event's or a channel's to its admins;
// never to the administrator who decided, and nobody on another server is
// told. The subject and the target are the profile it is about: the
// administrator is not named. No choice turns it off.
func (h *eventHandler) eventModerationDecided(payload *event.EventPayload) error {
	if payload.ObjectID <= 0 {
		return nil
	}

	profileID := payload.SubjectID
	if isActorType(payload.TargetType) {
		profileID = payload.TargetID
	}
	if profileID <= 0 {
		return nil
	}
	profile, err := h.Srv.ActorsGRPC.Read(profileID, an_entities.NewViewer())
	if err != nil {
		// Purged since, or never here: nobody to tell.
		log.Printf("a decision about %d: %v", profileID, err)
		return nil
	}
	if profile == nil || profile.ID == 0 || profile.IsRemote() {
		return nil
	}

	recipients := []int64{profile.ID}
	if !profile.IsPerson() {
		admins, err := h.Srv.ActorAdminsGRPC.Browse(profile.ID)
		if err != nil {
			return err
		}
		recipients = recipients[:0]
		for _, admin := range admins {
			if admin != nil && admin.ID > 0 {
				recipients = append(recipients, admin.ID)
			}
		}
	}

	for _, recipient := range recipients {
		if recipient == payload.ViewerID {
			continue
		}
		n := entities.NewNotification()
		n.Type = NotificationTypeModerated
		n.Service = payload.SourceService
		n.Subject.ID = profile.ID
		n.Subject.Type = profile.Type
		n.Object.ID = payload.ObjectID
		n.Object.Type = moderation.EntryType
		n.Target.ID = profile.ID
		n.Target.Type = profile.Type
		n.RecipientID = recipient
		if err := n.Validate(); err != nil {
			return err
		}
		if _, err := h.add(n); err != nil {
			return err
		}
	}
	return nil
}

// isActorType says whether a node's type is a profile's.
func isActorType(nodeType string) bool {
	return strings.HasPrefix(nodeType, an_constants.NodeActorPrefixEntityType)
}

// isDecision says whether a notification's object is a decision, an entry
// in the moderation log, and not a node.
func isDecision(object *an_entities.AnahitaNode) bool {
	return object != nil && object.Type == moderation.EntryType
}

// fillDecisions puts in each notification that tells of a decision what
// was decided, and why, from the moderation log.
func fillDecisions(env *Env, items []*entities.Notification) {
	if env.Repos == nil || env.Repos.Decisions == nil {
		return
	}
	ids := []int64{}
	for _, item := range items {
		if isDecision(item.Object) {
			ids = append(ids, item.Object.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	decisions, err := env.Repos.Decisions.Read(ids)
	if err != nil {
		log.Println("notifications: reading the decisions they tell of:", err)
		return
	}
	for _, item := range items {
		if isDecision(item.Object) {
			item.Decision = decisions[item.Object.ID]
		}
	}
}
