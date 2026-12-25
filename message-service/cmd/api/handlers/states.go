package handlers

import (
	"log"
	"net/http"

	an_handlers "anahita-libs/handlers"
	"message/constants"

	"github.com/labstack/echo/v4"
)

// Accept takes a request: the viewer is in the conversation from now.
func (h *ConversationHandler) Accept(c echo.Context) error {
	return h.answer(c, constants.StateRequest, constants.StateAccepted)
}

// Decline refuses a request: the conversation is gone from the viewer's
// list, and nothing more of it reaches them. Whoever wrote is not told.
func (h *ConversationHandler) Decline(c echo.Context) error {
	return h.answer(c, constants.StateRequest, constants.StateDeclined)
}

// Leave takes the viewer out of a conversation they are in. Nobody is told;
// the others no longer see them in it. Once nobody is left, the
// conversation is deleted, its key with it.
func (h *ConversationHandler) Leave(c echo.Context) error {
	return h.answer(c, constants.StateAccepted, constants.StateLeft)
}

// answer moves the viewer from one state to another, and deletes the
// conversation once nobody is in it.
func (h *ConversationHandler) answer(c echo.Context, from, to string) error {
	viewer := getViewer(c)
	req := &ConversationRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	conversation, member, status := h.conversation(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	if member.State != from {
		return c.NoContent(http.StatusConflict)
	}
	if err := h.Conversations.SetState(ctx, conversation.ID, viewer.ID, to); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if to != constants.StateAccepted {
		gone, err := h.Conversations.DeleteIfEmpty(ctx, conversation.ID)
		if err != nil {
			log.Println(err)
		}
		if gone {
			h.Keys.Forget(conversation.ID)
		}
	}
	return c.NoContent(http.StatusNoContent)
}

// MarkRead records how far the viewer has read: theirs alone, never shown
// to the others (Nobody is tracked).
func (h *ConversationHandler) MarkRead(c echo.Context) error {
	viewer := getViewer(c)
	req := &ReadRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	conversation, _, status := h.conversation(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	read := min(req.MessageID, conversation.LastMessageID)
	if err := h.Conversations.MarkRead(ctx, conversation.ID, viewer.ID, read); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.NoContent(http.StatusNoContent)
}

// Unread is how many conversations have a message the viewer has not read,
// and how many requests wait for them: the badge beside Messages.
func (h *ConversationHandler) Unread(c echo.Context) error {
	viewer := getViewer(c)
	conversations, requests, err := h.Conversations.Unread(c.Request().Context(), viewer.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, UnreadResponse{Conversations: conversations, Requests: requests})
}
