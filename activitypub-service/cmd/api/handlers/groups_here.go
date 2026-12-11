package handlers

import (
	"context"
	"log"

	"activitypub/ap"
	"activitypub/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// A group here on the fediverse (roadmap row 73, phase 3).
//
// Its admins put it there, as a channel's do, while it is open to everybody.
// It is a `Group`, at the address every profile has, followed by `Follow`;
// a follow from elsewhere waits for its admins when it has rules, which
// nobody elsewhere can agree to here. What is posted in it is its author's,
// and the group repeats it to its followers (FEP-1b12): the author's
// `Create` goes to the author's followers, and the group's `Announce` of
// that `Create` to the group's. Its `Update` and `Delete` go the same way,
// each repeated whole by the group, as Lemmy and Pixelfed read them.

// groupHereOf is the group here a post is in, while that group is on the
// fediverse, or nil: the group that owns it, or, for a reply, the one that
// owns its thread.
func (h *Handlers) groupHereOf(note *entities.AnahitaNode) *entities.AnahitaNode {
	if note == nil {
		return nil
	}
	ownerID, ownerType := note.OwnerID, note.OwnerType
	if ownerType != constants.NodeActorGroupEntityType && note.RootID > 0 {
		root, err := h.Nodes.Read(note.RootID)
		if err != nil || root == nil {
			return nil
		}
		ownerID, ownerType = root.OwnerID, root.OwnerType
	}
	if ownerType != constants.NodeActorGroupEntityType || ownerID <= 0 {
		return nil
	}
	group, err := h.Nodes.Read(ownerID)
	if err != nil || !isGroupHere(group) {
		return nil
	}
	return h.federating(group)
}

// groupHereRepeats is a group here repeating to its followers what was done to
// a post in it, made or changed: `group` is the group it is in now, or nil.
// Which group repeated it is kept from its making on, so that its changes
// are repeated by the same group, and only while that group is on the
// fediverse.
func (h *Handlers) groupHereRepeats(ctx context.Context, nodeID int64, group *entities.AnahitaNode, activity any, key string) error {
	if h.GroupAnnounces == nil {
		return nil
	}
	if group != nil {
		if _, err := h.GroupAnnounces.Begin(nodeID, group.ID); err != nil {
			return err
		}
	}
	kept, err := h.GroupAnnounces.Read(nodeID)
	if err != nil || kept == nil {
		return err
	}
	return h.announcedByGroup(ctx, kept.GroupID, activity, key)
}

// groupHereRepeatsGone is a post a group here repeated having gone, or having
// stopped going out: the group repeats its Delete, and it is forgotten.
func (h *Handlers) groupHereRepeatsGone(ctx context.Context, nodeID int64, deletion any, key string) error {
	if h.GroupAnnounces == nil {
		return nil
	}
	kept, err := h.GroupAnnounces.Read(nodeID)
	if err != nil || kept == nil {
		return err
	}
	if _, err := h.GroupAnnounces.End(nodeID); err != nil {
		return err
	}
	return h.announcedByGroup(ctx, kept.GroupID, deletion, key)
}

// announcedByGroup sends a group's Announce of an activity to its followers'
// servers, each once, while the group is on the fediverse.
func (h *Handlers) announcedByGroup(ctx context.Context, groupID int64, activity any, key string) error {
	group, err := h.Nodes.Read(groupID)
	if err != nil && !gone(err) {
		return err
	}
	if group = h.federating(group); group == nil || !isGroupHere(group) {
		return nil
	}
	inboxes, err := h.Follows.FollowerInboxes(group.ID)
	if err != nil {
		return err
	}
	if len(inboxes) == 0 {
		return nil
	}
	announce := ap.NewGroupAnnounce(h.addresses.Activity(newUUID()), h.addresses.Actor(group.UUID), h.addresses.Followers(group.UUID), activity)
	return h.sendMany(ctx, group.ID, inboxes, announce, "group:"+key)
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
		if admin == nil {
			continue
		}
		person, err := h.Nodes.Read(admin.ID)
		if err != nil {
			continue
		}
		if person = h.federating(person); person != nil {
			moderators = append(moderators, h.addresses.Actor(person.UUID))
		}
	}
	return moderators
}

// postingRestricted says whether only a group's admins post in it: who may
// add a note to it, as its features say, read with their defaults.
func (h *Handlers) postingRestricted(group *entities.AnahitaNode) bool {
	if h.Profiles == nil {
		return false
	}
	read, err := h.Profiles.ReadOfType(group.ID, constants.NodeActorGroupEntityType, entities.NewViewer())
	if err != nil || read == nil {
		return false
	}
	return read.AddPermissionAccess(constants.TextService, "note") == constants.AnahitaAccessAdmins
}

// groupAnswered is a group's admins having answered a request to follow it
// from somebody elsewhere (roadmap row 73): accepted, the follow is made,
// and their server is sent an Accept; declined, the request goes with no
// follow made, and their server is sent a Reject. Accepting takes the
// request away too, after the follow is made, which is not a no.
func (h *Handlers) groupAnswered(ctx context.Context, sourceID, targetID int64, followed bool) error {
	group, err := h.Nodes.Read(targetID)
	if err != nil || !isGroupHere(group) {
		return err
	}
	if group = h.federating(group); group == nil {
		return nil
	}
	follower, err := h.Actors.ReadByNode(sourceID)
	if err != nil || follower == nil {
		return err
	}
	follow, err := h.Follows.Read(group.ID, sourceID, repositories.FollowIn)
	if err != nil || follow == nil || follow.State != repositories.FollowPending {
		return err
	}
	actor := h.addresses.Actor(group.UUID)

	if followed {
		follow.State = repositories.FollowAccepted
		if err := h.Follows.Save(follow); err != nil {
			return err
		}
		return h.send(ctx, group.ID, follower.Inbox,
			ap.NewAccept(h.addresses.Activity(newUUID()), actor, follower.URI, follow.ActivityID), "accept:"+follow.ActivityID)
	}

	// The request went: a follow in its place is a yes, told above.
	if relation, err := h.Relations.Read(group.ID, sourceID); err != nil || (relation != nil && relation.IsLeading) {
		return err
	}
	if err := h.Follows.Delete(group.ID, sourceID, repositories.FollowIn); err != nil {
		return err
	}
	return h.send(ctx, group.ID, follower.Inbox,
		ap.NewReject(h.addresses.Activity(newUUID()), actor, follower.URI, follow.ActivityID), "reject:"+follow.ActivityID)
}
