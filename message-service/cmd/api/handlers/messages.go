package handlers

import (
	"database/sql"
	"errors"
	"log"
	"net/http"

	an_handlers "anahita-libs/handlers"
	"anahita-libs/ratelimit"
	"message/constants"
	"message/data/entities"
	"message/seal"

	"github.com/labstack/echo/v4"
)

type MessageHandler struct {
	*Env
}

// Browse is a page of a conversation's messages, newest first, but those of
// anybody the viewer blocks.
func (h *MessageHandler) Browse(c echo.Context) error {
	viewer := getViewer(c)
	req := &MessagesBrowseRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	conversation, _, status := h.conversation(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	limit := req.Limit
	if limit == 0 {
		limit = constants.PageSize
	}

	page, err := h.Conversations.Messages(ctx, conversation.ID, req.Before, limit+1)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	more := uint64(len(page)) > limit
	if more {
		page = page[:limit]
	}

	hidden := h.hidden(conversation, viewer)
	data := []*MessageResponse{}
	for _, m := range page {
		if hidden[m.AuthorID] {
			continue
		}
		if r := h.open(conversation, m); r != nil {
			data = append(data, r)
		}
	}
	return c.JSON(http.StatusOK, MessagesResponse{Data: data, HasMore: more})
}

// Add writes in a conversation. Answering a request accepts it. In a
// conversation of two, a block either way stops it, and somebody who left
// is asked again, or in it, by their own choice.
func (h *MessageHandler) Add(c echo.Context) error {
	viewer := getViewer(c)
	req := &MessageAddRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	conversation, member, status := h.conversation(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}

	body, refused := h.body(req.MessageFields, viewer)
	if refused != "" {
		return refuse(c, http.StatusUnprocessableEntity, refused)
	}

	if len(conversation.Members) == 2 {
		for _, other := range conversation.Members {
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
				if err := h.Conversations.SetState(ctx, conversation.ID, other.PersonID, state); err != nil {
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

	if member.State == constants.StateRequest {
		if err := h.Conversations.SetState(ctx, conversation.ID, viewer.ID, constants.StateAccepted); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}

	key, err := h.Keys.Key(conversation)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	sealed, err := seal.Seal(key, conversation.ID, viewer.ID, body)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	m := &entities.Message{ConversationID: conversation.ID, AuthorID: viewer.ID, Seal: constants.SealConversation, Body: sealed}
	if _, err := h.Conversations.AddMessage(ctx, m); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	_ = h.Conversations.MarkRead(ctx, conversation.ID, viewer.ID, m.ID)

	return c.JSON(http.StatusCreated, &MessageResponse{
		ID:             m.ID,
		ConversationID: m.ConversationID,
		AuthorID:       m.AuthorID,
		Text:           body.Text,
		Post:           body.Post,
		CreatedAt:      m.CreatedAt,
	})
}

// Delete deletes one of the viewer's own messages, for everybody.
func (h *MessageHandler) Delete(c echo.Context) error {
	viewer := getViewer(c)
	req := &MessageRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	conversation, _, status := h.conversation(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	m, err := h.Conversations.Message(ctx, req.MessageID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && m.ConversationID != conversation.ID) {
		return c.NoContent(http.StatusNotFound)
	}
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if m.AuthorID != viewer.ID {
		return c.NoContent(http.StatusForbidden)
	}
	if err := h.Conversations.DeleteMessage(ctx, m); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.NoContent(http.StatusNoContent)
}
