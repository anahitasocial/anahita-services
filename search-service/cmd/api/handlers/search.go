package handlers

import (
	"anahita-libs/constants"
	"anahita-libs/data/services"
	an_handlers "anahita-libs/handlers"
	libs_requests "anahita-libs/requests"
	"anahita-libs/responses"
	"log"
	"net/http"
	"search/requests"

	"github.com/labstack/echo/v4"
)

type searchHandler struct {
	*Env
}

// NewSearchHandler creates a new search handler
func NewSearchHandler(env *Env) *searchHandler {
	return &searchHandler{
		env,
	}
}

// Browse returns a list of search
func (h *searchHandler) Browse(c echo.Context) error {
	var (
		err    error
		req    = requests.NewSearchRequest().Browse
		gReq   = services.NewSearchRequest().Browse
		viewer = getViewer(c)
	)

	if ok, err := h.Perms.Search.CanBrowse(viewer); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	resp := &responses.List[*responses.NodeItem]{}

	req.Limit = libs_requests.PageSize(req.Limit)
	resp.Pagination.Limit = req.Limit
	resp.Pagination.Offset = req.Offset

	gReq.Limit = req.Limit
	gReq.Offset = req.Offset
	gReq.Keywords = req.Keywords
	gReq.Scope = req.Scope
	gReq.Ordering = req.Ordering
	gReq.OrderingDir = req.OrderingDir
	gReq.CoordLat = req.CoordLat
	gReq.CoordLng = req.CoordLng
	gReq.CoordRadius = req.CoordRadius
	gReq.FollowedFirst = req.FollowedFirst
	gReq.RecentFirst = req.RecentFirst

	resp.Pagination.Total, err = h.Srv.SearchGRPC.Count(gReq, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	nodes, err := h.Srv.SearchGRPC.Browse(gReq, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	// Whether each photo, video or sound found may be downloaded.
	an_handlers.SetDownloadFlags(nodes, viewer)
	services.BatchPresignNodes(h.Env.Srv.FilesGRPC, nodes)
	// A photo post with several images is drawn with all of them, as in
	// a feed, and each is signed: the cover alone is not enough.
	services.AttachPhotoFiles(h.Env.Srv.MediaGRPC, nodes)
	services.BatchPresignPhotoFiles(h.Env.Srv.FilesGRPC, nodes)

	// The people and groups among what was found say whether the viewer
	// follows them, and whether they follow the viewer.
	an_handlers.SetViewerRelations(h.Srv.SocialgraphGRPC, nodes, viewer)
	// And the events among them say when they are.
	an_handlers.SetEventDetails(h.Srv.EventsGRPC, nodes, viewer)

	nodeResp := &responses.NodeResponse{}
	resp.Data = nodeResp.MapNodeItems(nodes)

	return c.JSON(http.StatusOK, resp)
}

// CountsResponse is how many each tab of the search page finds.
type CountsResponse struct {
	// Everything: profiles, posts and custom feeds.
	All uint64 `json:"all"`
	// People, groups, events and channels.
	Actors uint64 `json:"actors"`
	// Posts of every kind.
	Posts uint64 `json:"posts"`
	// Photos and videos alone, among the posts.
	Media uint64 `json:"media"`
	// Custom feeds somebody has shared.
	Feeds uint64 `json:"feeds"`
}

// Counts is how many each tab finds, counted in one reading of the
// nodes: the page asked for each tab's count apart, and five searches at
// once for one were what made a search fail on a busy server.
func (h *searchHandler) Counts(c echo.Context) error {
	var (
		req    = &requests.SearchCountsRequest{}
		gReq   = services.NewSearchRequest().Browse
		viewer = getViewer(c)
	)

	if ok, err := h.Perms.Search.CanBrowse(viewer); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	gReq.Keywords = req.Keywords
	gReq.CoordLat = req.CoordLat
	gReq.CoordLng = req.CoordLng
	gReq.CoordRadius = req.CoordRadius

	totals, err := h.Srv.SearchGRPC.Counts(gReq, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	return c.JSON(http.StatusOK, CountsResponse{
		All:    totals[constants.SearchScopeAll],
		Actors: totals[constants.SearchScopeActor],
		Posts:  totals[constants.SearchScopePosts],
		Media:  totals[constants.SearchScopeMedium],
		Feeds:  totals[constants.SearchScopeFeed],
	})
}
