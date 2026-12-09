package handlers

import (
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	libs "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/event"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/permissions"
	"anahita-libs/posts"
	"anahita-libs/ratelimit"
	"anahita-libs/requests"
	"anahita-libs/responses"
	"anahita-libs/timelines"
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

// PutItemRequest puts a post in a collection, and in a timeline gives it
// its date and caption, or changes them.
type PutItemRequest struct {
	// The collection's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// The post's id.
	PostID int64 `param:"post_id" validate:"required,numeric"`
	// In a timeline, its date, as precise as `precision` says: `1912`,
	// `1912-04`, `1912-04-15`, or `1969-07-20T20:17Z` with its zone. Left
	// out, the post's own date, to the minute, when it is put in; as it
	// was, when it is in already.
	Date string `json:"date" form:"date" validate:"omitempty,max=32"`
	// How precise the date is: `year`, `month`, `day` or `minute`.
	Precision string `json:"precision" form:"precision" validate:"omitempty,oneof=year month day minute"`
	// In a timeline, its caption: a few words or a short paragraph, at most
	// 500 letters, its lines kept; empty for none.
	// Left out, as it was.
	Caption *string `json:"caption" form:"caption" validate:"omitempty,max=4000"`
}

// ErrDateInvalid is a date that is not one of its precision, or a caption
// too long.
const ErrDateInvalid = "date_invalid"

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

// HoldersResponse is the ids of the collections that hold it, and of
// those where it waits for approval, asked for by the viewer.
type HoldersResponse struct {
	Data    []int64 `json:"data"`
	Waiting []int64 `json:"waiting"`
}

// Items lists the posts in a collection, in its order, as the viewer may
// see each: a post they could not see anyway is left out, and the total
// is of the ones they can.
func (h *CollectionHandler) Items(c echo.Context) error {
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
	// A timeline its owner reads newest first, the last first.
	direction := libs.DirAsc
	if h.kind.Dated && timelines.NewestFirst(collection.Meta) {
		direction = libs.DirDesc
	}
	found, total, err := h.Srv.GraphGRPC.BrowseNeighbours(&services.GrapBrowseNeighboursRequest{
		NodeId:      collection.ID,
		EdgeTypes:   []string{libs.EdgeMediumCitationType},
		Direction:   libs.GraphQueryDirectionOutbound,
		Ordering:    libs.OrderingArranged,
		OrderingDir: direction,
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
	held, err := h.items(collection.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if h.kind.Dated {
		attachDates(held, items)
	}
	h.attachAddedBy(collection, held, items, viewer)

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

// attachDates gives each post read from a timeline its date and caption
// there, from the edges to them.
func attachDates(held []*entities.AnahitaEdge, items []*entities.AnahitaNode) {
	dated := map[int64]*entities.Dated{}
	for _, edge := range held {
		dated[edge.NodeBID] = timelines.Read(edge.Meta)
	}
	for _, item := range items {
		item.Dated = dated[item.ID]
	}
}

// attachAddedBy names who put each post in, where that was neither the
// profile the collection is on nor whoever made it: somebody its setting
// approved after they asked (requests.go), or another of its admins. A name that cannot be
// read is left out, and the post shown as any other.
func (h *CollectionHandler) attachAddedBy(collection *entities.AnahitaNode, held []*entities.AnahitaEdge,
	items []*entities.AnahitaNode, viewer *entities.Viewer) {
	by := map[int64]int64{}
	ids := []int64{}
	seen := map[int64]bool{}
	for _, edge := range held {
		if edge.CreatedBy <= 0 || edge.CreatedBy == collection.OwnerID || edge.CreatedBy == collection.CreatedBy {
			continue
		}
		by[edge.NodeBID] = edge.CreatedBy
		if !seen[edge.CreatedBy] {
			seen[edge.CreatedBy] = true
			ids = append(ids, edge.CreatedBy)
		}
	}
	if len(ids) == 0 {
		return
	}
	people := h.people(ids, viewer)
	for _, item := range items {
		if person, ok := people[by[item.ID]]; ok {
			item.AddedBy = person
		}
	}
}

// PutItem puts a post at the end of a collection, or in a timeline at its
// date. Anybody who may change the collection may put in any post they can
// see, as anybody may cite one in an article; a post in it already stays
// where it is, but in a timeline its date and caption change when they are
// sent, by whoever may change the timeline. Anybody else whom the
// profile's setting lets ask has the post wait for approval (ask).
func (h *CollectionHandler) PutItem(c echo.Context) error {
	var (
		req    = &PutItemRequest{}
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
	changes := h.mayChange(collection, viewer)
	if !changes && !h.mayAsk(collection, viewer) {
		return c.NoContent(http.StatusForbidden)
	}

	post, err := h.Srv.MediaGRPC.Read(req.PostID, viewer)
	if err != nil || post == nil || !permissions.CanReadByID(h.Srv.GraphNodeGRPC, req.PostID, viewer) {
		if err != nil {
			log.Println(err)
		}
		return c.NoContent(http.StatusNotFound)
	}
	if post.ID == collection.ID || posts.IsCollection(post.Type) || post.RootID > 0 {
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
	// In a timeline, the date and caption it is given, or the post's own.
	var dated *timelines.Item
	if h.kind.Dated {
		if dated, status = h.datedFrom(req, post); status != 0 {
			return c.JSON(status, responses.Refusal{
				Error:       ErrDateInvalid,
				Description: "a date is one of its precision, and a caption at most 500 letters",
			})
		}
	}

	// Anybody else waits for approval.
	if !changes {
		return h.ask(c, collection, held, post, dated, dated != nil && (req.Date != "" || req.Caption != nil), viewer)
	}

	last := int32(0)
	for _, edge := range held {
		if edge.NodeBID == post.ID {
			if dated != nil && (req.Date != "" || req.Caption != nil) {
				return h.redate(c, collection, held, edge, req, viewer)
			}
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

	added, err := h.Srv.GraphEdgeGRPC.BatchAdd([]*entities.AnahitaEdge{{
		Type:       libs.EdgeMediumCitationType,
		NodeAID:    collection.ID,
		NodeAType:  collection.Type,
		NodeBID:    post.ID,
		NodeBType:  post.Type,
		Meta:       timelines.Meta(dated),
		CreatedBy:  viewer.ID,
		ModifiedBy: viewer.ID,
		Ordering:   last + 1,
	}})
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	// In a timeline, at its date: every item numbered again.
	if dated != nil {
		if err := h.arrange(append(held, added...), viewer); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}

	// Its author is told, unless it was they who put it in.
	h.publishItem(event.EventFormatEdgeItemAdded, collection, post.ID, post.CreatedBy, viewer.ID, viewer)
	return c.NoContent(http.StatusOK)
}

// DeleteItem takes a post out of a collection: for whoever may change the
// collection, for whoever put it in, and for the post's author, who is not
// asked before their post is put in one and may always take it out.
func (h *CollectionHandler) DeleteItem(c echo.Context) error {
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

	if !h.mayChange(collection, viewer) && putInBy != viewer.ID && !h.wrote(req.PostID, viewer) {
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
func (h *CollectionHandler) publishItem(format string, collection *entities.AnahitaNode, postID, authorID, by int64, viewer *entities.Viewer) {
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
func (h *CollectionHandler) EditOrder(c echo.Context) error {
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
	// In a timeline the dates come first: the order sent only settles
	// those the dates do not tell apart.
	if h.kind.Dated {
		timelines.Arrange(edges)
	}
	if _, err := h.Srv.GraphEdgeGRPC.BatchEdit(edges); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.NoContent(http.StatusOK)
}

// items are the edges to every post in a collection, whoever may see them.
func (h *CollectionHandler) items(collectionID int64) ([]*entities.AnahitaEdge, error) {
	return h.Srv.GraphEdgeGRPC.BatchReadByFilters(&services.GraphEdgeBatchReadByFiltersRequest{
		NodeAID: collectionID,
		Types:   []string{libs.EdgeMediumCitationType},
	})
}

// mayChange says whether the viewer may change a collection.
func (h *CollectionHandler) mayChange(collection *entities.AnahitaNode, viewer *entities.Viewer) bool {
	mediumAccessCtx, err := h.getMediumAccessContext(collection, viewer)
	if err != nil {
		log.Println(err)
		return false
	}
	ok, _ := h.Perms.Media.CanEdit(mediumAccessCtx)
	return ok
}

// wrote says whether the viewer wrote a post.
func (h *CollectionHandler) wrote(postID int64, viewer *entities.Viewer) bool {
	if viewer == nil || viewer.ID <= 0 {
		return false
	}
	post, err := h.Srv.MediaGRPC.Read(postID, viewer)
	return err == nil && post != nil && post.CreatedBy == viewer.ID
}

// Holders names which of a profile's collections hold a post, of the ones
// the viewer may see: what Add to collection ticks, beside the list of
// them from Browse.
func (h *CollectionHandler) Holders(c echo.Context) error {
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
	resp := &HoldersResponse{Data: []int64{}, Waiting: []int64{}}

	// Every collection citing it, then those of the owner the viewer may
	// see. A post is in few collections; a limit on reading them would
	// leave some out.
	edges, err := h.Srv.GraphEdgeGRPC.BatchReadByFilters(&services.GraphEdgeBatchReadByFiltersRequest{
		NodeBID:   req.PostID,
		NodeAType: h.kind.Type,
		Types:     []string{libs.EdgeMediumCitationType},
	})
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	// And those where the viewer asked for it to go in, and it waits.
	asked, err := h.Srv.GraphEdgeGRPC.BatchReadByFilters(&services.GraphEdgeBatchReadByFiltersRequest{
		NodeBID:   req.PostID,
		NodeAType: h.kind.Type,
		Types:     []string{libs.EdgeMediumItemRequestType},
	})
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	ids := []int64{}
	held := map[int64]bool{}
	for _, edge := range edges {
		ids = append(ids, edge.NodeAID)
		held[edge.NodeAID] = true
	}
	for _, edge := range asked {
		if edge.CreatedBy == viewer.ID {
			ids = append(ids, edge.NodeAID)
		}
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
		if node == nil || node.OwnerID != owner || node.Type != h.kind.Type {
			continue
		}
		if held[node.ID] {
			resp.Data = append(resp.Data, node.ID)
		} else {
			resp.Waiting = append(resp.Waiting, node.ID)
		}
	}
	return c.JSON(http.StatusOK, resp)
}

// datedFrom is a timeline's item as a request gives it: its date and caption
// as sent, or else the post's own date, to the minute, and no caption. 0, or
// the status to refuse it with.
func (h *CollectionHandler) datedFrom(req *PutItemRequest, post *entities.AnahitaNode) (*timelines.Item, int) {
	dated := timelines.Of(post.CreatedAt)
	if req.Date != "" {
		dated = &timelines.Item{Date: req.Date, Precision: req.Precision}
	}
	if req.Caption != nil {
		dated.Caption = strings.TrimSpace(*req.Caption)
	}
	if !timelines.Valid(dated) {
		return nil, http.StatusUnprocessableEntity
	}
	return dated, 0
}

// redate changes the date or the caption of a post in a timeline, and puts
// it at its new date. For whoever may change the timeline; a date or a
// caption left out stays as it was.
func (h *CollectionHandler) redate(c echo.Context, timeline *entities.AnahitaNode, held []*entities.AnahitaEdge,
	edge *entities.AnahitaEdge, req *PutItemRequest, viewer *entities.Viewer) error {
	if !h.mayChange(timeline, viewer) {
		return c.NoContent(http.StatusForbidden)
	}
	dated := timelines.Read(edge.Meta)
	if dated == nil {
		dated = timelines.Of(edge.CreatedAt)
	}
	if req.Date != "" {
		dated.Date, dated.Precision = req.Date, req.Precision
	}
	if req.Caption != nil {
		dated.Caption = strings.TrimSpace(*req.Caption)
	}
	if !timelines.Valid(dated) {
		return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{
			Error:       ErrDateInvalid,
			Description: "a date is one of its precision, and a caption at most 500 letters",
		})
	}
	edge.Meta = timelines.Meta(dated)
	edge.ModifiedBy = viewer.ID
	if err := h.arrange(held, viewer); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.NoContent(http.StatusOK)
}

// arrange keeps a timeline's items in the order of their dates, those the
// dates do not tell apart in the order they were in, and saves each.
func (h *CollectionHandler) arrange(held []*entities.AnahitaEdge, viewer *entities.Viewer) error {
	edges := append([]*entities.AnahitaEdge{}, held...)
	sort.SliceStable(edges, func(i, j int) bool { return edges[i].Ordering < edges[j].Ordering })
	timelines.Arrange(edges)
	for _, edge := range edges {
		edge.ModifiedBy = viewer.ID
	}
	_, err := h.Srv.GraphEdgeGRPC.BatchEdit(edges)
	return err
}
