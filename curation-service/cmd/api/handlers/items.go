package handlers

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	libs "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/event"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/permissions"
	"anahita-libs/ratelimit"
	"anahita-libs/requests"
	"anahita-libs/responses"
	"curation/constants"

	"github.com/labstack/echo/v4"
)

// A collection's items are citation edges from it to each post
// (edge.medium.citation.v1), its place in the edge's ordering: so a post
// in a collection lists it under Cited by, as it lists an article that
// shows it, and its citation count goes up by one for whoever put it in.

// Why an item is refused, as a client can tell apart.
const (
	// A reply, a collection, or the collection itself.
	ErrItemNotAllowed = "item_not_allowed"
	// It holds MaxItems already.
	ErrCollectionFull = "collection_full"
	// The new order does not name exactly the posts it holds.
	ErrOrderMismatch = "order_mismatch"
)

// ItemsRequest is a page of a collection's items.
type ItemsRequest struct {
	// The collection's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// How many to pass over.
	Offset uint64 `query:"start"`
	// The most to send: up to 100.
	Limit uint64 `query:"limit" validate:"omitempty,max=100"`
	// What each post carries beyond what it always does: `tags`, its
	// hashtags, locations and mentions, to narrow the collection by.
	Include string `query:"include" validate:"omitempty,oneof=tags"`
}

// ItemRequest names a post in a collection.
type ItemRequest struct {
	// The collection's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// The post's id.
	PostID int64 `param:"post_id" validate:"required,numeric"`
}

// OrderRequest is a collection's items in a new order.
type OrderRequest struct {
	// The collection's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// Every post it holds, each once, in the order they are to be in.
	Order []int64 `json:"order" validate:"required,max=100,dive,gt=0"`
}

// itemLimit is how many posts one person puts in, an hour.
var itemLimit = ratelimit.Limit{Max: constants.ItemsPerHour, Window: time.Hour}

// HoldersRequest asks which of a profile's collections hold a post.
type HoldersRequest struct {
	// The post's id.
	PostID int64 `param:"post_id" validate:"required,numeric"`
	// Whose collections: the viewer's when not given.
	OwnerID int64 `query:"owner_id" validate:"omitempty,numeric"`
}

// HoldersResponse is the ids of the collections that hold it.
type HoldersResponse struct {
	Data []int64 `json:"data"`
}

// Items lists the posts in a collection, in its order, as the viewer may
// see each: a post they could not see anyway is left out, and the total
// is of the ones they can.
func (h *collectionHandler) Items(c echo.Context) error {
	var (
		req    = &ItemsRequest{Limit: libs.RequestLimitDefault}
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
	req.Limit = requests.PageSize(req.Limit)
	resp.Pagination.Limit = req.Limit
	resp.Pagination.Offset = req.Offset

	// Which, in order, through the gate every list of posts goes through.
	found, total, err := h.Srv.GraphGRPC.BrowseNeighbours(&services.GrapBrowseNeighboursRequest{
		NodeId:      collection.ID,
		EdgeTypes:   []string{libs.EdgeMediumCitationType},
		Direction:   libs.GraphQueryDirectionOutbound,
		Ordering:    libs.OrderingArranged,
		Offset:      req.Offset,
		Limit:       req.Limit,
		Viewer:      viewer,
		AccessCheck: true,
	})
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	resp.Pagination.Total = total
	if len(found) == 0 {
		return c.JSON(http.StatusOK, resp)
	}

	// Then each whole, as a list of posts has it, kept in that order.
	ids := make([]int64, 0, len(found))
	for _, node := range found {
		ids = append(ids, node.ID)
	}
	batchRead := h.Srv.MediaGRPC.BatchRead
	if req.Include == "tags" {
		batchRead = h.Srv.MediaGRPC.BatchReadWithTags
	}
	read, err := batchRead(ids, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	items := inOrder(ids, read)

	batchPresignPaths(h.Env, items)
	an_handlers.SetListPostFlags(c, h.Srv.ActorsGRPC, h.Srv.SocialgraphGRPC, items, viewer)
	resp.Data = (&responses.MediumNodeResponse{}).MapMediumNodeItems(items)
	return c.JSON(http.StatusOK, resp)
}

// inOrder is the posts read whole, in the order of the ids: BatchRead
// answers in its own. One it did not answer for is left out.
func inOrder(ids []int64, read []*entities.AnahitaNode) []*entities.AnahitaNode {
	byID := map[int64]*entities.AnahitaNode{}
	for _, node := range read {
		if node != nil {
			byID[node.ID] = node
		}
	}
	items := make([]*entities.AnahitaNode, 0, len(ids))
	for _, id := range ids {
		if node, ok := byID[id]; ok {
			items = append(items, node)
		}
	}
	return items
}

// PutItem puts a post at the end of a collection. Anybody who may change
// the collection may put in any post they can see, as anybody may cite
// one in an article; a post in it already stays where it is.
func (h *collectionHandler) PutItem(c echo.Context) error {
	var (
		req    = &ItemRequest{}
		viewer = getViewer(c)
	)
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	// Counted before anything is read, so every attempt costs one.
	if h.Limiter != nil && ratelimit.Exceeded(h.Limiter, constants.RateLimitScopeItems,
		strconv.FormatInt(viewer.ID, 10), itemLimit) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	collection, status := h.readCollection(req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	if !h.mayPutIn(collection, viewer) {
		return c.NoContent(http.StatusForbidden)
	}

	post, err := h.Srv.MediaGRPC.Read(req.PostID, viewer)
	if err != nil || post == nil || !permissions.CanReadByID(h.Srv.GraphNodeGRPC, req.PostID, viewer) {
		if err != nil {
			log.Println(err)
		}
		return c.NoContent(http.StatusNotFound)
	}
	if post.ID == collection.ID || post.Type == constants.NodeMediumCollectionType || post.RootID > 0 {
		return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{
			Error:       ErrItemNotAllowed,
			Description: "a collection holds posts, not replies and not other collections",
		})
	}

	held, err := h.items(collection.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	last := int32(0)
	for _, edge := range held {
		if edge.NodeBID == post.ID {
			return c.NoContent(http.StatusOK)
		}
		if edge.Ordering > last {
			last = edge.Ordering
		}
	}
	if len(held) >= constants.MaxItems {
		return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{
			Error:       ErrCollectionFull,
			Description: "a collection holds at most 100 posts",
		})
	}

	if _, err := h.Srv.GraphEdgeGRPC.BatchAdd([]*entities.AnahitaEdge{{
		Type:       libs.EdgeMediumCitationType,
		NodeAID:    collection.ID,
		NodeAType:  collection.Type,
		NodeBID:    post.ID,
		NodeBType:  post.Type,
		CreatedBy:  viewer.ID,
		ModifiedBy: viewer.ID,
		Ordering:   last + 1,
	}}); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	// Its author is told, unless it was they who put it in.
	h.publishItem(event.EventFormatEdgeItemAdded, collection, post.ID, post.CreatedBy, viewer.ID, viewer)
	return c.NoContent(http.StatusOK)
}

// DeleteItem takes a post out of a collection: for whoever may change the
// collection, and for the post's author, who is not asked before their
// post is put in one and may always take it out.
func (h *collectionHandler) DeleteItem(c echo.Context) error {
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

	held, err := h.items(collection.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	going := []int64{}
	putInBy := int64(0)
	for _, edge := range held {
		if edge.NodeBID == req.PostID {
			going = append(going, edge.ID)
			putInBy = edge.CreatedBy
		}
	}
	if len(going) == 0 {
		return c.NoContent(http.StatusNotFound)
	}

	if !h.mayChange(collection, viewer) && !h.wrote(req.PostID, viewer) {
		return c.NoContent(http.StatusForbidden)
	}

	if err := h.Srv.GraphEdgeGRPC.BatchDelete(going); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	// The news of it being put in goes, whoever takes it out: the
	// subject is who put it in.
	h.publishItem(event.EventFormatEdgeItemDeleted, collection, req.PostID, 0, putInBy, viewer)
	return c.NoContent(http.StatusOK)
}

// publishItem tells the other services of a post put in a collection or
// taken out: notification-service tells its author (collection_item_add)
// and takes it back. by is whoever put it in.
func (h *collectionHandler) publishItem(format string, collection *entities.AnahitaNode, postID, authorID, by int64, viewer *entities.Viewer) {
	if h.Publisher == nil || by == 0 {
		return
	}
	name := fmt.Sprintf(format, "curation")
	payload := &event.EventPayload{
		Name:             name,
		SourceService:    constants.CurationService,
		OwnerID:          authorID,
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

// EditOrder puts a collection's items in a new order, all of them at once.
func (h *collectionHandler) EditOrder(c echo.Context) error {
	var (
		req    = &OrderRequest{}
		viewer = getViewer(c)
	)
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	collection, status := h.editableCollection(req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}

	held, err := h.items(collection.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	edgeOf := map[int64]*entities.AnahitaEdge{}
	for _, edge := range held {
		edgeOf[edge.NodeBID] = edge
	}
	mismatch := len(req.Order) != len(edgeOf)
	seen := map[int64]bool{}
	for _, id := range req.Order {
		if _, ok := edgeOf[id]; !ok || seen[id] {
			mismatch = true
		}
		seen[id] = true
	}
	if mismatch {
		return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{
			Error:       ErrOrderMismatch,
			Description: "the order names each post the collection holds, once",
		})
	}

	edges := make([]*entities.AnahitaEdge, 0, len(req.Order))
	for i, id := range req.Order {
		edge := edgeOf[id]
		edge.Ordering = int32(i + 1)
		edge.ModifiedBy = viewer.ID
		edges = append(edges, edge)
	}
	if _, err := h.Srv.GraphEdgeGRPC.BatchEdit(edges); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.NoContent(http.StatusOK)
}

// items are the edges to every post in a collection, whoever may see them.
func (h *collectionHandler) items(collectionID int64) ([]*entities.AnahitaEdge, error) {
	return h.Srv.GraphEdgeGRPC.BatchReadByFilters(&services.GraphEdgeBatchReadByFiltersRequest{
		NodeAID: collectionID,
		Types:   []string{libs.EdgeMediumCitationType},
	})
}

// mayChange says whether the viewer may change a collection.
func (h *collectionHandler) mayChange(collection *entities.AnahitaNode, viewer *entities.Viewer) bool {
	mediumAccessCtx, err := h.getMediumAccessContext(collection, viewer)
	if err != nil {
		log.Println(err)
		return false
	}
	ok, _ := h.Perms.Media.CanEdit(mediumAccessCtx)
	return ok
}

// mayPutIn says whether the viewer may put posts in a collection: whoever
// may change it, and on a group whoever the group lets post collections
// there, its followers when its setting says so (the user, 2026-12-07).
// They put posts in, and no more: taking out and ordering stay with whoever
// may change it. Not on a person's profile, whose setting is for posting
// there, nor an event's, whose collections are its hosts'.
func (h *collectionHandler) mayPutIn(collection *entities.AnahitaNode, viewer *entities.Viewer) bool {
	if h.mayChange(collection, viewer) {
		return true
	}
	if collection.OwnerType != libs.NodeActorGroupEntityType || !viewer.HasScope(libs.OAuthScopeMediaWrite) {
		return false
	}
	group, err := h.Srv.ActorsGRPC.Read(collection.OwnerID, viewer)
	if err != nil || group == nil || group.Type != libs.NodeActorGroupEntityType {
		return false
	}
	relations, err := h.Srv.SocialgraphGRPC.Browse([]int64{group.ID}, viewer.ID)
	if err != nil {
		log.Println(err)
		return false
	}
	ok, _ := permissions.CanPostTo(viewer, group, relations[group.ID], constants.CurationService, "collection")
	return ok
}

// wrote says whether the viewer wrote a post.
func (h *collectionHandler) wrote(postID int64, viewer *entities.Viewer) bool {
	if viewer == nil || viewer.ID <= 0 {
		return false
	}
	post, err := h.Srv.MediaGRPC.Read(postID, viewer)
	return err == nil && post != nil && post.CreatedBy == viewer.ID
}

// Holders names which of a profile's collections hold a post, of the ones
// the viewer may see: what Add to collection ticks, beside the list of
// them from Browse.
func (h *collectionHandler) Holders(c echo.Context) error {
	var (
		req    = &HoldersRequest{}
		viewer = getViewer(c)
	)
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	owner := req.OwnerID
	if owner == 0 {
		owner = viewer.ID
	}
	resp := &HoldersResponse{Data: []int64{}}

	// Every collection citing it, then those of the owner the viewer may
	// see. A post is in few collections; a limit on reading them would
	// leave some out.
	edges, err := h.Srv.GraphEdgeGRPC.BatchReadByFilters(&services.GraphEdgeBatchReadByFiltersRequest{
		NodeBID:   req.PostID,
		NodeAType: constants.NodeMediumCollectionType,
		Types:     []string{libs.EdgeMediumCitationType},
	})
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	ids := []int64{}
	for _, edge := range edges {
		ids = append(ids, edge.NodeAID)
	}
	if len(ids) == 0 {
		return c.JSON(http.StatusOK, resp)
	}
	nodes, err := h.Srv.MediaGRPC.BatchRead(ids, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	for _, node := range nodes {
		if node != nil && node.OwnerID == owner && node.Type == constants.NodeMediumCollectionType {
			resp.Data = append(resp.Data, node.ID)
		}
	}
	return c.JSON(http.StatusOK, resp)
}
