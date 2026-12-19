package handlers

import (
	"context"
	"encoding/json"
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
//
// `uri` is the post's address when it came from another server, kept for
// its removal by the group's admins; empty for one made here.
func (h *Handlers) groupHereRepeats(ctx context.Context, nodeID int64, group *entities.AnahitaNode, uri string, activity any, key string) error {
	if h.GroupAnnounces == nil {
		return nil
	}
	if group != nil {
		if _, err := h.GroupAnnounces.Begin(nodeID, group.ID, uri); err != nil {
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

// Posts from elsewhere in a group here (roadmap row 73, phase 4).
//
// Somebody elsewhere who follows a group here posts in it by naming it, as
// its audience or among whom it is to: kept as the group's, written by them,
// and repeated by the group to its followers, the activity whole, as they
// sent it. Not when the group has blocked them, or only its admins post; then
// the post is what it would have been without the group, kept only when
// somebody here follows them. Their changes and their deletion of it are
// repeated the same way, and so are their replies in its threads.

// namedGroupHere is the group here on the fediverse that a post from
// elsewhere names as its audience, or among whom it is to or copied to; nil
// when it names none.
func (h *Handlers) namedGroupHere(note *ap.ReceivedNote) *entities.AnahitaNode {
	for _, address := range note.Addressees() {
		uuid := h.addresses.UUIDOf(address)
		if !uuidShape.MatchString(uuid) {
			continue
		}
		node, err := h.Nodes.ReadByUUID(uuid)
		if err != nil || !isGroupHere(node) {
			continue
		}
		if group := h.federating(node); group != nil {
			return group
		}
	}
	return nil
}

// mayPostInGroupHere says whether somebody elsewhere may post in a group
// here: they follow it, it has not blocked them, and not only its admins
// post in it.
func (h *Handlers) mayPostInGroupHere(group *entities.AnahitaNode, authorID int64) (bool, error) {
	if h.postingRestricted(group) {
		return false, nil
	}
	relation, err := h.Relations.Read(group.ID, authorID)
	if err != nil || relation == nil {
		return false, err
	}
	return relation.IsLeading && !relation.IsBlocking && !relation.IsServerBlocked, nil
}

// receivedInGroupHere is a post from elsewhere, made or changed, in a group
// here; handled says whether it was one, and nothing else is to be done
// with it.
func (h *Handlers) receivedInGroupHere(ctx context.Context, kept *repositories.RemoteActor, activity *ap.Activity, note *ap.ReceivedNote) (bool, error) {
	if !h.keepable(kept, note) {
		return false, nil
	}
	key := activity.Type + ":" + activity.ID

	// Changed: a post of theirs in a group here stays in it, and the group
	// repeats the change. Nobody else's change is taken.
	was, err := h.Nodes.ReadByURI(note.ID)
	if err == nil && was != nil && was.ID != 0 && was.OwnerType == constants.NodeActorGroupEntityType {
		if !was.IsRemote() || was.CreatedBy != kept.NodeID {
			return true, nil
		}
		if err := h.storeAs(was.OwnerID, kept.NodeID, note, 0); err != nil {
			return true, err
		}
		return true, h.groupHereRepeats(ctx, was.ID, h.groupHereOf(was), was.URI, activity.Raw, key)
	}

	group := h.namedGroupHere(note)
	if group == nil {
		return false, nil
	}
	may, err := h.mayPostInGroupHere(group, kept.NodeID)
	if err != nil {
		return true, err
	}
	if !may {
		log.Printf("inbox: a post from %s is not kept in group %d: they may not post in it", kept.URI, group.ID)
		return false, nil
	}
	if err := h.storeAs(group.ID, kept.NodeID, note, 0); err != nil {
		return true, err
	}
	saved, err := h.Nodes.ReadByURI(note.ID)
	if err != nil || saved == nil || saved.ID == 0 || saved.OwnerID != group.ID {
		// Not kept, or kept before somewhere else, where it stays.
		return true, err
	}
	return true, h.groupHereRepeats(ctx, saved.ID, group, saved.URI, activity.Raw, key)
}

// repliedInGroupHere is a reply from elsewhere, kept in a thread: when the
// thread is a group's here, the group repeats it, made or changed.
func (h *Handlers) repliedInGroupHere(ctx context.Context, root *entities.AnahitaNode, address string, activity *ap.Activity) error {
	group := h.groupHereOf(root)
	if group == nil || activity == nil {
		return nil
	}
	saved, err := h.Nodes.ReadByURI(address)
	if err != nil || saved == nil || saved.ID == 0 {
		return err
	}
	return h.groupHereRepeats(ctx, saved.ID, group, saved.URI, activity.Raw, activity.Type+":"+activity.ID)
}

// What a group's admins do in it (roadmap row 73, phase 4).
//
// A post or a reply from elsewhere that an admin removes, or somebody
// elsewhere whom they ban, is said as Pixelfed's and Lemmy's groups say it:
// a `Delete`, or a `Block` with the group as its target, by the admin, with
// the group as its audience, and repeated by the group. The admin is named
// when they are on the fediverse, which Lemmy asks of a moderator; else the
// group is, which Pixelfed takes and Lemmy does not. A post made here goes
// as its author's `Delete`, whoever removed it (groupHereRepeatsGone).

// moderatorOf is who is named as having done something in a group: the
// person here who did it, when they are on the fediverse, or the group.
func (h *Handlers) moderatorOf(group *entities.AnahitaNode, viewerID int64) string {
	if viewerID > 0 && viewerID != group.ID {
		if person, err := h.Nodes.Read(viewerID); err == nil && person != nil &&
			person.Type == constants.NodeActorPersonEntityType && h.federating(person) != nil {
			return h.addresses.Actor(person.UUID)
		}
	}
	return h.addresses.Actor(group.UUID)
}

// removedFromGroup is a post or a reply from elsewhere, which a group here
// repeated, removed here by somebody who looks after it: the group repeats
// its removal, once.
func (h *Handlers) removedFromGroup(ctx context.Context, nodeID, viewerID int64) error {
	if h.GroupAnnounces == nil {
		return nil
	}
	kept, err := h.GroupAnnounces.Read(nodeID)
	if err != nil || kept == nil || kept.URI == "" {
		return err
	}
	ended, err := h.GroupAnnounces.End(nodeID)
	if err != nil || !ended {
		return err
	}
	group, err := h.Nodes.Read(kept.GroupID)
	if err != nil && !gone(err) {
		return err
	}
	if group = h.federating(group); group == nil || !isGroupHere(group) {
		return nil
	}
	removal := ap.NewGroupRemoval(h.addresses.Activity(newUUID()), h.moderatorOf(group, viewerID),
		h.addresses.Actor(group.UUID), kept.URI)
	return h.announcedByGroup(ctx, group.ID, removal, "remove:"+kept.URI)
}

// groupBlocked is a group here having blocked somebody elsewhere, or
// unblocked them: the ban, or its end, goes to the group's followers'
// servers, repeated by the group, and to theirs.
func (h *Handlers) groupBlocked(ctx context.Context, group *entities.AnahitaNode, kept *repositories.RemoteActor, viewerID int64, blocked bool) error {
	if h.federating(group) == nil {
		return nil
	}
	address := h.addresses.Actor(group.UUID)
	moderator := h.moderatorOf(group, viewerID)
	block := ap.NewGroupBlock(h.blockID(group.UUID, kept.NodeID), moderator, address, kept.URI)
	var activity any = block
	key := "group-block:" + block.ID
	if !blocked {
		activity = ap.NewGroupUnblock(h.addresses.Activity(newUUID()), moderator, address, block)
		key = "group-unblock:" + newUUID()
	}
	inboxes, err := h.Follows.FollowerInboxes(group.ID)
	if err != nil {
		return err
	}
	announce := ap.NewGroupAnnounce(h.addresses.Activity(newUUID()), address, h.addresses.Followers(group.UUID), activity)
	return h.sendMany(ctx, group.ID, append(inboxes, inboxOf(kept)), announce, key)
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
	// Something from elsewhere with nothing kept of it as it was sent.
	if raw, ok := activity.(json.RawMessage); ok && len(raw) == 0 {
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

// requestAnswered is a request to follow from somebody elsewhere answered
// here: by a group's admins (roadmap row 73), or by anybody asked because
// the request came from a server this one limits (roadmap row 210).
// Accepted, the follow is made, and their server is sent an Accept;
// declined, the request goes with no follow made, and their server is sent
// a Reject. Accepting takes the request away too, after the follow is
// made, which is not a no. The profile asked is called `group` below, as
// it most often is.
func (h *Handlers) requestAnswered(ctx context.Context, sourceID, targetID int64, followed bool) error {
	group, err := h.Nodes.Read(targetID)
	if err != nil || group == nil || group.IsRemote() || !isAnswering(group) {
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

// isAnswering says whether a profile here answers requests to follow it
// from elsewhere: a group, or a person.
func isAnswering(node *entities.AnahitaNode) bool {
	return node.Type == constants.NodeActorGroupEntityType || node.Type == constants.NodeActorPersonEntityType
}
