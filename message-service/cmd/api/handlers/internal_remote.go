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
	"unicode/utf8"

	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	"anahita-libs/ratelimit"
	"anahita-libs/servicecalls"
	"message/constants"
	"message/data/entities"
	"message/seal"
)

// What activitypub-service asks, for messages with the fediverse (roadmap
// row 123, phase 2): a message written here, to send; and a message from
// another server, to add or take back. Somebody there who is gone is
// heard of on the bus, as a purge (events.go).

// outgoing answers a message to send to the people of its chat on other
// servers: its words, opened, its author, the others in the chat, here
// and elsewhere, the message it answers, and the one before it.
func (h *InternalHandler) outgoing(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	m, err := h.Chats.Message(ctx, number(r, "message"))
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
	opened := h.open(chat, m)
	if opened == nil || opened.Notice != "" || !chat.Remote() {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}

	message := servicecalls.OutgoingMessage{
		ID:        m.ID,
		ChatID:    chat.ID,
		AuthorID:  m.AuthorID,
		Text:      opened.Text,
		People:    []int64{},
		CreatedAt: m.CreatedAt,
	}
	if opened.Post != nil {
		message.PostID = opened.Post.ID
	}
	if opened.ReplyTo != nil {
		message.ReplyTo = opened.ReplyTo.ID
	}
	if message.Photos, err = h.outgoingPhotos(ctx, chat, m, opened.Photos); err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	if message.VoiceNote, err = h.outgoingVoiceNote(ctx, chat, m, opened.VoiceNote); err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	for _, f := range chat.Followers {
		if f.PersonID != m.AuthorID && (f.State == constants.StateAccepted || f.State == constants.StateRequest) {
			message.People = append(message.People, f.PersonID)
		}
	}
	before, err := h.Chats.Messages(ctx, chat.ID, m.ID, time.Time{}, 1)
	if err != nil {
		log.Println(err)
	}
	if len(before) > 0 {
		message.Previous = before[0].ID
	}
	servicecalls.AnswerJSON(w, message)
}

// remoteAdd adds a message from somebody on another server: in the chat
// activitypub-service found for it, if its author is in it; else in the
// chat of two between its author and the one person here it names, or the
// chat of several with exactly its people; else in a new chat, begun by
// its author, with those named here who take part in the fediverse and
// take messages from them, each by their own choice. Its photos, which
// activitypub-service fetched, are made and sealed as a photo sent here is.
func (h *InternalHandler) remoteAdd(w http.ResponseWriter, r *http.Request) {
	var message servicecalls.RemoteMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, servicecalls.RemoteMessageMaxBytes)).Decode(&message); err != nil || message.AuthorID == 0 {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "malformed")
		return
	}
	text := cutRunes(strings.TrimSpace(message.Text), constants.MaxRemoteLength)
	if text == "" && len(message.Photos) == 0 && message.VoiceNote == nil {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "empty")
		return
	}
	ctx := r.Context()
	author := &an_entities.Viewer{ID: message.AuthorID}

	chat, status := h.chatFor(ctx, message, author)
	if status != 0 {
		servicecalls.Answer(w, status, 0, http.StatusText(status))
		return
	}
	if len(message.Photos) > 0 && h.limited(constants.RateLimitPhotos, author, ratelimit.Limit{
		Max: constants.PhotosPerMinute, Window: constants.MessagesWindow}) {
		servicecalls.Answer(w, http.StatusTooManyRequests, 0, "too_many")
		return
	}
	if chat == nil {
		if h.limited(constants.RateLimitChats, author, ratelimit.Limit{
			Max: constants.ChatsPerHour, Window: constants.ChatsWindow}) {
			servicecalls.Answer(w, http.StatusTooManyRequests, 0, "too_many")
			return
		}
		received, status := h.begin(ctx, message, text, author)
		if status != 0 {
			servicecalls.Answer(w, status, 0, http.StatusText(status))
			return
		}
		h.photosOfFirst(ctx, received, author.ID, text, message.Photos, message.VoiceNote)
		servicecalls.AnswerJSON(w, received)
		return
	}

	if h.limited(constants.RateLimitMessages, author, ratelimit.Limit{
		Max: constants.MessagesPerMinute, Window: constants.MessagesWindow}) {
		servicecalls.Answer(w, http.StatusTooManyRequests, 0, "too_many")
		return
	}
	// In a chat of two, a block either way stops it, and the person here,
	// if they left it, is asked again, or in it, by their own choice.
	if chat.Direct {
		for _, f := range chat.Followers {
			if f.PersonID == author.ID || f.Remote {
				continue
			}
			between := BetweenOf(h.relation(f.PersonID, author.ID), h.relation(author.ID, f.PersonID))
			if between.Blocked {
				servicecalls.Answer(w, http.StatusForbidden, 0, RefusedCannotMessage)
				return
			}
			if f.State == constants.StateLeft {
				allow, err := h.Settings.Allow(ctx, f.PersonID)
				if err != nil {
					log.Println(err)
					servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
					return
				}
				state, ok := Admit(allow, between)
				if !ok {
					servicecalls.Answer(w, http.StatusForbidden, 0, RefusedCannotMessage)
					return
				}
				if message.Limited {
					state = constants.StateRequest
				}
				if err := h.Chats.EditState(ctx, chat.ID, f.PersonID, state); err != nil {
					log.Println(err)
					servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
					return
				}
			}
		}
	}

	kept, refs, status := h.remotePhotos(ctx, chat, author.ID, message.Photos)
	if status != 0 {
		servicecalls.Answer(w, status, 0, "failed")
		return
	}
	voiceNote := h.remoteVoiceNote(ctx, chat, author.ID, message.VoiceNote)
	text = unmade(text, message.VoiceNote, voiceNote)
	if text == "" && len(kept) == 0 && voiceNote == nil {
		servicecalls.Answer(w, http.StatusBadRequest, 0, "empty")
		return
	}
	body := entities.Body{Text: text, Photos: refs}
	if voiceNote != nil {
		body.VoiceNote = voiceNote.ID
	}
	if message.ReplyTo > 0 {
		if replied, err := h.Chats.Message(ctx, message.ReplyTo); err == nil && replied.ChatID == chat.ID {
			body.ReplyTo = replied.ID
		}
	}
	id, err := h.write(ctx, chat, author.ID, body)
	if err != nil {
		log.Println(err)
		h.forgetPhotos(kept)
		h.forgetVoiceNote(voiceNote)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	err = h.attachRemotePhotos(ctx, chat, author.ID, id, kept, nil)
	if err == nil && voiceNote != nil {
		err = h.VoiceNotes.Attach(ctx, chat.ID, author.ID, id, voiceNote.ID)
	}
	if err != nil {
		log.Println(err)
		h.forgetPhotos(kept)
		h.forgetVoiceNote(voiceNote)
		if m, err := h.Chats.Message(ctx, id); err == nil {
			_ = h.Chats.DeleteMessage(ctx, m)
		}
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	servicecalls.AnswerJSON(w, servicecalls.ReceivedMessage{ID: id, ChatID: chat.ID})
}

// unmade is a message's words, with the line its sender's server gave for
// a sound that could not be made into a voice note after them.
func unmade(text string, sound *servicecalls.RemoteVoiceNote, made *entities.VoiceNote) string {
	if sound == nil || made != nil || sound.Unmade == "" {
		return text
	}
	return cutRunes(strings.TrimSpace(text+"\n\n"+sound.Unmade), constants.MaxRemoteLength)
}

// photosOfFirst puts the photos and the voice note of a message that began
// a chat in it, once the chat is there: its words stay if they cannot be.
func (h *InternalHandler) photosOfFirst(ctx context.Context, received servicecalls.ReceivedMessage, authorID int64,
	text string, photos []servicecalls.RemotePhoto, sound *servicecalls.RemoteVoiceNote) {
	if len(photos) == 0 && sound == nil {
		return
	}
	chat, err := h.Chats.Read(ctx, received.ChatID)
	if err != nil {
		log.Println(err)
		return
	}
	kept, refs, status := h.remotePhotos(ctx, chat, authorID, photos)
	if status != 0 {
		log.Printf("chat %d: the photos of its first message not kept: %d", chat.ID, status)
		return
	}
	voiceNote := h.remoteVoiceNote(ctx, chat, authorID, sound)
	whole := unmade(text, sound, voiceNote)
	if len(kept) == 0 && voiceNote == nil && whole == text {
		return
	}
	text = whole
	body := entities.Body{Text: text, Photos: refs}
	if voiceNote != nil {
		body.VoiceNote = voiceNote.ID
	}
	err = h.resealFirst(ctx, chat, authorID, received.ID, body)
	if err == nil {
		err = h.attachRemotePhotos(ctx, chat, authorID, received.ID, kept, nil)
	}
	if err == nil && voiceNote != nil {
		err = h.VoiceNotes.Attach(ctx, chat.ID, authorID, received.ID, voiceNote.ID)
	}
	if err != nil {
		log.Printf("chat %d: the photos or voice note of its first message not kept: %v", chat.ID, err)
		h.forgetPhotos(kept)
		h.forgetVoiceNote(voiceNote)
	}
}

// chatFor is the chat a message from another server is in, already: the
// one named, when its author is in it (404 when not), or the one with its
// people; nil when it begins one.
func (h *InternalHandler) chatFor(ctx context.Context, message servicecalls.RemoteMessage,
	author *an_entities.Viewer) (*entities.Chat, int) {
	if message.ChatID > 0 {
		chat, err := h.Chats.Read(ctx, message.ChatID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, http.StatusNotFound
		}
		if err != nil {
			log.Println(err)
			return nil, http.StatusInternalServerError
		}
		if f := chat.Follower(author.ID); f == nil || !f.Remote || !constants.Present(f.State) {
			return nil, http.StatusNotFound
		}
		return chat, 0
	}
	people := others(message.People, author.ID)
	if len(people) == 0 || len(people)+1 > constants.MaxPeople {
		return nil, http.StatusBadRequest
	}
	var chat *entities.Chat
	var err error
	if len(people) == 1 {
		chat, err = h.Chats.Direct(ctx, constants.NetworkActivityPub, author.ID, people[0])
	} else {
		chat, err = h.Chats.WithPeople(ctx, constants.NetworkActivityPub, append([]int64{author.ID}, people...))
	}
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError
	}
	return chat, 0
}

// begin begins a chat with a message from another server. Its author and
// the others from elsewhere are in it; each person here named who takes
// part in the fediverse is in it or asked, by their own choice, and asked
// whatever their choice when the author's server is limited here; those
// who take no messages from the author are left out. Its first person here
// is its admin: nobody on another server is one. 403 when nobody here is
// left.
func (h *InternalHandler) begin(ctx context.Context, message servicecalls.RemoteMessage, text string,
	author *an_entities.Viewer) (servicecalls.ReceivedMessage, int) {
	people := others(message.People, author.ID)
	nodes, err := h.Srv.ActorsGRPC.BatchRead(&libs_services.ActorGRPCBatchReadRequest{
		IDs: append([]int64{author.ID}, people...)}, author)
	if err != nil {
		log.Println(err)
		return servicecalls.ReceivedMessage{}, http.StatusInternalServerError
	}
	byID := map[int64]*an_entities.AnahitaNode{}
	for _, node := range nodes {
		byID[node.ID] = node
	}
	if !onFediverse(byID[author.ID]) {
		return servicecalls.ReceivedMessage{}, http.StatusBadRequest
	}
	local := []int64{}
	remote := []int64{}
	for _, id := range people {
		switch node := byID[id]; {
		case node != nil && node.IsPerson() && !node.IsRemote():
			local = append(local, id)
		case onFediverse(node):
			remote = append(remote, id)
		}
	}

	federating := h.federating(ctx, local)
	allows, err := h.Settings.Allows(ctx, local)
	if err != nil {
		log.Println(err)
		return servicecalls.ReceivedMessage{}, http.StatusInternalServerError
	}
	chat := &entities.Chat{
		Network:   constants.NetworkActivityPub,
		Direct:    len(people) == 1,
		StartedBy: author.ID,
		Followers: []*entities.Follower{{
			PersonID: author.ID, Role: constants.RoleFollower, State: constants.StateAccepted, Remote: true}},
	}
	admin := false
	for _, id := range local {
		if !federating[id] {
			continue
		}
		state, ok := Admit(allows[id], BetweenOf(h.relation(id, author.ID), h.relation(author.ID, id)))
		if !ok {
			continue
		}
		if message.Limited {
			state = constants.StateRequest
		}
		role := constants.RoleFollower
		if !admin {
			role, admin = constants.RoleAdmin, true
		}
		chat.Followers = append(chat.Followers, &entities.Follower{PersonID: id, Role: role, State: state})
	}
	if !admin {
		return servicecalls.ReceivedMessage{}, http.StatusForbidden
	}
	for _, id := range remote {
		chat.Followers = append(chat.Followers, &entities.Follower{
			PersonID: id, Role: constants.RoleFollower, State: constants.StateAccepted, Remote: true})
	}

	sealedKey, version, key, err := h.Keys.New()
	if err != nil {
		log.Println(err)
		return servicecalls.ReceivedMessage{}, http.StatusInternalServerError
	}
	chat.SealedKey, chat.KeyVersion = sealedKey, version
	id, messageID, err := h.Chats.Add(ctx, chat, func(id int64) (*entities.Message, error) {
		sealed, err := seal.Seal(key, id, author.ID, entities.Body{Text: text})
		if err != nil {
			return nil, err
		}
		return &entities.Message{AuthorID: author.ID, Seal: constants.SealChat, Body: sealed}, nil
	})
	if err != nil {
		log.Println(err)
		return servicecalls.ReceivedMessage{}, http.StatusInternalServerError
	}
	h.Keys.Refollower(id, key)
	return servicecalls.ReceivedMessage{ID: messageID, ChatID: id}, 0
}

// write seals a message in a chat and adds it.
func (env *Env) write(ctx context.Context, chat *entities.Chat, authorID int64, body entities.Body) (int64, error) {
	key, err := env.Keys.Key(chat)
	if err != nil {
		return 0, err
	}
	sealed, err := seal.Seal(key, chat.ID, authorID, body)
	if err != nil {
		return 0, err
	}
	return env.Chats.AddMessage(ctx, &entities.Message{
		ChatID: chat.ID, AuthorID: authorID, Seal: constants.SealChat, Body: sealed})
}

// remoteDelete deletes a message its author on another server took back.
func (h *InternalHandler) remoteDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	m, err := h.Chats.Message(ctx, number(r, "id"))
	if errors.Is(err, sql.ErrNoRows) {
		servicecalls.Answer(w, http.StatusNotFound, 0, "not_found")
		return
	}
	if err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	if m.AuthorID != number(r, "author_id") {
		servicecalls.Answer(w, http.StatusForbidden, 0, "not_theirs")
		return
	}
	if err := h.Chats.DeleteMessage(ctx, m); err != nil {
		log.Println(err)
		servicecalls.Answer(w, http.StatusInternalServerError, 0, "failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cutRunes is s, cut to at most n characters.
func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// others is ids without repeats, and without the one given.
func others(ids []int64, without int64) []int64 {
	seen := map[int64]bool{without: true}
	out := []int64{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
