package handlers

import (
	"anahita-libs/constants"
	"anahita-libs/data/services"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/policy"
	libs_requests "anahita-libs/requests"
	"anahita-libs/responses"
	"feed/data/defaults"
	"feed/requests"
	"log"
	"net/http"

	"github.com/labstack/echo/v4"
)

type feedActorHandler struct {
	*Env
}

func NewFeedActorHandler(env *Env) *feedActorHandler {
	return &feedActorHandler{
		Env: env,
	}
}

// Browse returns a list of feeds
func (h *feedActorHandler) Browse(c echo.Context) error {
	var (
		err         error
		req         = requests.NewFeedActorRequest().Browse
		gnBrowseReq = services.NewFeedActorRequest().Browse
		viewer      = getViewer(c)
		steps       = an_handlers.TimeSteps("actor feed")
	)

	if ok, err := h.Perms.Feeds.CanBrowse(viewer); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	// Replies are not part of a preview. A visitor to a site that shows
	// one is sent a profile's posts and not what its owner said under
	// other people's.
	if req.Filter == constants.FeedFilterReplies && policy.PreviewOnly() && viewer.ID == 0 {
		return c.JSON(http.StatusUnauthorized, responses.Refusal{Error: "members_only"})
	}

	// What a person liked is theirs alone: not their followers', not the
	// site administrators'.
	if req.Filter == constants.FeedFilterLiked && (viewer.ID == 0 || viewer.ID != req.ActorID) {
		return c.NoContent(http.StatusForbidden)
	}

	resp := &responses.List[*responses.NodeItem]{}
	req.Limit = libs_requests.PageSize(req.Limit)
	resp.Pagination.Limit = req.Limit
	resp.Pagination.Offset = req.Offset

	defaultsLoader := defaults.NewDefaultsLoader(h.Config)
	feedDefaults, err := defaultsLoader.Load()
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	// Whether reposts are among a profile's posts is the profile's choice,
	// and not the caller's: asking for them does not bring them back. The
	// profile is read as the viewer, so one they may not see answers as
	// one that is not there. A profile from another server shows its
	// boosts, as its own server does: it has no setting here to choose by,
	// and one that mostly boosts would otherwise look empty (row 182).
	actor, err := h.Srv.ActorsGRPC.Read(req.ActorID, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}
	includeReposts := actor.ShowRepostsOnProfile || actor.IsRemote()
	steps.Step("actor")

	// Not counted: counting a profile's posts is reading all of them a
	// second time, every access rule on every post (on banu.io, 1,629 posts
	// and about 40 ms for the count alone; its speed plan, item 9), for a
	// total nothing shows. One more than the page is asked for instead,
	// which says whether there is a page after it, as the home feed's does.
	gnBrowseReq.ActorID = req.ActorID
	gnBrowseReq.Filter = req.Filter
	gnBrowseReq.IncludeReposts = includeReposts
	gnBrowseReq.Limit = req.Limit + 1
	gnBrowseReq.Offset = req.Offset
	gnBrowseReq.MediumEntityTypes = feedDefaults.MediaEntityTypes
	nodes, err := h.Srv.FeedActorGRPC.Browse(gnBrowseReq, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	more := uint64(len(nodes)) > req.Limit
	if more {
		nodes = nodes[:req.Limit]
	}
	resp.Pagination.HasMore = &more
	steps.Step("browse")

	if len(nodes) == 0 {
		steps.Done(c)
		return c.JSON(http.StatusOK, resp)
	}

	// A note that quotes a post is sent that post, as this viewer may see
	// it. Before the images are made ready, so the quoted posts' are too.
	if quoted := an_handlers.SetQuotes(h.Srv.MediaGRPC, h.Srv.GraphNodeGRPC, nodes, viewer); len(quoted) > 0 {
		batchPresignPaths(h.Env, quoted)
	}
	steps.Step("quotes")

	batchPresignPaths(h.Env, nodes)
	steps.Step("presign")
	if req.Filter == constants.FeedFilterReplies {
		setReplyFeedFlags(h.Env, nodes, viewer)
	} else {
		setFeedFlags(h.Env, nodes, viewer)
	}
	steps.Step("flags")

	nodeResp := &responses.NodeResponse{}
	resp.Data = nodeResp.MapNodeItems(nodes)
	steps.Step("map")
	steps.Done(c)

	return c.JSON(http.StatusOK, resp)
}
