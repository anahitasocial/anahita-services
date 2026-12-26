package handlers

import (
	"context"
	"log"
	"strings"
	"time"

	"activitypub/ap"
	"activitypub/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/event"
	"anahita-libs/posts"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// What happens here that another server has to be told.
//
// Somebody here follows somebody elsewhere the way they follow anybody: the
// same button, the same request to the same service. Nothing about that was
// changed for federation. What this does is hear that it happened, on the
// bus the services already talk over, and tell the other server.
//
// The bus can lose a message, and tells every copy of this service the same
// thing. So what is done here is safe to do twice (the follow is begun
// once, in the table), and what is lost is a follow the other server was
// never told of; that is put right by unfollowing and following again, and
// by a sweep that is still to be written.

// EventTopics is what this service listens for.
var EventTopics = []string{
	"edge.follow.*.*.v1",
	// Asking to follow somebody elsewhere who approves their followers
	// (roadmap row 130).
	"edge.follow-request.*.*.v1",
	"edge.block.*.*.v1",
	"edge.voteup.*.*.v1",
	"node.repost.*.*.*.v1",
	"node.medium.*.*.*.v1",
	"node.actor.*.*.*.v1",
	// A location added to a post, or taken off it, from its page.
	"edge.location.*.*.v1",
	// Somebody here tagged in a photo or a video, or taken off it.
	"edge.tag.*.*.v1",
	// A post put in a collection, or taken out (roadmap row 66).
	"edge.item.*.*.v1",
	// An event's details saved, or the event called off (roadmap row 200).
	"event.*.saved.v1",
	// An answer to an event saved or taken back: one elsewhere's organiser
	// is told (roadmap row 200).
	"event.*.rsvp.v1",
	// A message written, or taken back, in a chat with people elsewhere
	// (anahita-web roadmap row 123, phase 2).
	event.EventChatSent,
	event.EventChatMessageDeleted,
	// A reaction to a message in such a chat, changed or taken back
	// (messages_reactions.go).
	event.EventChatReacted,
}

// HandleEvent is told of something that happened here.
func (h *Handlers) HandleEvent(payload *event.EventPayload) error {
	if ok, _ := h.siteFederates(); !ok {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var err error
	switch {
	// A message in a chat with people elsewhere (messages.go).
	case payload.Name == event.EventChatSent:
		err = h.messageSent(ctx, payload.TargetID)
	case payload.Name == event.EventChatMessageDeleted:
		err = h.messageDeleted(ctx, payload.TargetID, payload.SubjectID)
	case payload.Name == event.EventChatReacted:
		err = h.reactionChanged(ctx, payload.TargetID, payload.SubjectID)

	case strings.HasPrefix(payload.Name, "edge.follow.") && payload.Action() == event.ActionAdded:
		if err = h.requestAnswered(ctx, payload.ObjectID, payload.TargetID, true); err == nil {
			err = h.localFollowed(ctx, payload.ObjectID, payload.TargetID)
		}
	case strings.HasPrefix(payload.Name, "edge.follow.") && payload.Action() == event.ActionDeleted:
		err = h.localUnfollowed(ctx, payload.ObjectID, payload.TargetID)

	// Somebody here asked to follow somebody elsewhere, or took it back.
	case strings.HasPrefix(payload.Name, "edge.follow-request.") && payload.Action() == event.ActionAdded:
		err = h.localAsked(ctx, payload.ObjectID, payload.TargetID)
	case strings.HasPrefix(payload.Name, "edge.follow-request.") && payload.Action() == event.ActionDeleted:
		if err = h.requestAnswered(ctx, payload.ObjectID, payload.TargetID, false); err == nil {
			err = h.localUnasked(ctx, payload.ObjectID, payload.TargetID)
		}

	// Somebody here blocked somebody elsewhere, or unblocked them.
	case strings.HasPrefix(payload.Name, "edge.block.") && payload.Action() == event.ActionAdded:
		err = h.localBlocked(ctx, payload.ObjectID, payload.TargetID, payload.ViewerID)
	case strings.HasPrefix(payload.Name, "edge.block.") && payload.Action() == event.ActionDeleted:
		err = h.localUnblocked(ctx, payload.ObjectID, payload.TargetID, payload.ViewerID)

	// Somebody liked something, or took a like back. The payload names
	// who (the subject) and what (the object).
	case strings.HasPrefix(payload.Name, "edge.voteup.") && payload.Action() == event.ActionAdded:
		err = h.localLiked(ctx, payload.SubjectID, payload.ObjectID)
	case strings.HasPrefix(payload.Name, "edge.voteup.") && payload.Action() == event.ActionDeleted:
		err = h.localUnliked(ctx, payload.SubjectID, payload.ObjectID)

	// Something reposted, or a repost taken back. Its node is gone by the
	// time the second is heard: what it was is in the record of what went.
	case strings.HasPrefix(payload.Name, "node.repost.") && payload.Action() == event.ActionAdded:
		err = h.reposted(ctx, payload.ObjectID)
	case strings.HasPrefix(payload.Name, "node.repost.") && payload.Action() == event.ActionDeleted:
		err = h.removed(ctx, payload.ObjectID)

	// A person's profile edited, or their account disabled, archived,
	// deleted, purged, or brought back. What decides is asked of the person
	// as they are now.
	case isEventName(payload.Name):
		if eventChangedAction(payload.Action()) {
			err = h.posted(ctx, payload.ObjectID)
		}
	case strings.HasPrefix(payload.Name, "node.actor.") && payload.Action() != event.ActionAdded:
		err = h.profileChanged(ctx, payload.ObjectID)

	// An event, the kind people go to, as it now is: its details saved,
	// or called off (roadmap row 200).
	case strings.HasPrefix(payload.Name, "event.") && payload.Action() == event.ActionSaved:
		err = h.posted(ctx, payload.TargetID)
	case strings.HasPrefix(payload.Name, "event.") && payload.Action() == event.ActionRsvp:
		err = h.localAnswered(ctx, payload.ObjectID, payload.TargetID)

	// A location added to a post, or taken off it, from its page: a post
	// that went out goes again, with its locations as they are now.
	case strings.HasPrefix(payload.Name, "edge.location.") && goesOutKind(payload.ObjectType):
		err = h.relocated(ctx, payload.ObjectID)

	// Somebody tagged in a photo or a video, their tag approved, or taken
	// off it (roadmap row 103): it goes again with who is in it now. A tag
	// still waiting changes nothing that goes out.
	case strings.HasPrefix(payload.Name, "edge.tag.") && payload.Action() != event.ActionRequested &&
		goesOutKind(payload.ObjectType):
		err = h.relocated(ctx, payload.ObjectID)

	// A post put in a collection, or taken out: an Add or a Remove, when
	// other servers have both (roadmap row 66).
	case strings.HasPrefix(payload.Name, "edge.item.") && payload.Action() == event.ActionAdded:
		err = h.itemMoved(ctx, payload.ObjectID, payload.TargetID, true)
	case strings.HasPrefix(payload.Name, "edge.item.") && payload.Action() == event.ActionDeleted:
		err = h.itemMoved(ctx, payload.ObjectID, payload.TargetID, false)

	// A post made, changed or deleted. Notes, photo posts, video posts and
	// articles go out, a channel's among them; the rest of what decides is
	// asked of the post itself. Topics stay here.
	case strings.HasPrefix(payload.Name, "node.medium.") && goesOutKind(payload.ObjectType):
		if payload.Action() == event.ActionDeleted {
			err = h.removed(ctx, payload.ObjectID)
			// One from elsewhere, removed from a group here by whoever
			// looks after it (roadmap row 73, phase 4).
			if err == nil {
				err = h.removedFromGroup(ctx, payload.ObjectID, payload.ViewerID)
			}
		} else {
			err = h.posted(ctx, payload.ObjectID)
		}
	}
	if err != nil {
		log.Printf("event %s (%d > %d): %v", payload.Name, payload.ObjectID, payload.TargetID, err)
	}
	return err
}

// across reads the two ends of a follow, and says whether it is one this
// service has to do with: from somebody here to somebody kept from another
// server that speaks ActivityPub.
func (h *Handlers) across(sourceID, targetID int64) (source, target *entities.AnahitaNode, kept *repositories.RemoteActor, err error) {
	target, err = h.Nodes.Read(targetID)
	if err != nil || target == nil || (target.Type != constants.NodeActorActivityPubPersonEntityType && !isGroupNode(target)) {
		return nil, nil, nil, err
	}
	source, err = h.Nodes.Read(sourceID)
	if err != nil || source == nil || source.IsRemote() {
		return nil, nil, nil, err
	}
	kept, err = h.Actors.ReadByNode(target.ID)
	if err != nil || kept == nil {
		return nil, nil, nil, err
	}
	return source, target, kept, nil
}

// localFollowed is somebody here having followed somebody elsewhere: the
// other server is asked.
//
// The follow is there already, as it is for anybody followed here, and what
// the other server answers settles it: yes leaves it, no takes it away.
// Until then it is kept as pending, which the web app can say.
func (h *Handlers) localFollowed(ctx context.Context, sourceID, targetID int64) error {
	source, target, kept, err := h.across(sourceID, targetID)
	if err != nil || source == nil {
		return err
	}

	// From the lab, somebody on a real server is looked at and not
	// followed: the request could not be checked there and would never be
	// answered. The follow is taken away again, so that it does not sit
	// here saying something that is not so.
	if h.Lab && !strings.HasSuffix(hostOf(kept.URI), ".test") {
		log.Printf("%s follows %s from the lab: real servers are not written to, and the follow is removed", source.Alias, target.Alias)
		viewer := entities.NewViewer()
		viewer.ID = source.ID
		remove := services.NewSocialgraphFollowRequest().Delete
		remove.Source, remove.Target, remove.Viewer = source, target, viewer
		return h.FollowEdges.Delete(remove)
	}

	// Only somebody who is on the fediverse can follow across it: the other
	// server has to be able to find out who is asking. Anybody else's
	// follow would wait for ever, so it is taken away again.
	if h.federating(source) == nil {
		log.Printf("%s follows %s and is not on the fediverse: the follow is removed", source.Alias, target.Alias)
		viewer := entities.NewViewer()
		viewer.ID = source.ID
		remove := services.NewSocialgraphFollowRequest().Delete
		remove.Source, remove.Target, remove.Viewer = source, target, viewer
		return h.FollowEdges.Delete(remove)
	}

	follow := &repositories.Follow{
		LocalID: source.ID, RemoteID: target.ID, Direction: repositories.FollowOut,
		ActivityID: h.addresses.Activity(newUUID()), State: repositories.FollowPending,
	}
	begun, err := h.Follows.Begin(follow)
	if err != nil || !begun {
		// Another copy of this service heard it first, or it is a follow
		// the other server already knows of.
		return err
	}

	actor := h.addresses.Actor(source.UUID)
	if err := h.send(ctx, source.ID, kept.Inbox, ap.NewFollow(follow.ActivityID, actor, kept.URI), "follow:"+follow.ActivityID); err != nil {
		return err
	}

	// What they posted lately, so that their profile here is not empty
	// until they next post. Not waited for.
	h.later(func() { h.backfill(kept) })
	return nil
}

// localAsked is somebody here having asked to follow somebody elsewhere who
// approves their followers (roadmap row 130). Their server is sent the same
// Follow as for anybody, and holds it until they answer; here it waits as a
// request, not a follow, until their Accept turns it into one (answered).
func (h *Handlers) localAsked(ctx context.Context, sourceID, targetID int64) error {
	source, target, kept, err := h.across(sourceID, targetID)
	if err != nil || source == nil {
		return err
	}

	// As for a follow: not from the lab to a real server, and not from
	// somebody the other server could not find out about. The request is
	// taken away again, so that it does not wait for ever.
	withdraw := func() error {
		viewer := entities.NewViewer()
		viewer.ID = source.ID
		remove := services.NewSocialgraphFollowRequest().Delete
		remove.Source, remove.Target, remove.Viewer = source, target, viewer
		remove.IsFollowRequest = true
		return h.FollowEdges.Delete(remove)
	}
	if h.Lab && !strings.HasSuffix(hostOf(kept.URI), ".test") {
		log.Printf("%s asks to follow %s from the lab: real servers are not written to, and the request is removed", source.Alias, target.Alias)
		return withdraw()
	}
	if h.federating(source) == nil {
		log.Printf("%s asks to follow %s and is not on the fediverse: the request is removed", source.Alias, target.Alias)
		return withdraw()
	}

	follow := &repositories.Follow{
		LocalID: source.ID, RemoteID: target.ID, Direction: repositories.FollowOut,
		ActivityID: h.addresses.Activity(newUUID()), State: repositories.FollowPending,
	}
	begun, err := h.Follows.Begin(follow)
	if err != nil || !begun {
		return err
	}

	actor := h.addresses.Actor(source.UUID)
	return h.send(ctx, source.ID, kept.Inbox, ap.NewFollow(follow.ActivityID, actor, kept.URI), "follow:"+follow.ActivityID)
}

// localUnasked is a request to follow somebody elsewhere gone: taken back
// by whoever asked, or turned into a follow by their Accept. Only the first
// is told to their server; the second was marked accepted before the
// request went (answered).
func (h *Handlers) localUnasked(ctx context.Context, sourceID, targetID int64) error {
	source, target, kept, err := h.across(sourceID, targetID)
	if err != nil || source == nil {
		return err
	}

	follow, err := h.Follows.Read(source.ID, target.ID, repositories.FollowOut)
	if err != nil || follow == nil || follow.State == repositories.FollowAccepted {
		return err
	}
	if err := h.Follows.Delete(source.ID, target.ID, repositories.FollowOut); err != nil {
		return err
	}

	actor := h.addresses.Actor(source.UUID)
	return h.send(ctx, source.ID, kept.Inbox,
		ap.NewUndoFollow(h.addresses.Activity(newUUID()), actor, kept.URI, follow.ActivityID), "undo:"+follow.ActivityID)
}

// localUnfollowed is somebody here having stopped following somebody
// elsewhere: the other server is told, by quoting the follow back.
func (h *Handlers) localUnfollowed(ctx context.Context, sourceID, targetID int64) error {
	// An answer to an event elsewhere, gone (events_in.go).
	if event, err := h.Nodes.Read(targetID); err == nil && isEventElsewhere(event) {
		return h.localAnswered(ctx, sourceID, targetID)
	}
	source, target, kept, err := h.across(sourceID, targetID)
	if err != nil {
		return err
	}
	if source == nil {
		return h.followerRemoved(ctx, sourceID, targetID)
	}

	follow, err := h.Follows.Read(source.ID, target.ID, repositories.FollowOut)
	if err != nil || follow == nil {
		// Nothing the other server was told of: it was refused there, or
		// never sent.
		return err
	}
	if err := h.Follows.Delete(source.ID, target.ID, repositories.FollowOut); err != nil {
		return err
	}

	actor := h.addresses.Actor(source.UUID)
	return h.send(ctx, source.ID, kept.Inbox,
		ap.NewUndoFollow(h.addresses.Activity(newUUID()), actor, kept.URI, follow.ActivityID), "undo:"+follow.ActivityID)
}

// followerRemoved is somebody here having removed a follower who is
// elsewhere (roadmap row 150): their server is sent a Reject of the follow
// it asked for, which Mastodon takes as the follow ended, so that it stops
// delivering the person's posts to them. They are not blocked, and may
// follow again. A follow they took back themselves is forgotten by the
// inbox before its edge goes, so nothing is found here and nothing is sent.
func (h *Handlers) followerRemoved(ctx context.Context, sourceID, targetID int64) error {
	follower, err := h.Nodes.Read(sourceID)
	if err != nil || follower == nil || follower.Type != constants.NodeActorActivityPubPersonEntityType {
		return err
	}
	person, err := h.Nodes.Read(targetID)
	if err != nil || person == nil || person.IsRemote() {
		return err
	}
	// An answer to an event, which the inbox forgets before its edge goes:
	// nobody here takes one away, and there is nothing to send.
	if person.Type == constants.NodeActorEventEntityType {
		return h.Follows.Delete(person.ID, follower.ID, repositories.FollowIn)
	}
	follow, err := h.Follows.Read(person.ID, follower.ID, repositories.FollowIn)
	if err != nil || follow == nil {
		return err
	}
	kept, err := h.Actors.ReadByNode(follower.ID)
	if err != nil || kept == nil {
		return err
	}
	if err := h.Follows.Delete(person.ID, follower.ID, repositories.FollowIn); err != nil {
		return err
	}

	actor := h.addresses.Actor(person.UUID)
	return h.send(ctx, person.ID, kept.Inbox,
		ap.NewReject(h.addresses.Activity(newUUID()), actor, kept.URI, follow.ActivityID), "reject:"+follow.ActivityID)
}

// blockID is the name of the Block somebody here sends somebody elsewhere:
// the same for the same two, so that the Undo of it quotes it without its
// being kept anywhere.
func (h *Handlers) blockID(sourceUUID string, targetID int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("block\n%s\n%d", sourceUUID, targetID)))
	return h.addresses.Activity("block-" + hex.EncodeToString(sum[:16]))
}

// localBlocked is somebody here having blocked somebody elsewhere. Any
// follow between the two is forgotten, both ways, so that nothing more is
// delivered to the blocked person's server: the graph ends the follows
// themselves without saying so. And for somebody on the fediverse, the
// other server is sent a Block, which Mastodon and what speaks to it keep
// to: the blocked person stops seeing their posts and answering them.
//
// A group here bans them, as its own (roadmap row 73, phase 4): see
// groupBlocked. viewerID is who did it.
func (h *Handlers) localBlocked(ctx context.Context, sourceID, targetID, viewerID int64) error {
	source, target, kept, err := h.across(sourceID, targetID)
	if err != nil || source == nil {
		return err
	}
	for _, direction := range []string{repositories.FollowIn, repositories.FollowOut} {
		if err := h.Follows.Delete(source.ID, target.ID, direction); err != nil {
			return err
		}
	}
	if isGroupHere(source) {
		return h.groupBlocked(ctx, source, kept, viewerID, true)
	}
	if h.federating(source) == nil {
		return nil
	}
	id := h.blockID(source.UUID, target.ID)
	return h.send(ctx, source.ID, kept.Inbox, ap.NewBlock(id, h.addresses.Actor(source.UUID), kept.URI), "block:"+id)
}

// localUnblocked is somebody here having unblocked somebody elsewhere: the
// Block is taken back. Follows ended by it are not made again.
func (h *Handlers) localUnblocked(ctx context.Context, sourceID, targetID, viewerID int64) error {
	source, target, kept, err := h.across(sourceID, targetID)
	if err != nil || source == nil || h.federating(source) == nil {
		return err
	}
	if isGroupHere(source) {
		return h.groupBlocked(ctx, source, kept, viewerID, false)
	}
	id := h.blockID(source.UUID, target.ID)
	actor := h.addresses.Actor(source.UUID)
	return h.send(ctx, source.ID, kept.Inbox,
		ap.NewUndoBlock(h.addresses.Activity(newUUID()), actor, kept.URI, id), "unblock:"+newUUID())
}

// goesOutKind is a kind of post that goes to other servers: notes, photo
// posts, video and audio posts, and articles. Topics stay here
// (anahita-libs/posts).
func goesOutKind(nodeType string) bool {
	return posts.Federates(nodeType)
}
