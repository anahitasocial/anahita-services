package handlers

import (
	"log"
	"net/http"

	"anahita-libs/event"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/servicecalls"
	"message/constants"

	"github.com/labstack/echo/v4"
)

// Accept takes a request: the viewer is in the chat from now.
func (h *ChatHandler) Accept(c echo.Context) error {
	return h.answer(c, constants.StateRequest, constants.StateAccepted)
}

// Decline refuses a request: the chat is gone from the viewer's
// list, and nothing more of it reaches them. Whoever wrote is not told.
func (h *ChatHandler) Decline(c echo.Context) error {
	return h.answer(c, constants.StateRequest, constants.StateDeclined)
}

// Leave takes the viewer out of a chat they are in. Nobody is told;
// the others no longer see them in it. When the last admin leaves, the
// follower there longest becomes one. Once nobody is left, the chat is
// deleted, its key with it.
func (h *ChatHandler) Leave(c echo.Context) error {
	return h.answer(c, constants.StateAccepted, constants.StateLeft)
}

// answer moves the viewer from one state to another, and deletes the
// chat once nobody is in it.
func (h *ChatHandler) answer(c echo.Context, from, to string) error {
	viewer := getViewer(c)
	req := &ChatRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, follower, status := h.chat(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	if follower.State != from {
		return c.NoContent(http.StatusConflict)
	}
	if err := h.Chats.EditState(ctx, chat.ID, viewer.ID, to); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if to == constants.StateLeft {
		go h.tell(event.EventChatLeft, chat, viewer.ID)
	}
	// On Bluesky, declining a chat is leaving it.
	if to == constants.StateAccepted {
		h.tellBluesky(chat, viewer.ID, servicecalls.BlueskyAccept, 0)
	} else {
		h.tellBluesky(chat, viewer.ID, servicecalls.BlueskyLeave, 0)
	}
	if to == constants.StateLeft && follower.Role == constants.RoleAdmin {
		// Somebody who comes back is not an admin again; and a chat left
		// without one has the follower there longest made one.
		if err := h.Chats.EditRole(ctx, chat.ID, viewer.ID, constants.RoleFollower); err != nil {
			log.Println(err)
		}
		if _, err := h.Chats.KeepAnAdmin(ctx, chat.ID); err != nil {
			log.Println(err)
		}
	}
	if to != constants.StateAccepted {
		gone, err := h.Chats.DeleteIfEmpty(ctx, chat.ID)
		if err != nil {
			log.Println(err)
		}
		if gone {
			h.discard(chat)
		}
	}
	return c.NoContent(http.StatusNoContent)
}

// MarkRead records how far the viewer has read: theirs alone, never shown
// to the others (Nobody is tracked).
func (h *ChatHandler) MarkRead(c echo.Context) error {
	viewer := getViewer(c)
	req := &ReadRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, follower, status := h.ours(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	read := min(req.MessageID, chat.LastMessageID)
	if err := h.Chats.MarkRead(ctx, chat.ID, viewer.ID, read); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	// Read further: being mentioned there is news no more.
	if read > follower.LastReadID {
		go h.tell(event.EventChatRead, chat, viewer.ID)
		h.tellBluesky(chat, viewer.ID, servicecalls.BlueskyRead, read)
	}
	return c.NoContent(http.StatusNoContent)
}

// MarkAllRead marks every chat the viewer accepted read, as far as its
// newest message: Mark all as read. Requests stay as they are.
func (h *ChatHandler) MarkAllRead(c echo.Context) error {
	viewer := getViewer(c)
	ctx := c.Request().Context()
	chats, err := h.Chats.UnreadChats(ctx, viewer.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	for _, chat := range chats {
		if err := h.Chats.MarkRead(ctx, chat.ID, viewer.ID, chat.LastMessageID); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
		go h.tell(event.EventChatRead, chat, viewer.ID)
		h.tellBluesky(chat, viewer.ID, servicecalls.BlueskyRead, chat.LastMessageID)
	}
	return c.NoContent(http.StatusNoContent)
}

// Unread is how many chats have a message the viewer has not read,
// and how many requests wait for them: the badge beside Messages.
func (h *ChatHandler) Unread(c echo.Context) error {
	viewer := getViewer(c)
	chats, requests, asking, err := h.Chats.Unread(c.Request().Context(), viewer.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.looking(viewer.ID)
	return c.JSON(http.StatusOK, UnreadResponse{Chats: chats, Requests: requests, Asking: asking})
}
