package handlers

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"log"
	"net/http"

	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	"anahita-libs/event"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/ratelimit"
	"message/constants"
	"message/data/entities"

	"github.com/labstack/echo/v4"
)

// A chat's admins name it, add and take out its followers, make others
// admins, and make its invite link (plans/direct-messages.md, Part 3). A
// chat of two has none of these: a new chat is begun with everybody
// instead.

// administered is a chat the viewer is an admin of, and not one of two;
// 0 and the chat, or a status, with a refusal when there is one.
func (h *ChatHandler) administered(c echo.Context, id int64) (*entities.Chat, int, string) {
	viewer := getViewer(c)
	chat, _, status := h.chat(c.Request().Context(), id, viewer)
	if status != 0 {
		return nil, status, ""
	}
	if !chat.IsAdmin(viewer.ID) {
		return nil, http.StatusForbidden, ""
	}
	if chat.Direct {
		return nil, http.StatusUnprocessableEntity, RefusedDirect
	}
	return chat, 0, ""
}

// failed answers a status, with its refusal when there is one.
func failed(c echo.Context, status int, refused string) error {
	if refused != "" {
		return refuse(c, status, refused)
	}
	return c.NoContent(status)
}

// reread answers a chat as the viewer sees it, read again.
func (h *ChatHandler) reread(c echo.Context, id int64) error {
	ctx := c.Request().Context()
	viewer := getViewer(c)
	chat, err := h.Chats.Read(ctx, id)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	list := []*entities.Chat{chat}
	return c.JSON(http.StatusOK, h.response(ctx, chat, viewer, h.people(list, viewer)))
}

// Edit names a chat, or takes its name away.
func (h *ChatHandler) Edit(c echo.Context) error {
	req := &ChatEditRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	chat, status, refused := h.administered(c, req.ID)
	if status != 0 {
		return failed(c, status, refused)
	}
	name, ok := chatName(*req.Name)
	if !ok {
		return refuse(c, http.StatusUnprocessableEntity, RefusedName)
	}
	if err := h.Chats.Rename(c.Request().Context(), chat.ID, name); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return h.reread(c, chat.ID)
}

// FollowersAdd adds people here to a chat, each in it or asked by their
// own choice of who may message them, as when a chat begins; and accepts
// those asking to join by its invite link.
func (h *ChatHandler) FollowersAdd(c echo.Context) error {
	viewer := getViewer(c)
	req := &FollowersAddRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	chat, status, refused := h.administered(c, req.ID)
	if status != 0 {
		return failed(c, status, refused)
	}
	ctx := c.Request().Context()

	// Those asking are accepted; those in it or asked already are left as
	// they are; the rest are added.
	asking := []int64{}
	added := []int64{}
	seen := map[int64]bool{viewer.ID: true}
	for _, id := range req.People {
		if seen[id] {
			continue
		}
		seen[id] = true
		f := chat.Follower(id)
		switch {
		case f != nil && f.State == constants.StateAsking:
			asking = append(asking, id)
		case f != nil && constants.Present(f.State):
		default:
			added = append(added, id)
		}
	}
	if chat.Present()+len(added) > constants.MaxPeople {
		return refuse(c, http.StatusUnprocessableEntity, RefusedFull)
	}

	states := map[int64]string{}
	if len(added) > 0 {
		if h.limited(constants.RateLimitChats, viewer, ratelimit.Limit{
			Max: constants.ChatsPerHour, Window: constants.ChatsWindow}) {
			return c.NoContent(http.StatusTooManyRequests)
		}
		var refusal string
		var status int
		states, status, refusal = h.admit(ctx, added, viewer)
		if status != 0 {
			return failed(c, status, refusal)
		}
	}

	for _, id := range asking {
		if err := h.Chats.EditState(ctx, chat.ID, id, constants.StateAccepted); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}
	for _, id := range added {
		if err := h.Chats.Put(ctx, chat.ID, id, states[id]); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}
	return h.reread(c, chat.ID)
}

// admit is where each person would stand, asked by the viewer: in it or
// asked, by their own choice of who may message them. People who are not
// people here refuse the whole, as does anybody who takes no messages
// from the viewer, or a block either way.
func (h *ChatHandler) admit(ctx context.Context, people []int64, viewer *an_entities.Viewer) (map[int64]string, int, string) {
	nodes, err := h.Srv.ActorsGRPC.BatchRead(&libs_services.ActorGRPCBatchReadRequest{IDs: people}, viewer)
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError, ""
	}
	found := map[int64]bool{}
	for _, node := range nodes {
		if node.IsPerson() && !node.IsRemote() {
			found[node.ID] = true
		}
	}
	for _, id := range people {
		if !found[id] {
			return nil, http.StatusUnprocessableEntity, RefusedPeople
		}
	}
	allows, err := h.Settings.Allows(ctx, people)
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError, ""
	}
	states := map[int64]string{}
	for _, id := range people {
		between := BetweenOf(h.relation(id, viewer.ID), h.relation(viewer.ID, id))
		state, ok := Admit(allows[id], between)
		if !ok {
			return nil, http.StatusForbidden, RefusedCannotMessage
		}
		states[id] = state
	}
	return states, 0, ""
}

// FollowerRemove takes somebody out of a chat, or turns down somebody
// asking to join it. Nothing more of it reaches them; they are not told.
func (h *ChatHandler) FollowerRemove(c echo.Context) error {
	viewer := getViewer(c)
	req := &FollowerRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	chat, status, refused := h.administered(c, req.ID)
	if status != 0 {
		return failed(c, status, refused)
	}
	if req.PersonID == viewer.ID {
		// One leaves a chat; one is not taken out of it.
		return c.NoContent(http.StatusConflict)
	}
	f := chat.Follower(req.PersonID)
	if f == nil || !constants.Present(f.State) {
		return c.NoContent(http.StatusNotFound)
	}
	ctx := c.Request().Context()
	if err := h.Chats.EditState(ctx, chat.ID, f.PersonID, constants.StateRemoved); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if err := h.Chats.EditRole(ctx, chat.ID, f.PersonID, constants.RoleFollower); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	go h.tell(event.EventChatLeft, chat, f.PersonID)
	return c.NoContent(http.StatusNoContent)
}

// FollowerRole makes somebody in a chat an admin, or a follower again. A
// chat keeps at least one admin.
func (h *ChatHandler) FollowerRole(c echo.Context) error {
	req := &RoleRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	chat, status, refused := h.administered(c, req.ID)
	if status != 0 {
		return failed(c, status, refused)
	}
	f := chat.Follower(req.PersonID)
	if f == nil || f.State != constants.StateAccepted {
		return c.NoContent(http.StatusNotFound)
	}
	if req.Role == constants.RoleFollower && f.Role == constants.RoleAdmin {
		admins := 0
		for _, other := range chat.Followers {
			if other.Role == constants.RoleAdmin && other.State == constants.StateAccepted {
				admins++
			}
		}
		if admins <= 1 {
			return c.NoContent(http.StatusConflict)
		}
	}
	if err := h.Chats.EditRole(c.Request().Context(), chat.ID, f.PersonID, req.Role); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return h.reread(c, chat.ID)
}

// InviteAdd makes a chat's invite link, in place of the one it had.
func (h *ChatHandler) InviteAdd(c echo.Context) error {
	viewer := getViewer(c)
	req := &ChatRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	chat, status, refused := h.administered(c, req.ID)
	if status != 0 {
		return failed(c, status, refused)
	}
	code, err := inviteCode()
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if err := h.Chats.EditInvite(c.Request().Context(), chat.ID, code, viewer.ID); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusCreated, InviteResponse{Code: code, ChatID: chat.ID, Name: chat.Name, Followers: accepted(chat)})
}

// InviteDelete ends a chat's invite link.
func (h *ChatHandler) InviteDelete(c echo.Context) error {
	req := &ChatRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	chat, status, refused := h.administered(c, req.ID)
	if status != 0 {
		return failed(c, status, refused)
	}
	if err := h.Chats.EditInvite(c.Request().Context(), chat.ID, "", 0); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.NoContent(http.StatusNoContent)
}

// invited is the chat an invite link opens, for the viewer; nil when there
// is none, or when the viewer and the admin who made the link block each
// other, which is not said.
func (h *ChatHandler) invited(c echo.Context, code string) (*entities.Chat, error) {
	viewer := getViewer(c)
	chat, err := h.Chats.ByInvite(c.Request().Context(), code)
	if err != nil || chat == nil {
		return nil, err
	}
	between := BetweenOf(h.relation(chat.InviteBy, viewer.ID), h.relation(viewer.ID, chat.InviteBy))
	if between.Blocked {
		return nil, nil
	}
	return chat, nil
}

// InviteRead is what an invite link shows whoever opens it: the chat's
// name, if any, and how many are in it, never who; and where they stand.
func (h *ChatHandler) InviteRead(c echo.Context) error {
	viewer := getViewer(c)
	req := &InviteRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	chat, err := h.invited(c, req.Code)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if chat == nil {
		return c.NoContent(http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, inviteSeen(chat, viewer.ID))
}

// InviteJoin asks to join the chat an invite link opens: an admin accepts
// them, or not. Somebody asked to be in it already is in it from now.
func (h *ChatHandler) InviteJoin(c echo.Context) error {
	viewer := getViewer(c)
	req := &InviteRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	chat, err := h.invited(c, req.Code)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if chat == nil {
		return c.NoContent(http.StatusNotFound)
	}
	ctx := c.Request().Context()
	f := chat.Follower(viewer.ID)
	switch {
	case f != nil && (f.State == constants.StateAccepted || f.State == constants.StateAsking):
		return c.JSON(http.StatusOK, inviteSeen(chat, viewer.ID))
	case f != nil && f.State == constants.StateRequest:
		if err := h.Chats.EditState(ctx, chat.ID, viewer.ID, constants.StateAccepted); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	default:
		if chat.Present() >= constants.MaxPeople {
			return refuse(c, http.StatusUnprocessableEntity, RefusedFull)
		}
		if h.limited(constants.RateLimitChats, viewer, ratelimit.Limit{
			Max: constants.ChatsPerHour, Window: constants.ChatsWindow}) {
			return c.NoContent(http.StatusTooManyRequests)
		}
		if err := h.Chats.Put(ctx, chat.ID, viewer.ID, constants.StateAsking); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}
	chat, err = h.Chats.Read(ctx, chat.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, inviteSeen(chat, viewer.ID))
}

// inviteSeen is a chat as its invite link shows it to somebody: its id only
// once they are in it.
func inviteSeen(chat *entities.Chat, personID int64) InviteResponse {
	r := InviteResponse{Name: chat.Name, Followers: accepted(chat)}
	if f := chat.Follower(personID); f != nil && (f.State == constants.StateAccepted || f.State == constants.StateAsking) {
		r.State = f.State
		if f.State == constants.StateAccepted {
			r.ChatID = chat.ID
		}
	}
	return r
}

// accepted is how many are in a chat.
func accepted(chat *entities.Chat) int {
	n := 0
	for _, f := range chat.Followers {
		if f.State == constants.StateAccepted {
			n++
		}
	}
	return n
}

// inviteCode is a new invite link's code: 96 random bits, 16 characters
// that go in an address as they are.
func inviteCode() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
