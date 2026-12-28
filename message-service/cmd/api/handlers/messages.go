package handlers

import (
	"database/sql"
	"errors"
	"log"
	"net/http"

	"anahita-libs/event"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/ratelimit"
	"anahita-libs/servicecalls"
	"message/constants"
	"message/data/entities"
	"message/data/repositories"
	"message/seal"

	"github.com/labstack/echo/v4"
)

type MessageHandler struct {
	*Env
}

// Browse is a page of a chat's messages, newest first, but those of
// anybody the viewer blocks.
func (h *MessageHandler) Browse(c echo.Context) error {
	viewer := getViewer(c)
	req := &MessagesBrowseRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, _, status := h.ours(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	limit := req.Limit
	if limit == 0 {
		limit = constants.PageSize
	}

	page, err := h.Chats.MessagesFor(ctx, viewer.ID, chat.ID, req.Before, since(chat, viewer), limit+1)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	more := uint64(len(page)) > limit
	if more {
		page = page[:limit]
	}

	hidden := h.hidden(chat, viewer)
	data := []*MessageResponse{}
	for _, m := range page {
		if hidden[m.AuthorID] {
			continue
		}
		if r := h.open(chat, m); r != nil {
			data = append(data, r)
		}
	}
	h.decorate(ctx, chat, viewer, data)
	h.addLanguages(ctx, viewer, data)
	return c.JSON(http.StatusOK, MessagesResponse{Data: data, HasMore: more})
}

// Add writes in a chat. Answering a request accepts it, and writing in a
// chat of two the viewer left brings it back to them. In a chat of two, a
// block either way stops it, and the other, if they left, is asked again,
// or in it, by their own choice.
func (h *MessageHandler) Add(c echo.Context) error {
	viewer := getViewer(c)
	req := &MessageAddRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, follower, status := h.ours(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	body, refused := h.body(req.MessageFields, viewer)
	if refused != "" {
		return refuse(c, http.StatusUnprocessableEntity, refused)
	}
	if req.ReplyTo > 0 {
		if _, status := h.reactable(ctx, chat, req.ReplyTo, viewer); status != 0 {
			return refuse(c, http.StatusUnprocessableEntity, RefusedReply)
		}
		body.ReplyTo = req.ReplyTo
	}
	photos, refused, err := h.photosFor(ctx, chat, viewer, req.Photos)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if refused != "" {
		return refuse(c, http.StatusUnprocessableEntity, refused)
	}
	body.Photos = photos
	voiceNote, refused, err := h.voiceNoteFor(ctx, chat, viewer, req.MessageFields)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if refused != "" {
		return refuse(c, http.StatusUnprocessableEntity, refused)
	}
	body.VoiceNote = voiceNote

	if chat.Direct {
		for _, other := range chat.Followers {
			if other.PersonID == viewer.ID {
				continue
			}
			between := BetweenOf(h.relation(other.PersonID, viewer.ID), h.relation(viewer.ID, other.PersonID))
			if between.Blocked {
				return refuse(c, http.StatusForbidden, RefusedCannotMessage)
			}
			if other.State == constants.StateLeft {
				allow, err := h.Settings.Allow(ctx, other.PersonID)
				if err != nil {
					log.Println(err)
					return c.NoContent(http.StatusInternalServerError)
				}
				state, ok := Admit(allow, between)
				if !ok {
					return refuse(c, http.StatusForbidden, RefusedCannotMessage)
				}
				if err := h.Chats.EditState(ctx, chat.ID, other.PersonID, state); err != nil {
					log.Println(err)
					return c.NoContent(http.StatusInternalServerError)
				}
			}
		}
	}

	if h.limited(constants.RateLimitMessages, viewer, ratelimit.Limit{
		Max: constants.MessagesPerMinute, Window: constants.MessagesWindow}) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	// Answering a request accepts it; writing in a chat of two one left
	// or declined brings it back.
	if follower.State != constants.StateAccepted {
		if err := h.Chats.EditState(ctx, chat.ID, viewer.ID, constants.StateAccepted); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}

	key, err := h.Keys.Key(chat)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	sealed, err := seal.Seal(key, chat.ID, viewer.ID, body)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	m := &entities.Message{ChatID: chat.ID, AuthorID: viewer.ID, Seal: constants.SealChat, Body: sealed}
	if _, err := h.Chats.AddMessage(ctx, m); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	// Its photos name it, all or none: one sent meanwhile with another
	// message takes this one back.
	if len(photos) > 0 {
		if err := h.Photos.Attach(ctx, chat.ID, viewer.ID, m.ID, photoIDs(photos)); err != nil {
			if err := h.Chats.DeleteMessage(ctx, m); err != nil {
				log.Printf("message: taking back %d, its photos taken: %v", m.ID, err)
			}
			if errors.Is(err, repositories.ErrPhotoTaken) {
				return refuse(c, http.StatusUnprocessableEntity, RefusedPhotos)
			}
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}
	// Its voice note names it; one sent meanwhile takes this one back.
	if voiceNote > 0 {
		if err := h.VoiceNotes.Attach(ctx, chat.ID, viewer.ID, m.ID, voiceNote); err != nil {
			if err := h.Chats.DeleteMessage(ctx, m); err != nil {
				log.Printf("message: taking back %d, its voice note taken: %v", m.ID, err)
			}
			if errors.Is(err, repositories.ErrVoiceNoteTaken) {
				return refuse(c, http.StatusUnprocessableEntity, RefusedVoiceNote)
			}
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}
	// On Bluesky, as the author's own account; kept here only once it is
	// there.
	if onBluesky(chat) {
		if status, refused := h.toBluesky(ctx, chat, m, body, ""); status != 0 {
			if err := h.Chats.DeleteMessage(ctx, m); err != nil {
				log.Printf("message: taking back %d, not sent: %v", m.ID, err)
			}
			return refuse(c, status, refused)
		}
	}
	_ = h.Chats.MarkRead(ctx, chat.ID, viewer.ID, m.ID)
	go h.mention(chat, body.Text, viewer)
	h.sent(event.EventChatSent, chat, m.ID, viewer.ID)

	resp := &MessageResponse{
		ID:        m.ID,
		ChatID:    m.ChatID,
		AuthorID:  m.AuthorID,
		Text:      body.Text,
		Post:      body.Post,
		CreatedAt: m.CreatedAt,
		VanishAt:  vanishAt(m),
		ReplyTo:   replyOf(body),
		Photos:    photoRefs(body),
		VoiceNote: voiceNoteRef(body),
	}
	h.decorate(ctx, chat, viewer, []*MessageResponse{resp})
	return c.JSON(http.StatusCreated, resp)
}

// Delete deletes one of the viewer's own messages, for everybody.
func (h *MessageHandler) Delete(c echo.Context) error {
	viewer := getViewer(c)
	req := &MessageRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, _, status := h.chat(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	if onBluesky(chat) {
		return refuse(c, http.StatusConflict, RefusedBluesky)
	}
	m, err := h.Chats.Message(ctx, req.MessageID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && m.ChatID != chat.ID) {
		return c.NoContent(http.StatusNotFound)
	}
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if m.AuthorID != viewer.ID {
		return c.NoContent(http.StatusForbidden)
	}
	if err := h.Chats.DeleteMessage(ctx, m); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.sent(event.EventChatMessageDeleted, chat, m.ID, viewer.ID)
	return c.NoContent(http.StatusNoContent)
}

// Remove takes somebody else's message out of the viewer's own view of the
// chat: from an account they did not want to hear from. The others still
// see it, and its author is not told. One's own is deleted instead, but in
// a chat on Bluesky, where any message is removed, and Bluesky is told.
func (h *MessageHandler) Remove(c echo.Context) error {
	viewer := getViewer(c)
	req := &MessageRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, _, status := h.ours(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	m, err := h.Chats.Message(ctx, req.MessageID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (m.ChatID != chat.ID || m.CreatedAt.Before(since(chat, viewer)))) {
		return c.NoContent(http.StatusNotFound)
	}
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if m.AuthorID == viewer.ID && !onBluesky(chat) {
		return c.NoContent(http.StatusConflict)
	}
	if err := h.Chats.AddRemoval(ctx, viewer.ID, m); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.tellBluesky(chat, viewer.ID, servicecalls.BlueskyRemove, m.ID)
	return c.NoContent(http.StatusNoContent)
}
