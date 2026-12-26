package handlers

import (
	"context"
	"log"
	"net/http"
	"time"

	"anahita-libs/servicecalls"
	"message/constants"
	"message/data/entities"
)

// Chats on Bluesky, written in here (roadmap row 123, phase 5). A message
// written in one goes to Bluesky at once, as its author's own account, by
// atproto-service; one Bluesky does not take is taken back, and its
// author told why. Accepting, declining, leaving and reading one, and
// removing a message from one's own view, are done here, then said to
// Bluesky beside the answer. What Bluesky's app manages, a group's
// people, name and links, and reactions, is not done here; and a message
// is removed, never deleted, for Bluesky deletes for its writer alone.

// BlueskyChats is atproto-service, for chats on Bluesky written in here:
// servicecalls.Client, or a test's fake.
type BlueskyChats interface {
	AddBlueskySend(ctx context.Context, host string, message servicecalls.BlueskySend) (servicecalls.BlueskySent, error)
	AddBlueskyChatAction(ctx context.Context, host string, action servicecalls.BlueskyChatAction) error
}

// blueskySendTime is how long sending a message to Bluesky may take
// before its author is told it was not sent.
const blueskySendTime = 25 * time.Second

// onBluesky says whether a chat is a chat on Bluesky.
func onBluesky(chat *entities.Chat) bool {
	return chat != nil && chat.Network == constants.NetworkATProto
}

// toBluesky sends a message, kept here already, to its chat on Bluesky,
// and says why not, when it did not go: a status and what is refused.
func (env *Env) toBluesky(ctx context.Context, chat *entities.Chat, m *entities.Message, body entities.Body) (int, string) {
	if env.Bluesky == nil || env.Config == nil {
		return http.StatusConflict, RefusedBlueskyAccount
	}
	message := servicecalls.BlueskySend{
		MessageID: m.ID,
		ChatID:    chat.ID,
		AuthorID:  m.AuthorID,
		Text:      body.Text,
		ReplyTo:   body.ReplyTo,
	}
	if body.Post != nil {
		message.PostID = body.Post.ID
	}
	ctx, cancel := context.WithTimeout(ctx, blueskySendTime)
	defer cancel()
	sent, err := env.Bluesky.AddBlueskySend(ctx, env.Config.AtprotoHost, message)
	if err != nil {
		log.Printf("message: sending %d in chat %d to Bluesky: %v", m.ID, chat.ID, err)
		return http.StatusBadGateway, RefusedNotSent
	}
	switch sent.Refused {
	case "":
		return 0, ""
	case servicecalls.BlueskyNoAccount:
		return http.StatusConflict, RefusedBlueskyAccount
	case servicecalls.BlueskyTooLong:
		return http.StatusUnprocessableEntity, RefusedLength
	default:
		return http.StatusForbidden, RefusedCannotMessage
	}
}

// tellBluesky says to Bluesky, beside the answer, what a person here did
// in a chat on Bluesky: nothing waits for it, and what does not reach it
// is in its log here.
func (env *Env) tellBluesky(chat *entities.Chat, personID int64, action string, messageID int64) {
	if !onBluesky(chat) || env.Bluesky == nil || env.Config == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), blueskySendTime)
		defer cancel()
		err := env.Bluesky.AddBlueskyChatAction(ctx, env.Config.AtprotoHost, servicecalls.BlueskyChatAction{
			ChatID: chat.ID, PersonID: personID, Action: action, MessageID: messageID,
		})
		if err != nil {
			log.Printf("message: telling Bluesky that %d did %q in chat %d: %v", personID, action, chat.ID, err)
		}
	}()
}
