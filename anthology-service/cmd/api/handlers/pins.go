package handlers

import (
	"log"
	"net/http"
	"sort"

	libs "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/permissions"
	"anahita-libs/responses"
	"anthology/constants"

	"github.com/labstack/echo/v4"
)

// A profile pins some of its collections to the top of its Collections
// tab, in an order it chooses: an edge from the profile to each
// (edge.medium.collection-pin.v1), its place in the edge's ordering, as a
// person keeps feeds on their home page. Apart from the profile's one
// pinned post, which a collection can also be. Other servers are not
// told: no specification says how.

// Why pins are refused, as a client can tell apart.
const (
	ErrTooManyPins   = "too_many_pins"
	ErrPinNotAllowed = "pin_not_allowed"
)

// PinsRequest names a profile.
type PinsRequest struct {
	// The profile's id.
	OwnerID int64 `param:"owner_id" validate:"required,numeric"`
}

// PinsEditRequest is a profile's pinned collections, in order.
type PinsEditRequest struct {
	// The profile's id.
	OwnerID int64 `param:"owner_id" validate:"required,numeric"`
	// Its collections to pin, in their order: up to six. An empty list
	// unpins them all.
	IDs []int64 `json:"ids" validate:"dive,gt=0"`
}

// Pins lists the collections a profile pinned, in its order, as the
// viewer may see them.
func (h *collectionHandler) Pins(c echo.Context) error {
	var (
		req    = &PinsRequest{}
		viewer = getViewer(c)
	)
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	return h.answerPins(c, req.OwnerID, viewer)
}

// answerPins answers with a profile's pinned collections. Not bound again:
// after EditPins, the body has been read.
func (h *collectionHandler) answerPins(c echo.Context, ownerID int64, viewer *entities.Viewer) error {
	list, err := h.pinned(ownerID, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	for _, node := range list {
		if err := h.onAfterFetched(c, node); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}
	batchPresignPaths(h.Env, list)
	an_handlers.SetListPostFlags(c, h.Srv.ActorsGRPC, h.Srv.SocialgraphGRPC, list, viewer)
	return c.JSON(http.StatusOK, responses.Unpaged[*responses.MediumNodeItem]{
		Data: (&responses.MediumNodeResponse{}).MapMediumNodeItems(list),
	})
}

// EditPins sets a profile's pinned collections, in this order: pinning,
// unpinning and ordering are each a new list. For whoever runs the
// profile; each must be one of its own collections.
func (h *collectionHandler) EditPins(c echo.Context) error {
	var (
		req    = &PinsEditRequest{}
		viewer = getViewer(c)
	)
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	relations, err := h.Srv.SocialgraphGRPC.Browse([]int64{req.OwnerID}, viewer.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if !permissions.RunsProfile(viewer, req.OwnerID, relations[req.OwnerID]) {
		return c.NoContent(http.StatusForbidden)
	}

	ids := []int64{}
	seen := map[int64]bool{}
	for _, id := range req.IDs {
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) > constants.MaxPins {
		return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{
			Error:       ErrTooManyPins,
			Description: "a profile pins at most six collections",
		})
	}

	ownerType := ""
	for _, id := range ids {
		collection, err := h.Srv.MediaGRPC.Read(id, viewer)
		if err != nil || collection == nil || collection.Type != constants.NodeMediumCollectionType ||
			collection.OwnerID != req.OwnerID {
			return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{
				Error:       ErrPinNotAllowed,
				Description: "a profile pins its own collections",
			})
		}
		ownerType = collection.OwnerType
	}

	// Narrowed by both ends' kinds as well as the profile: left to the
	// profile alone, this would be every edge it has.
	if err := h.Srv.GraphEdgeGRPC.BatchDeleteByFilters(&services.GraphEdgeBatchDeleteByFiltersRequest{
		NodeAID:   req.OwnerID,
		Types:     []string{libs.EdgeMediumCollectionPinType},
		NodeBType: constants.NodeMediumCollectionType,
	}); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if len(ids) > 0 {
		edges := make([]*entities.AnahitaEdge, 0, len(ids))
		for place, id := range ids {
			edges = append(edges, &entities.AnahitaEdge{
				Type:       libs.EdgeMediumCollectionPinType,
				NodeAID:    req.OwnerID,
				NodeAType:  ownerType,
				NodeBID:    id,
				NodeBType:  constants.NodeMediumCollectionType,
				Ordering:   int32(place + 1),
				CreatedBy:  viewer.ID,
				ModifiedBy: viewer.ID,
			})
		}
		if _, err := h.Srv.GraphEdgeGRPC.BatchAdd(edges); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}

	return h.answerPins(c, req.OwnerID, viewer)
}

// pinned is a profile's pinned collections, in its order, of the ones the
// viewer may see.
func (h *collectionHandler) pinned(ownerID int64, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	edges, err := h.Srv.GraphEdgeGRPC.BatchReadByFilters(&services.GraphEdgeBatchReadByFiltersRequest{
		NodeAID:   ownerID,
		Types:     []string{libs.EdgeMediumCollectionPinType},
		NodeBType: constants.NodeMediumCollectionType,
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(edges, func(i, j int) bool { return edges[i].Ordering < edges[j].Ordering })
	ids := []int64{}
	for _, edge := range edges {
		ids = append(ids, edge.NodeBID)
	}
	if len(ids) == 0 {
		return []*entities.AnahitaNode{}, nil
	}

	readable, err := permissions.CanReadEach(h.Srv.GraphNodeGRPC, ids, viewer)
	if err != nil {
		return nil, err
	}
	visible := []int64{}
	for _, id := range ids {
		if readable[id] {
			visible = append(visible, id)
		}
	}
	if len(visible) == 0 {
		return []*entities.AnahitaNode{}, nil
	}
	read, err := h.Srv.MediaGRPC.BatchRead(visible, viewer)
	if err != nil {
		return nil, err
	}
	out := []*entities.AnahitaNode{}
	for _, node := range inOrder(visible, read) {
		if node.Type == constants.NodeMediumCollectionType && node.OwnerID == ownerID {
			out = append(out, node)
		}
	}
	return out, nil
}
