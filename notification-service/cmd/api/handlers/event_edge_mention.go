package handlers

import (
	"anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	"anahita-libs/event"
	"anahita-libs/permissions"
	"notification/data/entities"
)

const (
	// NotificationTypeActorMention is a person named in a post.
	NotificationTypeActorMention = "actor_mention"
	// NotificationTypeActorMentionReply is a person named in a reply.
	NotificationTypeActorMentionReply = "actor_mention_reply"
	// NotificationTypeProfileMention is a channel, a group or an event
	// named in a post, told to its admins or hosts (roadmap row 199).
	NotificationTypeProfileMention = "profile_mention"
	// NotificationTypeProfileMentionReply is one named in a reply.
	NotificationTypeProfileMentionReply = "profile_mention_reply"
)

// mentionKinds is every kind of notification a mention makes.
var mentionKinds = []string{
	NotificationTypeActorMention, NotificationTypeActorMentionReply,
	NotificationTypeProfileMention, NotificationTypeProfileMentionReply,
}

// eventFormatEdgeMentionAdded tells somebody here that a post named them
// (the user, 2026-10-17), or named a channel, a group or an event they
// look after: its admins, an event's hosts (roadmap row 199). actor-service
// has already kept the mention only where a person lets this author name
// them (permissions.CanMention); a channel, a group and an event may always
// be named. Never the author themselves, never of a draft, and only who
// may see the post: being named in a private group's post tells nobody
// outside it that the post is there.
func (h *eventHandler) eventFormatEdgeMentionAdded(payload *event.EventPayload) error {
	viewer := an_entities.NewViewer()

	target, err := h.Srv.ActorsGRPC.Read(payload.TargetID, viewer)
	if err != nil {
		return err
	}
	if target == nil || target.ID == 0 || target.IsRemote() || target.ID == payload.SubjectID {
		return nil
	}

	// Who is told: the person named, or whoever looks after what was.
	var recipients []*an_entities.AnahitaNode
	kind, replyKind := NotificationTypeActorMention, NotificationTypeActorMentionReply
	switch target.Type {
	case constants.NodeActorPersonEntityType:
		recipients = []*an_entities.AnahitaNode{target}
	case constants.NodeActorChannelEntityType, constants.NodeActorGroupEntityType, constants.NodeActorEventEntityType:
		kind, replyKind = NotificationTypeProfileMention, NotificationTypeProfileMentionReply
		if recipients, err = h.Srv.ActorAdminsGRPC.Browse(target.ID); err != nil {
			return err
		}
	default:
		return nil
	}

	object, err := h.Srv.GraphNodeGRPC.Read(payload.ObjectID)
	if err != nil {
		return err
	}
	if object == nil || object.Draft {
		return nil
	}

	var subject *an_entities.AnahitaNode
	for _, recipient := range recipients {
		if recipient == nil || recipient.ID == 0 || recipient.ID == payload.SubjectID {
			continue
		}
		reader := an_entities.NewViewer()
		reader.ID = recipient.ID
		reader.PersonType = recipient.PersonType
		reader.Authenticated = true
		if !permissions.CanReadByID(h.Srv.GraphNodeGRPC, object.ID, reader) {
			continue
		}

		if subject == nil {
			if subject, err = h.Srv.ActorsGRPC.Read(payload.SubjectID, viewer); err != nil {
				return err
			}
		}

		n := entities.NewNotification()
		n.Type = kind
		if object.RootID > 0 {
			n.Type = replyKind
		}
		n.Service = payload.SourceService
		n.Subject.ID = subject.ID
		n.Subject.Type = subject.Type
		n.Object.ID = object.ID
		n.Object.Type = object.Type
		n.Target.ID = target.ID
		n.Target.Type = target.Type
		n.RecipientID = recipient.ID
		if err := n.Validate(); err != nil {
			return err
		}
		if _, err := h.add(n); err != nil {
			return err
		}
	}
	return nil
}

// eventFormatEdgeMentionDeleted takes back the news of being named, when an
// edit no longer names them (roadmap row 96, part 2), from everybody who
// was told: the person, or a channel's, a group's or an event's admins.
// Named again later, they are told again.
func (h *eventHandler) eventFormatEdgeMentionDeleted(payload *event.EventPayload) error {
	for _, kind := range mentionKinds {
		n := entities.NewNotification()
		n.Type = kind
		n.Service = payload.SourceService
		n.Subject.ID = payload.SubjectID
		n.Object.ID = payload.ObjectID
		n.Target.ID = payload.TargetID
		if err := h.Repos.Notifications.Delete(n); err != nil {
			return err
		}
	}
	return nil
}
