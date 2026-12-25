package handlers

import (
	"log"
	"net/http"

	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/ratelimit"
	"anahita-libs/responses"
	"message/constants"
	"message/data/entities"
	"message/seal"

	"github.com/labstack/echo/v4"
)

type ConversationHandler struct {
	*Env
}

// Browse is a page of the viewer's conversations, or of the requests
// waiting for them, newest message first.
func (h *ConversationHandler) Browse(c echo.Context) error {
	viewer := getViewer(c)
	req := &ConversationsBrowseRequest{}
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
	list, err := h.Conversations.Browse(ctx, viewer.ID, state, limit, req.Start)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	total, err := h.Conversations.Count(ctx, viewer.ID, state)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	people := h.people(list, viewer)
	data := make([]*ConversationResponse, 0, len(list))
	for _, conversation := range list {
		data = append(data, h.response(ctx, conversation, viewer, people))
	}
	return c.JSON(http.StatusOK, responses.List[*ConversationResponse]{
		Data:       data,
		Pagination: responses.Pagination{Offset: req.Start, Limit: limit, Total: total},
	})
}

// Read is one conversation the viewer is in, or is asked to be.
func (h *ConversationHandler) Read(c echo.Context) error {
	viewer := getViewer(c)
	req := &ConversationRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	conversation, _, status := h.conversation(ctx, req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	list := []*entities.Conversation{conversation}
	return c.JSON(http.StatusOK, h.response(ctx, conversation, viewer, h.people(list, viewer)))
}

// Add begins a conversation with people here, with its first message; or,
// when there is one already with exactly these people, writes in it. Each
// is in it or asked, by their own choice of who may message them; a block
// either way, or one who takes no messages, refuses the whole.
func (h *ConversationHandler) Add(c echo.Context) error {
	viewer := getViewer(c)
	req := &ConversationAddRequest{}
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

	body, refused := h.body(req.MessageFields, viewer)
	if refused != "" {
		return refuse(c, http.StatusUnprocessableEntity, refused)
	}

	// People here, each a person.
	nodes, err := h.Srv.ActorsGRPC.BatchRead(&libs_services.ActorGRPCBatchReadRequest{IDs: people}, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	found := map[int64]*an_entities.AnahitaNode{}
	for _, node := range nodes {
		if node.IsPerson() && !node.IsRemote() {
			found[node.ID] = node
		}
	}
	for _, id := range people {
		if found[id] == nil {
			return refuse(c, http.StatusUnprocessableEntity, RefusedPeople)
		}
	}

	// Where each would stand.
	allows, err := h.Settings.Allows(ctx, people)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	states := map[int64]string{}
	for _, id := range people {
		between := BetweenOf(h.relation(id, viewer.ID), h.relation(viewer.ID, id))
		state, ok := Admit(allows[id], between)
		if !ok {
			return refuse(c, http.StatusForbidden, RefusedCannotMessage)
		}
		states[id] = state
	}

	// Written in the conversation there is with exactly these people,
	// unless the viewer left it: then a new one.
	everybody := append([]int64{viewer.ID}, people...)
	existing, err := h.Conversations.Exact(ctx, constants.NetworkActivityPub, everybody)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if existing != nil {
		if me := existing.Member(viewer.ID); me != nil && me.State != constants.StateLeft {
			return h.writeIn(c, existing, body, states, viewer)
		}
	}

	// Counted: each new conversation may put a request before somebody.
	if h.limited(constants.RateLimitConversations, viewer, ratelimit.Limit{
		Max: constants.ConversationsPerHour, Window: constants.ConversationsWindow}) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	sealedKey, version, key, err := h.Keys.New()
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	conversation := &entities.Conversation{
		Network:    constants.NetworkActivityPub,
		SealedKey:  sealedKey,
		KeyVersion: version,
		StartedBy:  viewer.ID,
		Members:    []*entities.Member{{PersonID: viewer.ID, State: constants.StateAccepted}},
	}
	for _, id := range people {
		conversation.Members = append(conversation.Members, &entities.Member{PersonID: id, State: states[id]})
	}

	// The first message is sealed once the conversation has its id, which
	// it is bound to; both are added in one go.
	id, messageID, err := h.Conversations.Add(ctx, conversation, func(id int64) (*entities.Message, error) {
		sealed, err := seal.Seal(key, id, viewer.ID, body)
		if err != nil {
			return nil, err
		}
		return &entities.Message{AuthorID: viewer.ID, Seal: constants.SealConversation, Body: sealed}, nil
	})
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.Keys.Remember(id, key)
	_ = h.Conversations.MarkRead(ctx, id, viewer.ID, messageID)

	conversation, err = h.Conversations.Read(ctx, id)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	list := []*entities.Conversation{conversation}
	return c.JSON(http.StatusCreated, h.response(ctx, conversation, viewer, h.people(list, viewer)))
}

// writeIn writes in a conversation there is already with exactly these
// people. The viewer is in it from now, whatever they declined; somebody
// who left a conversation of two is asked again, or in it, by their
// choice; one who declined it stays out.
func (h *ConversationHandler) writeIn(c echo.Context, conversation *entities.Conversation, body entities.Body,
	states map[int64]string, viewer *an_entities.Viewer) error {
	ctx := c.Request().Context()
	if h.limited(constants.RateLimitMessages, viewer, ratelimit.Limit{
		Max: constants.MessagesPerMinute, Window: constants.MessagesWindow}) {
		return c.NoContent(http.StatusTooManyRequests)
	}
	if me := conversation.Member(viewer.ID); me.State != constants.StateAccepted {
		if err := h.Conversations.SetState(ctx, conversation.ID, viewer.ID, constants.StateAccepted); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}
	if len(conversation.Members) == 2 {
		for _, m := range conversation.Members {
			if m.PersonID != viewer.ID && m.State == constants.StateLeft {
				if err := h.Conversations.SetState(ctx, conversation.ID, m.PersonID, states[m.PersonID]); err != nil {
					log.Println(err)
					return c.NoContent(http.StatusInternalServerError)
				}
			}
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
	messageID, err := h.Conversations.AddMessage(ctx, m)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	_ = h.Conversations.MarkRead(ctx, conversation.ID, viewer.ID, messageID)

	conversation, err = h.Conversations.Read(ctx, conversation.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	list := []*entities.Conversation{conversation}
	return c.JSON(http.StatusOK, h.response(ctx, conversation, viewer, h.people(list, viewer)))
}
