package handlers

import (
	"log"
	"net/http"
	"strconv"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	an_mw "anahita-libs/middleware"
	"anahita-libs/permissions"
	"anahita-libs/requests"
	"anahita-libs/responses"

	"github.com/labstack/echo/v4"
)

// TagReaders is what TaggedWith reads with: the graph, the files to sign,
// and who may browse tags.
type TagReaders struct {
	Perms permissions.TaggablePermissionsInterface
	Nodes services.GraphNodeGRPCInterface
	Graph services.GraphGRPCInterface
	Files services.FilesGRPCInterface
	Media services.MediaGRPCInterface
	// The node type a tag is read as by its name, with ?by=alias in place
	// of an id: hashtag-service's. Empty, it is asked for by id alone.
	AliasType string
}

// TaggedWith answers a page of the posts a hashtag or a location is on, by
// edgeType, those the viewer may see: hashtag-service's and
// location-service's, which each kept a copy of this (roadmap row 170).
//
// GET /{hashtags,locations}/:id/inbounds
//
// A hashtag's are asked for by its name too, /hashtags/<name>/inbounds?by=alias,
// so that its page asks for them at once, with the hashtag, and not once the
// hashtag has answered with its id: one round trip fewer (banu.io's speed
// plan, item 9). Marked, because a hashtag may be all digits, as #2026.
func TaggedWith(c echo.Context, r TagReaders, edgeType string) error {
	req, viewer := requests.NewInboundRequest().Browse, an_mw.GetViewer(c)
	steps := TimeSteps("tagged posts")
	if ok, err := r.Perms.CanBrowse(viewer); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	var source *entities.AnahitaNode
	if r.AliasType != "" && c.QueryParam("by") == "alias" {
		aliasReq := services.NewGraphNodeRequest().ReadByAlias
		aliasReq.Alias = c.Param("id")
		aliasReq.NodeType = r.AliasType
		node, err := r.Nodes.ReadByAlias(aliasReq)
		if err != nil {
			log.Println(err)
			return c.NoContent(http.StatusNotFound)
		}
		source = node
		// The name in the id's place, for what is bound below.
		c.SetParamValues(strconv.FormatInt(node.ID, 10))
	}

	if !Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	if source == nil {
		node, err := r.Nodes.Read(req.SourceID)
		if err != nil {
			log.Println(err)
			return c.NoContent(http.StatusNotFound)
		}
		source = node
	}
	steps.Step("tag")

	resp := &responses.List[*responses.NodeItem]{}
	req.Limit = requests.PageSize(req.Limit)
	resp.Pagination.Limit = req.Limit
	resp.Pagination.Offset = req.Offset

	graphReq := services.NewGraphRequest().BrowseConnectionNodes
	graphReq.NodeId = source.ID
	graphReq.EdgeType = edgeType
	graphReq.Direction = constants.GraphQueryDirectionOutbound
	graphReq.Offset = req.Offset
	graphReq.Limit = req.Limit
	graphReq.Ordering = req.Ordering
	graphReq.OrderingDir = req.OrderingDir
	graphReq.Viewer = viewer
	graphReq.AccessCheck = true
	graphReq.Place = entities.FilterPlaceFeeds
	nodes, total, err := r.Graph.BrowseConnectionNodes(graphReq)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	resp.Pagination.Total = total
	steps.Step("browse")
	if len(nodes) == 0 {
		steps.Done(c)
		return c.JSON(http.StatusOK, resp)
	}

	SetDownloadFlags(nodes, viewer)
	services.BatchPresignNodes(r.Files, nodes)
	steps.Step("presign")
	// A photo post with several images is drawn with all of them, as in a
	// feed, and each is signed: the cover alone is not enough.
	services.AttachPhotoFiles(r.Media, nodes)
	steps.Step("photos")
	services.BatchPresignPhotoFiles(r.Files, nodes)
	steps.Step("photosign")

	nodeResp := &responses.NodeResponse{}
	resp.Data = nodeResp.MapNodeItems(nodes)
	steps.Step("map")
	steps.Done(c)
	return c.JSON(http.StatusOK, resp)
}
