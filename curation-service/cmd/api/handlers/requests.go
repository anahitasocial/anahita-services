package handlers

import (
	"fmt"
	"log"
	"net/http"

	libs "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/event"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/permissions"
	"anahita-libs/responses"
	"anahita-libs/timelines"
	"curation/constants"

	"github.com/labstack/echo/v4"
)

// A post somebody asked to put in a collection that is not theirs waits
// for approval (roadmap row 66, decision 60): an item-request edge from the
// collection to the post, its meta in a timeline the date and caption
// asked for, made by whoever asked. It is in no list of the collection's
// posts and counts as no citation. Whoever may change the collection
// approves it, and it becomes an item put in by whoever asked, or declines
// it; whoever asked may withdraw it. Each goes with the notification that
// told of it.

// Why a request is refused, as a client can tell apart.
const (
	// It has ItemRequestsMax waiting already.
	ErrRequestsFull = "requests_full"
)

// WaitingResponse says a post waits for approval.
type WaitingResponse struct {
	Waiting bool `json:"waiting"`
}

// RequestsRequest is a page of the posts waiting for a collection.
type RequestsRequest struct {
	// The collection's id.
	ID int64 `param:"id" validate:"required,numeric"`
}

// mayAsk says whether the viewer may ask to put posts in a collection they
// may not change: a published one, on a profile whose setting lets its
// followers ask, and they follow it (permissions.ItemDecision). Not one
// kept from another server, whose owner is not here to answer.
func (h *CollectionHandler) mayAsk(collection *entities.AnahitaNode, viewer *entities.Viewer) bool {
	if collection.Draft || collection.IsRemote() || !viewer.HasScope(libs.OAuthScopeMediaWrite) {
		return false
	}
	owner, err := h.Srv.ActorsGRPC.Read(collection.OwnerID, viewer)
	if err != nil || owner == nil {
		return false
	}
	relations, err := h.Srv.SocialgraphGRPC.Browse([]int64{owner.ID}, viewer.ID)
	if err != nil {
		log.Println(err)
		return false
	}
	allowed, pending := permissions.ItemDecision(viewer, owner, relations[owner.ID], h.kind.Name)
	return allowed && pending
}

// requests are the edges to every post waiting for a collection.
func (h *CollectionHandler) requests(collectionID int64) ([]*entities.AnahitaEdge, error) {
	return h.Srv.GraphEdgeGRPC.BatchReadByFilters(&services.GraphEdgeBatchReadByFiltersRequest{
		NodeAID: collectionID,
		Types:   []string{libs.EdgeMediumItemRequestType},
	})
}

// ask has a post wait for approval, with the date and caption asked for in
// a timeline: 202. A post in it already: 200, as for its owner, but its
// date and caption are not theirs to change (redating): 403. Asked for
// already: 202, as it was.
func (h *CollectionHandler) ask(c echo.Context, collection *entities.AnahitaNode, held []*entities.AnahitaEdge,
	post *entities.AnahitaNode, dated *timelines.Item, redating bool, viewer *entities.Viewer) error {
	for _, edge := range held {
		if edge.NodeBID == post.ID {
			if redating {
				return c.NoContent(http.StatusForbidden)
			}
			return c.NoContent(http.StatusOK)
		}
	}
	waiting, err := h.requests(collection.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	for _, edge := range waiting {
		if edge.NodeBID == post.ID {
			return c.JSON(http.StatusAccepted, WaitingResponse{Waiting: true})
		}
	}
	if len(waiting) >= libs.ItemRequestsMax {
		return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{
			Error:       ErrRequestsFull,
			Description: "a collection has at most 100 posts waiting for approval",
		})
	}
	if _, err := h.Srv.GraphEdgeGRPC.BatchAdd([]*entities.AnahitaEdge{{
		Type:       libs.EdgeMediumItemRequestType,
		NodeAID:    collection.ID,
		NodeAType:  collection.Type,
		NodeBID:    post.ID,
		NodeBType:  post.Type,
		Meta:       timelines.Meta(dated),
		CreatedBy:  viewer.ID,
		ModifiedBy: viewer.ID,
	}}); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.publishRequest(event.EventFormatEdgeItemRequestAdded, collection, post.ID, viewer.ID, viewer)
	return c.JSON(http.StatusAccepted, WaitingResponse{Waiting: true})
}

// Requests lists the posts waiting for a collection, the newest asked
// first: every one, to whoever may change it; their own, to anybody else.
// Each carries who asked (added_by) and, in a timeline, the date and
// caption asked for. Posts the viewer may not see are left out.
func (h *CollectionHandler) Requests(c echo.Context) error {
	var (
		req    = &RequestsRequest{}
		viewer = getViewer(c)
	)
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	collection, status := h.readCollection(req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	resp := &responses.List[*responses.MediumNodeItem]{Data: []*responses.MediumNodeItem{}}

	waiting, err := h.requests(collection.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	everyone := h.mayChange(collection, viewer)
	shown := []*entities.AnahitaEdge{}
	for i := len(waiting) - 1; i >= 0; i-- {
		if everyone || waiting[i].CreatedBy == viewer.ID {
			shown = append(shown, waiting[i])
		}
	}
	resp.Pagination.Limit = libs.ItemRequestsMax
	if len(shown) == 0 {
		return c.JSON(http.StatusOK, resp)
	}

	ids := make([]int64, 0, len(shown))
	for _, edge := range shown {
		ids = append(ids, edge.NodeBID)
	}
	visible, err := h.Srv.GraphNodeGRPC.FilterVisible(ids, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	read, err := h.Srv.MediaGRPC.BatchRead(visible, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	items := inOrder(ids, read)
	h.attachAskers(shown, items, viewer)
	resp.Pagination.Total = uint64(len(items))
	batchPresignPaths(h.Env, items)
	resp.Data = (&responses.MediumNodeResponse{}).MapMediumNodeItems(items)
	return c.JSON(http.StatusOK, resp)
}

// attachAskers gives each post waiting who asked for it, and in a timeline
// the date and caption asked for.
func (h *CollectionHandler) attachAskers(waiting []*entities.AnahitaEdge, items []*entities.AnahitaNode, viewer *entities.Viewer) {
	by := map[int64]*entities.AnahitaEdge{}
	ids := []int64{}
	seen := map[int64]bool{}
	for _, edge := range waiting {
		by[edge.NodeBID] = edge
		if !seen[edge.CreatedBy] {
			seen[edge.CreatedBy] = true
			ids = append(ids, edge.CreatedBy)
		}
	}
	people := h.people(ids, viewer)
	for _, item := range items {
		edge := by[item.ID]
		if edge == nil {
			continue
		}
		item.AddedBy = people[edge.CreatedBy]
		if h.kind.Dated {
			item.Dated = timelines.Read(edge.Meta)
		}
	}
}

// people reads profiles by their ids; one that cannot be read is left out.
func (h *CollectionHandler) people(ids []int64, viewer *entities.Viewer) map[int64]*entities.AnahitaNode {
	out := map[int64]*entities.AnahitaNode{}
	if len(ids) == 0 {
		return out
	}
	req := services.NewActorGRPCRequest().BatchRead
	req.IDs = ids
	read, err := h.Srv.ActorsGRPC.BatchRead(req, viewer)
	if err != nil {
		log.Println("reading who put posts in a collection:", err)
		return out
	}
	for _, person := range read {
		if person != nil {
			out[person.ID] = person
		}
	}
	return out
}

// waitingFor is the request edge for a post, or nil.
func (h *CollectionHandler) waitingFor(collectionID, postID int64) (*entities.AnahitaEdge, error) {
	waiting, err := h.requests(collectionID)
	if err != nil {
		return nil, err
	}
	for _, edge := range waiting {
		if edge.NodeBID == postID {
			return edge, nil
		}
	}
	return nil, nil
}

// ApproveRequest puts a post that waits in the collection, by whoever may
// change it: at the end, or in a timeline at the date asked for, an item
// put in by whoever asked, whose author is then told as of any other.
func (h *CollectionHandler) ApproveRequest(c echo.Context) error {
	var (
		req    = &ItemRequest{}
		viewer = getViewer(c)
	)
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	collection, status := h.readCollection(req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	if !h.mayChange(collection, viewer) {
		return c.NoContent(http.StatusForbidden)
	}
	request, err := h.waitingFor(collection.ID, req.PostID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if request == nil {
		return c.NoContent(http.StatusNotFound)
	}
	post, err := h.Srv.MediaGRPC.Read(req.PostID, viewer)
	if err != nil || post == nil {
		if err != nil {
			log.Println(err)
		}
		return c.NoContent(http.StatusNotFound)
	}

	held, err := h.items(collection.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	in := false
	last := int32(0)
	for _, edge := range held {
		in = in || edge.NodeBID == post.ID
		if edge.Ordering > last {
			last = edge.Ordering
		}
	}
	if !in && len(held) >= constants.MaxItems {
		return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{
			Error:       ErrCollectionFull,
			Description: "a collection holds at most 100 posts",
		})
	}

	if !in {
		meta := request.Meta
		if !h.kind.Dated {
			meta = ""
		}
		added, err := h.Srv.GraphEdgeGRPC.BatchAdd([]*entities.AnahitaEdge{{
			Type:       libs.EdgeMediumCitationType,
			NodeAID:    collection.ID,
			NodeAType:  collection.Type,
			NodeBID:    post.ID,
			NodeBType:  post.Type,
			Meta:       meta,
			CreatedBy:  request.CreatedBy,
			ModifiedBy: viewer.ID,
			Ordering:   last + 1,
		}})
		if err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
		if h.kind.Dated {
			if err := h.arrange(append(held, added...), viewer); err != nil {
				log.Println(err)
				return c.NoContent(http.StatusInternalServerError)
			}
		}
	}
	if err := h.Srv.GraphEdgeGRPC.BatchDelete([]int64{request.ID}); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.publishRequest(event.EventFormatEdgeItemRequestDeleted, collection, post.ID, request.CreatedBy, viewer)
	if !in {
		h.publishItem(event.EventFormatEdgeItemAdded, collection, post.ID, post.CreatedBy, request.CreatedBy, viewer)
	}
	return c.NoContent(http.StatusOK)
}

// DeleteRequest takes a post that waits away: declined, by whoever may
// change the collection, or withdrawn, by whoever asked.
func (h *CollectionHandler) DeleteRequest(c echo.Context) error {
	var (
		req    = &ItemRequest{}
		viewer = getViewer(c)
	)
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	collection, status := h.readCollection(req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	request, err := h.waitingFor(collection.ID, req.PostID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	// Somebody else's request is not found, as if there were none.
	if request == nil || (request.CreatedBy != viewer.ID && !h.mayChange(collection, viewer)) {
		return c.NoContent(http.StatusNotFound)
	}
	if err := h.Srv.GraphEdgeGRPC.BatchDelete([]int64{request.ID}); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	h.publishRequest(event.EventFormatEdgeItemRequestDeleted, collection, req.PostID, request.CreatedBy, viewer)
	return c.NoContent(http.StatusNoContent)
}

// publishRequest tells the other services of a post waiting for a
// collection, or of the request gone: notification-service tells whoever
// may change the collection (collection_item_request) and takes it back.
// by is whoever asked.
func (h *CollectionHandler) publishRequest(format string, collection *entities.AnahitaNode, postID, by int64, viewer *entities.Viewer) {
	if h.Publisher == nil || by == 0 {
		return
	}
	name := fmt.Sprintf(format, "curation")
	payload := &event.EventPayload{
		Name:             name,
		SourceService:    constants.CurationService,
		OwnerID:          collection.OwnerID,
		SubjectID:        by,
		ObjectID:         collection.ID,
		ObjectType:       collection.Type,
		TargetID:         postID,
		ViewerID:         viewer.ID,
		ViewerPersonType: viewer.PersonType,
	}
	go func() {
		if err := h.Publisher.Publish(payload, name); err != nil {
			log.Println("publishing", name, err)
		}
	}()
}
