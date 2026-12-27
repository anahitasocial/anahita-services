package handlers

import (
	"log"
	"net/http"

	an_entities "anahita-libs/data/entities"
	"anahita-libs/event"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/ratelimit"
	"anahita-libs/responses"
	"message/constants"
	"message/data/entities"
	"message/seal"

	"github.com/labstack/echo/v4"
)

type ChatHandler struct {
	*Env
}

// Browse is a page of the viewer's chats, or of the requests
// waiting for them, newest message first.
func (h *ChatHandler) Browse(c echo.Context) error {
	viewer := getViewer(c)
	req := &ChatsBrowseRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	state := req.State
	if state == "" {
		state = constants.StateAccepted
	}
	limit := req.Limit
	if limit == 0 {
		limit = constants.PageSize
	}

	ctx := c.Request().Context()
	if req.With != 0 {
		return h.browseWith(c, viewer, req.With)
	}
	list, err := h.Chats.Browse(ctx, viewer.ID, state, limit, req.Start)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	total, err := h.Chats.Count(ctx, viewer.ID, state)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	people := h.people(list, viewer)
	data := make([]*ChatResponse, 0, len(list))
	for _, chat := range list {
		data = append(data, h.response(ctx, chat, viewer, people))
	}
	return c.JSON(http.StatusOK, responses.List[*ChatResponse]{
		Data:       data,
		Pagination: responses.Pagination{Offset: req.Start, Limit: limit, Total: total},
	})
}

// browseWith is the viewer's chat of two with one person, as a list of
// none or one: the chat Add would write in. With somebody on Bluesky it is
// their chat on Bluesky, kept here, for nobody there is in any other.
func (h *ChatHandler) browseWith(c echo.Context, viewer *an_entities.Viewer, personID int64) error {
	ctx := c.Request().Context()
	list := []*entities.Chat{}
	chat, err := h.Chats.Direct(ctx, constants.NetworkActivityPub, viewer.ID, personID)
	if err == nil && chat == nil {
		chat, err = h.Chats.Direct(ctx, constants.NetworkATProto, viewer.ID, personID)
	}
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if chat != nil {
		list = append(list, chat)
	}
	people := h.people(list, viewer)
	data := make([]*ChatResponse, 0, len(list))
	for _, one := range list {
		data = append(data, h.response(ctx, one, viewer, people))
	}
	return c.JSON(http.StatusOK, responses.List[*ChatResponse]{
		Data:       data,
		Pagination: responses.Pagination{Limit: 1, Total: uint64(len(data))},
	})
}

// Read is one chat the viewer is in, or is asked to be.
func (h *ChatHandler) Read(c echo.Context) error {
	viewer := getViewer(c)
	req := &ChatRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	chat, _, status := h.ours(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	list := []*entities.Chat{chat}
	return c.JSON(http.StatusOK, h.response(ctx, chat, viewer, h.people(list, viewer)))
}

// Add begins a chat with people here, with its first message. With one
// person it is a chat of two, and when there is one already between them
// it writes in it; with more it is a new chat, which may have a name.
// Whoever begins it is its first admin. Each is in it or asked, by their
// own choice of who may message them; a block either way, or one who
// takes no messages, refuses the whole.
func (h *ChatHandler) Add(c echo.Context) error {
	viewer := getViewer(c)
	req := &ChatAddRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()

	people := []int64{}
	seen := map[int64]bool{viewer.ID: true}
	for _, id := range req.People {
		if !seen[id] {
			seen[id] = true
			people = append(people, id)
		}
	}
	if len(people) == 0 || len(people)+1 > constants.MaxPeople {
		return c.NoContent(http.StatusBadRequest)
	}

	direct := len(people) == 1
	name, ok := chatName(req.Name)
	if !ok || (direct && name != "") {
		return refuse(c, http.StatusUnprocessableEntity, RefusedName)
	}

	// A photo is added to a chat there is: none in its first message.
	if len(req.Photos) > 0 {
		return refuse(c, http.StatusUnprocessableEntity, RefusedPhotos)
	}
	body, refused := h.body(req.MessageFields, viewer)
	if refused != "" {
		return refuse(c, http.StatusUnprocessableEntity, refused)
	}

	// Where each would stand: people here by their own choice, people on
	// other servers in it, if everybody here takes part in the fediverse.
	states, remote, bluesky, status, refusal := h.place(ctx, people, []int64{viewer.ID}, viewer)
	if status != 0 {
		return failed(c, status, refusal)
	}
	if bluesky != 0 {
		return h.beginBluesky(c, bluesky, body, states, viewer)
	}

	// Written in the chat of two there is between them, even one the
	// viewer left: there is only ever one, with its history.
	if direct {
		existing, err := h.Chats.Direct(ctx, constants.NetworkActivityPub, viewer.ID, people[0])
		if err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
		if existing != nil {
			return h.writeIn(c, existing, body, states, viewer)
		}
	}

	// Counted: each new chat may put a request before somebody.
	if h.limited(constants.RateLimitChats, viewer, ratelimit.Limit{
		Max: constants.ChatsPerHour, Window: constants.ChatsWindow}) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	sealedKey, version, key, err := h.Keys.New()
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	chat := &entities.Chat{
		Network:    constants.NetworkActivityPub,
		Direct:     direct,
		Name:       name,
		SealedKey:  sealedKey,
		KeyVersion: version,
		StartedBy:  viewer.ID,
		Followers:  []*entities.Follower{{PersonID: viewer.ID, Role: constants.RoleAdmin, State: constants.StateAccepted}},
	}
	for _, id := range people {
		chat.Followers = append(chat.Followers, &entities.Follower{
			PersonID: id, Role: constants.RoleFollower, State: states[id], Remote: remote[id]})
	}

	// The first message is sealed once the chat has its id, which
	// it is bound to; both are added in one go.
	id, messageID, err := h.Chats.Add(ctx, chat, func(id int64) (*entities.Message, error) {
		sealed, err := seal.Seal(key, id, viewer.ID, body)
		if err != nil {
			return nil, err
		}
		return &entities.Message{AuthorID: viewer.ID, Seal: constants.SealChat, Body: sealed}, nil
	})
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.Keys.Refollower(id, key)
	_ = h.Chats.MarkRead(ctx, id, viewer.ID, messageID)

	chat, err = h.Chats.Read(ctx, id)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.sent(event.EventChatSent, chat, messageID, viewer.ID)
	list := []*entities.Chat{chat}
	return c.JSON(http.StatusCreated, h.response(ctx, chat, viewer, h.people(list, viewer)))
}

// writeIn writes in the chat of two there is already between the viewer
// and somebody. The viewer is in it from now, whatever they declined;
// the other, if they left it, is asked again, or in it, by their choice;
// if they declined it, they stay out.
func (h *ChatHandler) writeIn(c echo.Context, chat *entities.Chat, body entities.Body,
	states map[int64]string, viewer *an_entities.Viewer) error {
	ctx := c.Request().Context()
	if h.limited(constants.RateLimitMessages, viewer, ratelimit.Limit{
		Max: constants.MessagesPerMinute, Window: constants.MessagesWindow}) {
		return c.NoContent(http.StatusTooManyRequests)
	}
	if me := chat.Follower(viewer.ID); me.State != constants.StateAccepted {
		if err := h.Chats.EditState(ctx, chat.ID, viewer.ID, constants.StateAccepted); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}
	if chat.Direct {
		for _, m := range chat.Followers {
			if m.PersonID != viewer.ID && m.State == constants.StateLeft {
				if err := h.Chats.EditState(ctx, chat.ID, m.PersonID, states[m.PersonID]); err != nil {
					log.Println(err)
					return c.NoContent(http.StatusInternalServerError)
				}
			}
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
	messageID, err := h.Chats.AddMessage(ctx, m)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if onBluesky(chat) {
		m.ID = messageID
		if status, refused := h.toBluesky(ctx, chat, m, body, ""); status != 0 {
			if err := h.Chats.DeleteMessage(ctx, m); err != nil {
				log.Printf("message: taking back %d, not sent: %v", m.ID, err)
			}
			return refuse(c, status, refused)
		}
	}
	_ = h.Chats.MarkRead(ctx, chat.ID, viewer.ID, messageID)

	chat, err = h.Chats.Read(ctx, chat.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.sent(event.EventChatSent, chat, messageID, viewer.ID)
	list := []*entities.Chat{chat}
	return c.JSON(http.StatusOK, h.response(ctx, chat, viewer, h.people(list, viewer)))
}
