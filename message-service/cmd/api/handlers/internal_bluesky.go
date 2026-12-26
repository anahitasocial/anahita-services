package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	"anahita-libs/servicecalls"
	"message/constants"
	"message/data/entities"
	"message/seal"
)

// What atproto-service asks, for chats on Bluesky (roadmap row 123, phase
// 5). Bluesky keeps its chats itself; each person here who connected
// their account, with an app password that allows direct messages, has
// theirs read from it, and a copy kept here, sealed as every chat is.
//
// A Bluesky chat is one here, on the network constants.NetworkATProto,
// whatever its size: Bluesky's groups are up to 50, and the 10 is for
// chats begun here. Its people on Bluesky are in it as from elsewhere
// (`remote`); a person here is in it once their own account has read it,
// never before, for their chats there are theirs to bring here. Nobody is
// its admin: a group on Bluesky is looked after in Bluesky's app.

// blueskyAdd adds a message one person here's account read in a chat on
// Bluesky: in the chat named, or a new one. The reader is put in it if
// they are not, by their own choice of who may message them, Bluesky's
// own having been met already; one who takes no messages from its author
// here is answered 403, and the message is not added.
func (h *InternalHandler) blueskyAdd(w http.ResponseWriter, r *http.Request) {
	var message servicecalls.BlueskyMessage
	if err := json.NewDecoder(r.Body).Decode(&message); err != nil || message.AuthorID == 0 || message.Reader == 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	text := cutRunes(strings.TrimSpace(message.Text), constants.MaxRemoteLength)
	if text == "" {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "empty")
		return
	}
	ctx := r.Context()

	state, ok := h.blueskyState(ctx, message)
	if !ok {
		servicecalls.Answer(w, http.StatusForbidden, 0, RefusedCannotMessage)
		return
	}
	at := message.SentAt.UTC()
	if at.IsZero() || at.After(time.Now()) {
		at = time.Now().UTC()
	}
	body := entities.Body{Text: text}

	var chat *entities.Chat
	var id int64
	if message.ChatID == 0 {
		var status int
		chat, id, status = h.blueskyBegin(ctx, message, state, body, at)
		if status != 0 {
			servicecalls.Answer(w, status, 0, http.StatusText(status))
			return
		}
	} else {
		var err error
		chat, err = h.Chats.Read(ctx, message.ChatID)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && chat.Network != constants.NetworkATProto) {
			servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
			return
		}
		if err != nil {
			log.Println(err)
			servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
			return
		}
		if err := h.blueskyFollowers(ctx, chat, message, state); err != nil {
			log.Println(err)
			servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
			return
		}
		if message.ReplyTo > 0 {
			if replied, err := h.Chats.Message(ctx, message.ReplyTo); err == nil && replied.ChatID == chat.ID {
				body.ReplyTo = replied.ID
			}
		}
		id, err = h.writeAt(ctx, chat, message.AuthorID, body, at)
		if err != nil {
			log.Println(err)
			servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
			return
		}
	}

	// What came with a chat's past is read already; and so is what the
	// reader wrote, in Bluesky's app, as what they write here is.
	if message.History || message.AuthorID == message.Reader {
		if err := h.Chats.MarkRead(ctx, chat.ID, message.Reader, id); err != nil {
			log.Println(err)
		}
	}
	servicecalls.AnswerJSON(w, servicecalls.ReceivedMessage{ID: id, ChatID: chat.ID})
}

// blueskyState is where the reader stands in the chat: in it, for what
// they wrote themselves; else by their own choice of who may message
// them here, and asked when Bluesky has them asked. Not at all when they
// take no messages from its author here.
func (h *InternalHandler) blueskyState(ctx context.Context, message servicecalls.BlueskyMessage) (string, bool) {
	if message.AuthorID == message.Reader {
		return constants.StateAccepted, true
	}
	allow, err := h.Settings.Allow(ctx, message.Reader)
	if err != nil {
		log.Println(err)
		return "", false
	}
	between := BetweenOf(h.relation(message.Reader, message.AuthorID), h.relation(message.AuthorID, message.Reader))
	state, ok := Admit(allow, between)
	if !ok {
		return "", false
	}
	if message.Requested {
		state = constants.StateRequest
	}
	return state, true
}

// blueskyBegin begins a chat with its first message: the reader in it,
// and its people on Bluesky; the others here who are in it on Bluesky
// come in as their own accounts read it.
func (h *InternalHandler) blueskyBegin(ctx context.Context, message servicecalls.BlueskyMessage, state string,
	body entities.Body, at time.Time) (*entities.Chat, int64, int) {
	chat := &entities.Chat{
		Network:   constants.NetworkATProto,
		Direct:    !message.Group,
		Name:      strings.TrimSpace(message.Name),
		StartedBy: message.AuthorID,
		Followers: []*entities.Follower{{PersonID: message.Reader, Role: constants.RoleFollower, State: state}},
	}
	people := others(append([]int64{message.AuthorID}, message.People...), message.Reader)
	if chat.Direct && len(people) != 1 {
		return nil, 0, http.StatusBadRequest
	}
	here, err := h.here(ctx, people, message.Reader)
	if err != nil {
		log.Println(err)
		return nil, 0, http.StatusInternalServerError
	}
	for _, id := range people {
		f := &entities.Follower{PersonID: id, Role: constants.RoleFollower, State: constants.StateAccepted, Remote: !here[id]}
		if here[id] {
			placed, ok := h.blueskyPlace(ctx, id, message.AuthorID)
			if !ok {
				continue
			}
			f.State = placed
		}
		chat.Followers = append(chat.Followers, f)
	}
	if chat.Direct {
		chat.Name = ""
	}

	sealedKey, version, key, err := h.Keys.New()
	if err != nil {
		log.Println(err)
		return nil, 0, http.StatusInternalServerError
	}
	chat.SealedKey, chat.KeyVersion = sealedKey, version
	id, messageID, err := h.Chats.Add(ctx, chat, func(id int64) (*entities.Message, error) {
		sealed, err := seal.Seal(key, id, message.AuthorID, body)
		if err != nil {
			return nil, err
		}
		return &entities.Message{AuthorID: message.AuthorID, Seal: constants.SealChat, Body: sealed, CreatedAt: at}, nil
	})
	if err != nil {
		log.Println(err)
		return nil, 0, http.StatusInternalServerError
	}
	h.Keys.Refollower(id, key)
	chat, err = h.Chats.Read(ctx, id)
	if err != nil {
		log.Println(err)
		return nil, 0, http.StatusInternalServerError
	}
	return chat, messageID, 0
}

// blueskyFollowers puts in the chat whoever a message shows is in it on
// Bluesky and is not here yet: its author, somebody on Bluesky who joined
// a group, as from elsewhere, or somebody here, by their own choice; and
// the reader, by where they stand, or again if they had left it or
// declined it, for Bluesky shows them a chat again when somebody writes
// in it.
func (h *InternalHandler) blueskyFollowers(ctx context.Context, chat *entities.Chat, message servicecalls.BlueskyMessage,
	state string) error {
	if f := chat.Follower(message.Reader); f == nil || !constants.Present(f.State) {
		if err := h.Chats.Put(ctx, chat.ID, message.Reader, state, false); err != nil {
			return err
		}
	}
	if message.AuthorID == message.Reader {
		return nil
	}
	if f := chat.Follower(message.AuthorID); f != nil && (constants.Present(f.State) || !f.Remote) {
		// In it; or somebody here who left it, and is out of it until
		// their own account says otherwise.
		return nil
	}
	here, err := h.here(ctx, []int64{message.AuthorID}, message.Reader)
	if err != nil {
		return err
	}
	if !here[message.AuthorID] {
		return h.Chats.Put(ctx, chat.ID, message.AuthorID, constants.StateAccepted, true)
	}
	// Somebody here who wrote it in Bluesky's app: in it from now, as
	// what they write here puts them.
	return h.Chats.Put(ctx, chat.ID, message.AuthorID, constants.StateAccepted, false)
}

// here says which of some people are people of this server; the rest
// are on Bluesky.
func (h *InternalHandler) here(ctx context.Context, people []int64, reader int64) (map[int64]bool, error) {
	nodes, err := h.Srv.ActorsGRPC.BatchRead(&libs_services.ActorGRPCBatchReadRequest{IDs: people},
		&an_entities.Viewer{ID: reader})
	if err != nil {
		return nil, err
	}
	here := map[int64]bool{}
	for _, node := range nodes {
		if node != nil && node.IsPerson() && !node.IsRemote() {
			here[node.ID] = true
		}
	}
	return here, nil
}

// blueskyPlace is where somebody here, other than the reader, stands in a
// chat begun on Bluesky: their own account read it too, or will, so they
// are in it as their choice of who may message them puts them.
func (h *InternalHandler) blueskyPlace(ctx context.Context, person, author int64) (string, bool) {
	if person == author {
		return constants.StateAccepted, true
	}
	return h.blueskyState(ctx, servicecalls.BlueskyMessage{Reader: person, AuthorID: author})
}

// writeAt seals a message in a chat and adds it, as written at a time of
// its own: when it was written on Bluesky.
func (env *Env) writeAt(ctx context.Context, chat *entities.Chat, authorID int64, body entities.Body, at time.Time) (int64, error) {
	key, err := env.Keys.Key(chat)
	if err != nil {
		return 0, err
	}
	sealed, err := seal.Seal(key, chat.ID, authorID, body)
	if err != nil {
		return 0, err
	}
	return env.Chats.AddMessage(ctx, &entities.Message{
		ChatID: chat.ID, AuthorID: authorID, Seal: constants.SealChat, Body: sealed, CreatedAt: at})
}

// blueskyChatState is a person here who accepted a chat on Bluesky, or
// left it there: the same here. A chat with nobody here left in it is
// deleted, its key with it.
func (h *InternalHandler) blueskyChatState(w http.ResponseWriter, r *http.Request) {
	var change servicecalls.BlueskyChatState
	if err := json.NewDecoder(r.Body).Decode(&change); err != nil || change.ChatID == 0 || change.PersonID == 0 ||
		(change.State != constants.StateAccepted && change.State != constants.StateLeft) {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	ctx := r.Context()
	chat, err := h.Chats.Read(ctx, change.ChatID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && chat.Network != constants.NetworkATProto) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	f := chat.Follower(change.PersonID)
	if f == nil || f.Remote || f.State == change.State {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// Accepting is for a request; leaving, for whoever is in it or asked.
	if change.State == constants.StateAccepted && f.State != constants.StateRequest {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := h.Chats.EditState(ctx, chat.ID, change.PersonID, change.State); err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	if change.State == constants.StateLeft {
		gone, err := h.Chats.DeleteIfEmpty(ctx, chat.ID)
		if err != nil {
			log.Println(err)
		}
		if gone {
			h.discard(chat)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// blueskyRemoval takes a message a person here deleted on Bluesky out of
// their own view: Bluesky deletes it for them alone, and so it is here.
func (h *InternalHandler) blueskyRemoval(w http.ResponseWriter, r *http.Request) {
	var removal servicecalls.BlueskyRemoval
	if err := json.NewDecoder(r.Body).Decode(&removal); err != nil || removal.MessageID == 0 || removal.PersonID == 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	ctx := r.Context()
	m, err := h.Chats.Message(ctx, removal.MessageID)
	if errors.Is(err, sql.ErrNoRows) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	chat, err := h.Chats.Read(ctx, m.ChatID)
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	if f := chat.Follower(removal.PersonID); chat.Network != constants.NetworkATProto || f == nil || f.Remote {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	if err := h.Chats.AddRemoval(ctx, removal.PersonID, m); err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
