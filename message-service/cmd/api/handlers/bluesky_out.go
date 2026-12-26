package handlers

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"time"

	an_entities "anahita-libs/data/entities"
	"anahita-libs/ratelimit"
	"anahita-libs/servicecalls"
	"message/constants"
	"message/data/entities"
	"message/seal"

	"github.com/labstack/echo/v4"
)

// Chats on Bluesky, written in here (roadmap row 123, phase 5). A message
// written in one goes to Bluesky at once, as its author's own account, by
// atproto-service; one Bluesky does not take is taken back, and its
// author told why. Accepting, declining, leaving and reading one, and
// removing a message from one's own view, and reacting to one, are done
// here, then said to Bluesky beside the answer. What Bluesky's app
// manages, a group's people, name and links, is not done here; and a
// message is removed, never deleted, for Bluesky deletes for its writer
// alone.

// BlueskyChats is atproto-service, for chats on Bluesky written in here:
// servicecalls.Client, or a test's fake.
type BlueskyChats interface {
	AddBlueskySend(ctx context.Context, host string, message servicecalls.BlueskySend) (servicecalls.BlueskySent, error)
	AddBlueskyChatAction(ctx context.Context, host string, action servicecalls.BlueskyChatAction) error
	ReadBlueskyConvo(ctx context.Context, host string, asked servicecalls.BlueskyConvoAsked) (servicecalls.BlueskyConvo, error)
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
// convoID is the chat on Bluesky of a chat begun here with this message.
func (env *Env) toBluesky(ctx context.Context, chat *entities.Chat, m *entities.Message, body entities.Body, convoID string) (int, string) {
	if env.Bluesky == nil || env.Config == nil {
		return http.StatusConflict, RefusedBlueskyAccount
	}
	message := servicecalls.BlueskySend{
		MessageID: m.ID,
		ChatID:    chat.ID,
		ConvoID:   convoID,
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

// tellBlueskyReaction says to Bluesky, beside the answer, that a person
// here reacted to a message with emoji, "" for none, in place of
// previous: Bluesky keeps several of one person's, Anahita one.
func (env *Env) tellBlueskyReaction(chat *entities.Chat, personID, messageID int64, emoji, previous string) {
	if !onBluesky(chat) || env.Bluesky == nil || env.Config == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), blueskySendTime)
		defer cancel()
		err := env.Bluesky.AddBlueskyChatAction(ctx, env.Config.AtprotoHost, servicecalls.BlueskyChatAction{
			ChatID: chat.ID, PersonID: personID, Action: servicecalls.BlueskyReact, MessageID: messageID,
			Emoji: emoji, Previous: previous,
		})
		if err != nil {
			log.Printf("message: telling Bluesky that %d reacted in chat %d: %v", personID, chat.ID, err)
		}
	}()
}

// blueskyConvo asks atproto-service whether the viewer's account may
// write to somebody on Bluesky, and with begin for the chat between them
// there; a status and what is refused when it cannot say.
func (env *Env) blueskyConvo(ctx context.Context, viewerID, personID int64, begin bool) (servicecalls.BlueskyConvo, int, string) {
	if env.Bluesky == nil || env.Config == nil {
		return servicecalls.BlueskyConvo{}, http.StatusConflict, RefusedBlueskyAccount
	}
	ctx, cancel := context.WithTimeout(ctx, blueskySendTime)
	defer cancel()
	convo, err := env.Bluesky.ReadBlueskyConvo(ctx, env.Config.AtprotoHost, servicecalls.BlueskyConvoAsked{
		PersonID: viewerID, WithID: personID, Begin: begin,
	})
	if err != nil {
		log.Printf("message: whether %d may write to %d on Bluesky: %v", viewerID, personID, err)
		return convo, http.StatusBadGateway, RefusedNotSent
	}
	return convo, 0, ""
}

// beginBluesky writes to somebody on Bluesky: in the chat of two there is
// between them there, kept here, or in a new one here, kept as theirs on
// Bluesky once its first message is there. Whether the viewer may is
// Bluesky's to say, as their own account. A new chat whose first message
// does not go is not kept.
func (h *ChatHandler) beginBluesky(c echo.Context, personID int64, body entities.Body,
	states map[int64]string, viewer *an_entities.Viewer) error {
	ctx := c.Request().Context()
	convo, status, refused := h.blueskyConvo(ctx, viewer.ID, personID, true)
	switch {
	case status != 0:
		return refuse(c, status, refused)
	case convo.Refused == servicecalls.BlueskyNoAccount:
		return refuse(c, http.StatusConflict, RefusedBlueskyAccount)
	case convo.Refused != "" || convo.ConvoID == "":
		return refuse(c, http.StatusForbidden, RefusedCannotMessage)
	}

	if convo.ChatID > 0 {
		chat, err := h.Chats.Read(ctx, convo.ChatID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
		if err == nil && chat.Follower(viewer.ID) != nil {
			return h.writeIn(c, chat, body, states, viewer)
		}
	}

	if h.limited(constants.RateLimitChats, viewer, ratelimit.Limit{
		Max: constants.ChatsPerHour, Window: constants.ChatsWindow}) {
		return c.NoContent(http.StatusTooManyRequests)
	}
	sealedKey, version, key, err := h.Keys.New()
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	chat := &entities.Chat{
		Network:    constants.NetworkATProto,
		Direct:     true,
		SealedKey:  sealedKey,
		KeyVersion: version,
		StartedBy:  viewer.ID,
		Followers: []*entities.Follower{
			{PersonID: viewer.ID, Role: constants.RoleFollower, State: constants.StateAccepted},
			{PersonID: personID, Role: constants.RoleFollower, State: constants.StateAccepted, Remote: true},
		},
	}
	id, messageID, err := h.Chats.Add(ctx, chat, func(id int64) (*entities.Message, error) {
		sealed, err := seal.Seal(key, id, viewer.ID, body)
		if err != nil {
			return nil, err
		}
		return &entities.Message{AuthorID: viewer.ID, Seal: constants.SealChat, Body: sealed}, nil
	})
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	chat.ID = id
	m := &entities.Message{ID: messageID, ChatID: id, AuthorID: viewer.ID}
	if status, refused := h.toBluesky(ctx, chat, m, body, convo.ConvoID); status != 0 {
		if err := h.Chats.Delete(ctx, id); err != nil {
			log.Printf("message: taking back chat %d, its first message not sent: %v", id, err)
		}
		return refuse(c, status, refused)
	}
	h.Keys.Refollower(id, key)
	_ = h.Chats.MarkRead(ctx, id, viewer.ID, messageID)

	chat, err = h.Chats.Read(ctx, id)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	list := []*entities.Chat{chat}
	return c.JSON(http.StatusCreated, h.response(ctx, chat, viewer, h.people(list, viewer)))
}
