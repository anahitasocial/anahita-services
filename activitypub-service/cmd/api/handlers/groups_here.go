package handlers

import (
	"context"
	"log"
	"time"

	"activitypub/ap"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// A group here on the fediverse repeats the posts made in it (roadmap row 73,
// phase 3). Somebody here who is on the fediverse writes a post in the group:
// it goes out as their `Create`, to their followers, and names the group as
// its audience. The group then announces it to its own followers, and undoes
// that announcement when the post goes. Only the author's own followers get
// the `Create`: the group's followers have it from the group's `Announce`.

// localGroupOf is the group here that owns a post, when it is on the fediverse
// now, or nil.
func (h *Handlers) localGroupOf(note *entities.AnahitaNode) *entities.AnahitaNode {
	if note == nil || note.OwnerType != constants.NodeActorGroupEntityType || note.OwnerID <= 0 {
		return nil
	}
	group, err := h.Nodes.Read(note.OwnerID)
	if err != nil || group == nil || group.IsRemote() {
		return nil
	}
	return h.federating(group)
}

// moderatorsOf is a group's admins who are on the fediverse, by their
// addresses. Nobody who is not on it is named.
func (h *Handlers) moderatorsOf(group *entities.AnahitaNode) []string {
	moderators := []string{}
	if h.Admins == nil {
		return moderators
	}
	admins, err := h.Admins.Browse(group.ID)
	if err != nil {
		log.Println("activitypub moderators:", err)
		return moderators
	}
	for _, admin := range admins {
		if person := h.federating(h.personByUUID(admin.UUID)); person != nil {
			moderators = append(moderators, h.addresses.Actor(person.UUID))
		}
	}
	return moderators
}

// postingRestricted says whether only a group's admins may post in it: its
// notes are its admins' alone. The group's own add permission for a note.
func postingRestricted(group *entities.AnahitaNode) bool {
	return group.AddPermissionAccess("text-service", "note") == constants.AnahitaAccessAdmins
}

// groupAnnounceID is the address of a group's Announce of a post. It is one
// per post, so that undoing it names the same thing.
func (h *Handlers) groupAnnounceID(uuid string) string {
	return h.addresses.Activity("group-announce-" + uuid)
}

// announcedBy is a group here announcing a post made in it to its followers,
// once, when the post first goes out.
func (h *Handlers) announcedBy(ctx context.Context, group, note *entities.AnahitaNode) error {
	if h.GroupAnnounces == nil {
		return nil
	}
	begun, err := h.GroupAnnounces.Begin(note.ID, group.ID)
	if err != nil || !begun {
		// Heard of already, or the record could not be kept: not sent twice.
		return err
	}

	inboxes, err := h.Follows.FollowerInboxes(group.ID)
	if err != nil {
		return err
	}
	published := ""
	if !note.CreatedAt.IsZero() && note.CreatedAt.Unix() > 0 {
		published = note.CreatedAt.UTC().Format(time.RFC3339)
	}
	id := h.groupAnnounceID(note.UUID)
	announce := ap.NewAnnounce(id, h.addresses.Actor(group.UUID), h.addresses.Note(note.UUID), published, h.addresses.Followers(group.UUID))
	return h.sendMany(ctx, group.ID, inboxes, announce, "group-announce:"+id)
}

// unannouncedBy is a post made in a group here having gone: the group that
// announced it undoes that, to the followers it announced it to.
func (h *Handlers) unannouncedBy(ctx context.Context, nodeID int64, uuid string) error {
	if h.GroupAnnounces == nil {
		return nil
	}
	announced, err := h.GroupAnnounces.Read(nodeID)
	if err != nil || announced == nil {
		return err
	}
	ended, err := h.GroupAnnounces.End(nodeID)
	if err != nil || !ended {
		return err
	}
	group, err := h.Nodes.Read(announced.GroupID)
	if err != nil || group == nil || group.UUID == "" {
		return err
	}
	inboxes, err := h.Follows.FollowerInboxes(group.ID)
	if err != nil {
		return err
	}
	id := h.groupAnnounceID(uuid)
	undo := ap.NewUndoAnnounce(h.addresses.Activity(newUUID()), h.addresses.Actor(group.UUID), id, h.addresses.Note(uuid))
	return h.sendMany(ctx, group.ID, inboxes, undo, "group-unannounce:"+id)
}
