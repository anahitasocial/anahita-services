package handlers

import (
	"context"
	"log"
	"net/http"
	"time"

	an_entities "anahita-libs/data/entities"
	an_handlers "anahita-libs/handlers"
	"message/constants"
	"message/data/entities"
	"message/seal"

	"github.com/labstack/echo/v4"
)

// A chat becoming a group (plans/done/direct-messages.md, Part 3, item 17): an
// admin asks, choosing whether its messages are kept; everybody is told in
// the chat, and for a day any follower may stop it, and anybody may take
// their own messages out of what is kept. Then its admins may go on, for
// seven days, after which it lapses. Nothing here needs a clock running:
// where it stands is worked out from when it was asked.

// GroupAsk asks to make a chat a group.
func (h *ChatHandler) GroupAsk(c echo.Context) error {
	viewer := getViewer(c)
	req := &GroupAskRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	chat, status, refused := h.administered(c, req.ID)
	if status != 0 {
		return failed(c, status, refused)
	}
	// A group is this server's: people on other servers could not follow
	// it as they follow the chat.
	if chat.Remote() {
		return refuse(c, http.StatusConflict, RefusedRemote)
	}
	if chat.GroupStage(time.Now().UTC()) != "" {
		return c.NoContent(http.StatusConflict)
	}
	ctx := c.Request().Context()
	if err := h.Chats.AskGroup(ctx, chat.ID, viewer.ID, *req.Keep); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.notice(ctx, chat, viewer.ID, entities.Body{Notice: constants.NoticeGroupAsked, Keep: *req.Keep})
	return h.reread(c, chat.ID)
}

// GroupStop stops it: any follower through the day after it was asked,
// and its admins after that.
func (h *ChatHandler) GroupStop(c echo.Context) error {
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
	if follower.State != constants.StateAccepted {
		return c.NoContent(http.StatusForbidden)
	}
	switch chat.GroupStage(time.Now().UTC()) {
	case "":
		return c.NoContent(http.StatusConflict)
	case constants.GroupReady:
		if !chat.IsAdmin(viewer.ID) {
			return c.NoContent(http.StatusForbidden)
		}
	}
	if err := h.Chats.AskGroup(ctx, chat.ID, 0, false); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.notice(ctx, chat, viewer.ID, entities.Body{Notice: constants.NoticeGroupStopped})
	return c.NoContent(http.StatusNoContent)
}

// GroupKeepOut takes the viewer's own messages out of what is kept when
// the chat becomes a group, or puts them back.
func (h *ChatHandler) GroupKeepOut(c echo.Context) error {
	viewer := getViewer(c)
	req := &KeepOutRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, follower, status := h.chat(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	if follower.State != constants.StateAccepted {
		return c.NoContent(http.StatusForbidden)
	}
	if chat.GroupStage(time.Now().UTC()) == "" || !chat.GroupKeep {
		return c.NoContent(http.StatusConflict)
	}
	if err := h.Chats.KeepOut(ctx, chat.ID, viewer.ID, *req.Out); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return h.reread(c, chat.ID)
}

// notice writes a notice in a chat, in the name of whoever did it. A
// notice that cannot be written is said in the log; what it tells of is
// done all the same.
func (env *Env) notice(ctx context.Context, chat *entities.Chat, by int64, body entities.Body) {
	key, err := env.Keys.Key(chat)
	if err == nil {
		var sealed []byte
		sealed, err = seal.Seal(key, chat.ID, by, body)
		if err == nil {
			m := &entities.Message{ChatID: chat.ID, AuthorID: by, Seal: constants.SealChat, Body: sealed, Lasting: true}
			if _, err = env.Chats.AddMessage(ctx, m); err == nil {
				_ = env.Chats.MarkRead(ctx, chat.ID, by, m.ID)
			}
		}
	}
	if err != nil {
		log.Printf("chat %d: notice %s: %v", chat.ID, body.Notice, err)
	}
}

// groupSeen is where a chat stands in becoming a group, as the viewer sees
// it; nil when nobody asked.
func groupSeen(chat *entities.Chat, viewer *an_entities.Viewer, now time.Time) *GroupResponse {
	stage := chat.GroupStage(now)
	if stage == "" {
		return nil
	}
	ready := chat.GroupAskedAt.Add(constants.GroupNotice)
	r := &GroupResponse{
		Stage:   stage,
		AskedBy: chat.GroupAskedBy,
		AskedAt: chat.GroupAskedAt,
		ReadyAt: ready,
		Lapses:  ready.Add(constants.GroupLapse),
		Keep:    chat.GroupKeep,
	}
	if f := chat.Follower(viewer.ID); f != nil {
		r.KeptOut = f.KeptOut
	}
	return r
}
