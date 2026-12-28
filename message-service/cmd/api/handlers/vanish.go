package handlers

import (
	"context"
	"log"
	"net/http"
	"time"

	"anahita-libs/event"
	an_handlers "anahita-libs/handlers"
	"message/constants"
	"message/data/entities"

	"github.com/labstack/echo/v4"
)

// Vanishing messages (roadmap row 132 of anahita-web, the services'
// docs/plans/old-posts.md): a chat's timer, set by either of two in a chat
// of two, or by an admin in a larger one. A message sent while it is set
// vanishes that long after, for everybody: shown to nobody from then, and
// deleted by the sweep as its author's Delete would, on the fediverse too
// when it is ours. Never in a chat on Bluesky, which has no such thing.

// VanishEdit sets a chat's timer, or turns it off, and says so in the chat.
// What was sent before keeps the time it had.
func (h *ChatHandler) VanishEdit(c echo.Context) error {
	viewer := getViewer(c)
	req := &VanishEditRequest{}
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
	if !mayTime(chat, viewer.ID) {
		return c.NoContent(http.StatusForbidden)
	}
	if !constants.IsVanishChoice(*req.After) {
		return refuse(c, http.StatusUnprocessableEntity, RefusedVanish)
	}
	if *req.After != chat.VanishAfter {
		if err := h.Chats.EditVanish(ctx, chat.ID, *req.After); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
		h.notice(ctx, chat, viewer.ID, entities.Body{Notice: constants.NoticeVanish, VanishAfter: *req.After})
	}
	return h.reread(c, chat.ID)
}

// mayTime is whether somebody may set a chat's timer: either of two in a
// chat of two, an admin in a larger one; in it, either way.
func mayTime(chat *entities.Chat, personID int64) bool {
	f := chat.Follower(personID)
	if f == nil || f.State != constants.StateAccepted || f.Remote {
		return false
	}
	return chat.Direct || chat.IsAdmin(personID)
}

// vanishAt is when a message vanishes, nil for never.
func vanishAt(m *entities.Message) *time.Time {
	if m.VanishAt.IsZero() {
		return nil
	}
	at := m.VanishAt.UTC()
	return &at
}

// SweepVanished deletes, every so often, the messages past their time,
// as their authors' Delete would: each said to have gone, so that one of
// ours is taken back from other servers too. Their photos and voice notes
// go in their own sweeps, their message gone. One replica runs it
// (k8s), and a message deleted twice is deleted once.
func SweepVanished(ctx context.Context, env *Env) {
	ticker := time.NewTicker(constants.VanishSweepEvery)
	defer ticker.Stop()
	for {
		env.sweepVanished(ctx, time.Now().UTC())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// sweepVanished deletes up to a batch of the messages whose time had come
// by now, and is how many went.
func (env *Env) sweepVanished(ctx context.Context, now time.Time) int {
	list, err := env.Chats.Vanished(ctx, now, constants.VanishSweepBatch)
	if err != nil {
		log.Println("vanishing messages:", err)
		return 0
	}
	chats := map[int64]*entities.Chat{}
	gone := 0
	for _, m := range list {
		chat, ok := chats[m.ChatID]
		if !ok {
			chat, err = env.Chats.Read(ctx, m.ChatID)
			if err != nil {
				// The chat is gone, its messages with it.
				chat = nil
			}
			chats[m.ChatID] = chat
		}
		if err := env.Chats.DeleteMessage(ctx, m); err != nil {
			log.Printf("vanishing message %d: %v", m.ID, err)
			continue
		}
		env.sent(event.EventChatMessageDeleted, chat, m.ID, m.AuthorID)
		gone++
	}
	if gone > 0 {
		log.Printf("vanishing messages: %d deleted, their time come", gone)
	}
	return gone
}
