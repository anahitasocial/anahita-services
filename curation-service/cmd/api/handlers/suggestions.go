package handlers

import (
	"log"
	"net/http"

	an_handlers "anahita-libs/handlers"

	"github.com/labstack/echo/v4"
)

// How many are suggested: the first few of Add to collection's list.
const suggestedCollections = 3

// Suggested names which of a profile's collections suit a post, the best
// first, for Add to collection to mark (decision 52, the user,
// 2026-12-07): those holding posts with its hashtags, then those holding
// its author's posts. Of the ones the viewer may see; the viewer's own
// unless `owner_id` names another profile. None holds the post already.
func (h *CollectionHandler) Suggested(c echo.Context) error {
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

	ids, err := h.Srv.GraphGRPC.SuggestCollections(owner, req.PostID, h.kind.Type, viewer, suggestedCollections)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if len(ids) == 0 {
		return c.JSON(http.StatusOK, resp)
	}
	// Through the gate, in the graph's order.
	visible, err := h.Srv.GraphNodeGRPC.FilterVisible(ids, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	seen := map[int64]bool{}
	for _, id := range visible {
		seen[id] = true
	}
	for _, id := range ids {
		if seen[id] {
			resp.Data = append(resp.Data, id)
		}
	}
	return c.JSON(http.StatusOK, resp)
}
