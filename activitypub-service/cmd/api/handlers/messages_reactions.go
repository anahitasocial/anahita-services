package handlers

import (
	"context"
	"errors"
	"log"

	"activitypub/ap"
	"activitypub/data/repositories"
	"activitypub/remote"

	"anahita-libs/servicecalls"
)

// Reactions to messages with the fediverse (anahita-web roadmap row 123).
//
// A reaction to a message is a Like of it, its emoji as its content, as
// Misskey sends one, to the chat's other people alone: Misskey and its kin
// show the emoji, Mastodon, GoToSocial and Pixelfed a favourite. One that
// comes in, a Like or an EmojiReact of a message, is kept by
// message-service as its author's reaction: the emoji, or ❤️ for a plain
// Like. Nothing of either is a like here, nor in any graph: a like is for
// posts, and counts towards what is recommended and cited; a reaction is
// one person telling another.
//
// Docs: docs/messages.md, "The fediverse".

// MessageReactionCalls is what this service asks message-service of
// reactions: servicecalls.Client, or a test's fake.
type MessageReactionCalls interface {
	OutgoingReaction(ctx context.Context, host string, messageID, personID int64) (servicecalls.OutgoingReaction, error)
	AddRemoteReaction(ctx context.Context, host string, reaction servicecalls.RemoteReaction) error
	DeleteRemoteReaction(ctx context.Context, host string, reaction servicecalls.RemoteReaction) error
}

// reactionCalls is message-service, when it is asked of reactions too.
func (h *Handlers) reactionCalls() MessageReactionCalls {
	calls, _ := h.MessageCalls.(MessageReactionCalls)
	return calls
}

// reactionChanged sends what became of somebody's reaction to a message:
// the Undo of the one they sent before, then a Like with the one they have
// now, if any. Only for a message that went to other servers or came from
// them, which they know by its id.
func (h *Handlers) reactionChanged(ctx context.Context, messageID, personID int64) error {
	calls := h.reactionCalls()
	if !h.messaging() || calls == nil || messageID <= 0 || personID <= 0 {
		return nil
	}
	message, err := h.ChatMessages.URI(messageID)
	if err != nil || message == "" {
		return err
	}
	reaction, err := calls.OutgoingReaction(ctx, h.MessagesHost, messageID, personID)
	if errors.Is(err, servicecalls.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	person, err := h.Nodes.Read(personID)
	if err != nil {
		return err
	}
	if person == nil || person.ID == 0 || person.IsRemote() || h.federating(person) == nil {
		return nil
	}
	actor := h.addresses.Actor(person.UUID)

	sent, sentTo, err := h.ChatMessages.Reaction(messageID, personID)
	if err != nil {
		return err
	}
	if sent != "" {
		if sentTo != nil && len(sentTo.Inboxes) > 0 {
			undo := ap.NewMessageReactionUndo(h.addresses.Activity(newUUID()), actor, sent, message, sentTo.To)
			if err := h.sendMany(ctx, person.ID, sentTo.Inboxes, undo, "reaction-undo:"+sent); err != nil {
				return err
			}
		}
		if err := h.ChatMessages.DeleteReaction(messageID, personID); err != nil {
			return err
		}
	}
	if reaction.Emoji == "" {
		return nil
	}

	to, inboxes, err := h.messageAddressees(reaction.People)
	if err != nil || len(inboxes) == 0 {
		return err
	}
	hrefs := make([]string, 0, len(to))
	for _, each := range to {
		hrefs = append(hrefs, each.Href)
	}
	id := h.addresses.Activity(newUUID())
	// Kept before it goes: its Undo goes where it went.
	if err := h.ChatMessages.AddReaction(messageID, personID, id, &repositories.SentTo{To: hrefs, Inboxes: inboxes}); err != nil {
		return err
	}
	like := ap.NewMessageReaction(id, actor, message, reaction.Emoji, hrefs)
	return h.sendMany(ctx, person.ID, inboxes, like, "reaction:"+id)
}

// receivedReaction takes a Like or an EmojiReact of a message as its
// author's reaction to it: handled says it was of a message, whatever
// became of it. raw is the activity as it came, for its emoji.
func (h *Handlers) receivedReaction(ctx context.Context, from *remote.Actor, activity *ap.Activity, raw []byte) (bool, error) {
	calls := h.reactionCalls()
	if !h.messaging() || calls == nil {
		return false, nil
	}
	messageID, _, err := h.ChatMessages.ByURI(activity.ObjectID())
	if err != nil || messageID == 0 {
		return false, err
	}
	if activity.ID == "" || len(activity.ID) > 512 || !sameHost(activity.ID, from.ID) {
		return true, nil
	}
	person, err := h.known(ctx, from)
	if err != nil || person == nil || person.ID == 0 {
		return true, err
	}
	err = calls.AddRemoteReaction(ctx, h.MessagesHost, servicecalls.RemoteReaction{
		MessageID: messageID, PersonID: person.ID, Emoji: ap.ReactionEmoji(raw),
	})
	switch {
	case errors.Is(err, servicecalls.ErrNotFound):
		log.Printf("inbox: reaction %s from %s not taken: not in the chat", activity.ID, from.ID)
		return true, nil
	case err != nil:
		return true, err
	}
	return true, h.ChatMessages.AddReaction(messageID, person.ID, activity.ID, nil)
}

// reactionUndone takes back a reaction to a message that its author took
// back there: handled says it was one. undone is the id of the Like or
// EmojiReact taken back.
func (h *Handlers) reactionUndone(ctx context.Context, from *remote.Actor, undone string) (bool, error) {
	calls := h.reactionCalls()
	if !h.messaging() || calls == nil || undone == "" {
		return false, nil
	}
	messageID, personID, err := h.ChatMessages.ReactionByURI(undone)
	if err != nil || messageID == 0 {
		return false, err
	}
	kept, err := h.Actors.ReadByURI(from.ID)
	if err != nil {
		return true, err
	}
	if kept == nil || kept.NodeID != personID {
		// Not theirs to take back.
		return true, nil
	}
	err = calls.DeleteRemoteReaction(ctx, h.MessagesHost, servicecalls.RemoteReaction{MessageID: messageID, PersonID: personID})
	if err != nil && !errors.Is(err, servicecalls.ErrNotFound) {
		return true, err
	}
	return true, h.ChatMessages.DeleteReaction(messageID, personID)
}
