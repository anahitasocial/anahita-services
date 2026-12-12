package handlers

import (
	"anahita-libs/posts"
	"context"
	"log"
	"strings"
	"time"

	"anahita-libs/constants"
	"anahita-libs/event"
)

// What happens here that this service has to know of.
//
// Somebody here follows somebody on Bluesky the way they follow anybody:
// the same button, the same request to the same service. This hears that
// it happened, on the bus the services already talk over, reads what the
// account posted lately, and has the listener told to hear of it from now
// on.
//
// The bus can lose a message. What is lost is found a minute later by
// CatchUp, which asks the graph who is followed and does not rely on
// having been told.

// EventTopics is what this service listens for.
var EventTopics = []string{
	"edge.follow.*.*.v1",
	"edge.block.*.*.v1",
	"edge.voteup.*.*.v1",
	"edge.hidden-reply.*.*.v1",
	"node.repost.*.*.*.v1",
	"node.medium.*.*.*.v1",
	// An event's details saved or called off, its profile changed, and an
	// answer to it (roadmap row 200).
	"event.*.saved.v1",
	"event.*.rsvp.v1",
	"node.actor.*.event.*.v1",
}

// HandleEvent is told of something that happened here.
func (h *Handlers) HandleEvent(payload *event.EventPayload) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	added := payload.Action() == event.ActionAdded
	deleted := payload.Action() == event.ActionDeleted

	var err error
	switch {
	case strings.HasPrefix(payload.Name, "edge.follow."):
		err = h.followChanged(ctx, payload.ObjectID, payload.TargetID, added)

	// Somebody blocked somebody, or unblocked them.
	case strings.HasPrefix(payload.Name, "edge.block."):
		err = h.blockChanged(ctx, payload.ObjectID, payload.TargetID, added)

	// Somebody liked something, or took a like back: who is the subject,
	// what the object.
	case strings.HasPrefix(payload.Name, "edge.voteup.") && added:
		err = h.localLiked(ctx, payload.SubjectID, payload.ObjectID)
	case strings.HasPrefix(payload.Name, "edge.voteup.") && deleted:
		err = h.localUnliked(ctx, payload.SubjectID, payload.ObjectID)

	// A reply hidden from its thread, or shown again: the target is the
	// post at the top of the thread.
	case strings.HasPrefix(payload.Name, "edge.hidden-reply."):
		err = h.hiddenChanged(ctx, payload.TargetID, payload.ObjectID)

	case strings.HasPrefix(payload.Name, "node.repost.") && added:
		err = h.localReposted(ctx, payload.ObjectID)
	case strings.HasPrefix(payload.Name, "node.repost.") && deleted:
		err = h.localRemoved(ctx, payload.ObjectID)

	// Notes, photo posts, video and audio posts, and articles; topics stay
	// here (anahita-libs/posts).
	// An event, the kind people go to, as it is now; or an answer to it
	// (events_out.go).
	case strings.HasPrefix(payload.Name, "event.") && payload.Action() == event.ActionSaved:
		err = h.localEventSaved(ctx, payload.TargetID)
	case strings.HasPrefix(payload.Name, "event.") && payload.Action() == event.ActionRsvp:
		err = h.localRsvp(ctx, payload.ObjectID, payload.TargetID)
	case isEventProfile(payload.Name) && payload.Action() != event.ActionAdded && payload.Action() != "archived":
		err = h.localEventSaved(ctx, payload.ObjectID)

	case strings.HasPrefix(payload.Name, "node.medium.") && posts.Federates(payload.ObjectType):
		if deleted {
			err = h.localRemoved(ctx, payload.ObjectID)
		} else {
			err = h.localPosted(ctx, payload.ObjectID)
		}
	}
	if err != nil {
		log.Printf("event %s (%d): %v", payload.Name, payload.ObjectID, err)
	}
	return err
}

// blockChanged is somebody here having blocked somebody, or unblocked
// them. Only a block of somebody on Bluesky, by somebody who connected
// their account, is written there.
func (h *Handlers) blockChanged(ctx context.Context, sourceID, targetID int64, blocked bool) error {
	target, err := h.Nodes.Read(targetID)
	if err != nil || target == nil || target.Type != constants.NodeActorATProtoPersonEntityType {
		return err
	}
	kept, err := h.Actors.ReadByNode(target.ID)
	if err != nil || kept == nil {
		return err
	}
	if blocked {
		return h.localBlocked(ctx, sourceID, kept)
	}
	return h.localUnblocked(ctx, sourceID, kept)
}

// followChanged is somebody here having followed somebody, or stopped.
func (h *Handlers) followChanged(ctx context.Context, sourceID, targetID int64, followed bool) error {
	target, err := h.Nodes.Read(targetID)
	if err != nil || target == nil || target.Type != constants.NodeActorATProtoPersonEntityType {
		return err
	}
	kept, err := h.Actors.ReadByNode(target.ID)
	if err != nil || kept == nil {
		return err
	}

	if followed {
		h.later(func() { h.backfill(kept) })
	}
	// Followed or no longer followed: whose posts are wanted may have
	// changed either way.
	h.changed()

	// And Bluesky is told, for somebody who connected their account.
	if followed {
		return h.localFollowed(ctx, sourceID, kept)
	}
	return h.localUnfollowed(ctx, sourceID, kept)
}
