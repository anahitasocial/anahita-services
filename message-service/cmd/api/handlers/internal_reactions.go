package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	an_entities "anahita-libs/data/entities"
	"anahita-libs/servicecalls"
	"message/constants"
	"message/data/entities"
)

// Reactions with the fediverse and Bluesky (roadmap row 123). A reaction
// is a person's alone and is kept here, sealed, as any other; what goes
// between servers is said by activitypub-service and atproto-service,
// which ask for it here and hand over what comes from there. Nothing of
// it is a like: it is in no graph.

// heartEmoji is what a reaction from elsewhere is kept as when it is not
// one emoji a person here could choose: a Mastodon favourite, a plain
// Like, a server's own emoji by name.
const heartEmoji = "❤️"

// outgoingReaction answers a person's reaction to a message in a chat
// with people on other servers, opened, "" when they have none now, and
// the chat's others it goes to.
func (h *InternalHandler) outgoingReaction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	m, chat, status := h.messageAndChat(ctx, number(r, "message"))
	if status != 0 {
		servicecalls.Answer(w, status, 0, http.StatusText(status))
		return
	}
	if !chat.Remote() || onBluesky(chat) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	personID := number(r, "person")
	emoji, err := h.reactionOf(ctx, chat, m.ID, personID)
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	reaction := servicecalls.OutgoingReaction{
		MessageID: m.ID, ChatID: chat.ID, PersonID: personID, Emoji: emoji, People: []int64{},
	}
	for _, f := range chat.Followers {
		if f.PersonID != personID && (f.State == constants.StateAccepted || f.State == constants.StateRequest) {
			reaction.People = append(reaction.People, f.PersonID)
		}
	}
	servicecalls.AnswerJSON(w, reaction)
}

// remoteReactionAdd keeps a reaction from somebody elsewhere, or from a
// person here who reacted on Bluesky, in place of theirs: one emoji, or ❤️
// for what is not one. Only from somebody in the message's chat, who may
// read it.
func (h *InternalHandler) remoteReactionAdd(w http.ResponseWriter, r *http.Request) {
	var reaction servicecalls.RemoteReaction
	if err := json.NewDecoder(r.Body).Decode(&reaction); err != nil || reaction.MessageID <= 0 || reaction.PersonID <= 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	ctx := r.Context()
	chat, status := h.reactingIn(ctx, reaction)
	if status != 0 {
		servicecalls.Answer(w, status, 0, http.StatusText(status))
		return
	}
	emoji := reaction.Emoji
	if !IsEmoji(emoji) {
		emoji = heartEmoji
	}
	if _, err := h.react(ctx, chat, reaction.MessageID, reaction.PersonID, emoji); err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// remoteReactionDelete takes back a reaction from somebody elsewhere:
// with an emoji, only while theirs is still that one, so that one taken
// back on Bluesky, which keeps several, leaves the one they chose since.
func (h *InternalHandler) remoteReactionDelete(w http.ResponseWriter, r *http.Request) {
	reaction := servicecalls.RemoteReaction{
		MessageID: number(r, "message"),
		PersonID:  number(r, "person"),
		Emoji:     r.URL.Query().Get("emoji"),
	}
	if reaction.MessageID <= 0 || reaction.PersonID <= 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	ctx := r.Context()
	chat, status := h.reactingIn(ctx, reaction)
	if status != 0 {
		servicecalls.Answer(w, status, 0, http.StatusText(status))
		return
	}
	only := reaction.Emoji
	if only != "" && !IsEmoji(only) {
		only = heartEmoji
	}
	if _, err := h.unreact(ctx, chat, reaction.MessageID, reaction.PersonID, only); err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// reactingIn is the chat of the message reacted to, when whoever reacted
// is in it and was when the message was written: 404 otherwise.
func (h *InternalHandler) reactingIn(ctx context.Context, reaction servicecalls.RemoteReaction) (*entities.Chat, int) {
	m, chat, status := h.messageAndChat(ctx, reaction.MessageID)
	if status != 0 {
		return nil, status
	}
	for _, f := range chat.Followers {
		if f.PersonID == reaction.PersonID && f.State == constants.StateAccepted {
			person := an_entities.NewViewer()
			person.ID = reaction.PersonID
			if m.CreatedAt.Before(since(chat, person)) {
				return nil, http.StatusNotFound
			}
			return chat, 0
		}
	}
	return nil, http.StatusNotFound
}

// messageAndChat is a message and its chat; a status when there is none.
func (h *InternalHandler) messageAndChat(ctx context.Context, messageID int64) (*entities.Message, *entities.Chat, int) {
	m, err := h.Chats.Message(ctx, messageID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, http.StatusNotFound
	}
	if err != nil {
		log.Println(err)
		return nil, nil, http.StatusInternalServerError
	}
	chat, err := h.Chats.Read(ctx, m.ChatID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, http.StatusNotFound
	}
	if err != nil {
		log.Println(err)
		return nil, nil, http.StatusInternalServerError
	}
	return m, chat, 0
}
