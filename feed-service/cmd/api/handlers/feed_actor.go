package handlers

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/policy"
	libs_requests "anahita-libs/requests"
	"anahita-libs/responses"
	"feed/data/defaults"
	"feed/requests"
	"log"
	"net/http"
	"sync"
	"time"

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
		gnCountReq  = services.NewFeedActorRequest().Count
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

	gnCountReq.ActorID = req.ActorID
	gnCountReq.Filter = req.Filter
	gnCountReq.IncludeReposts = includeReposts
	gnCountReq.MediumEntityTypes = feedDefaults.MediaEntityTypes

	gnBrowseReq.ActorID = req.ActorID
	gnBrowseReq.Filter = req.Filter
	gnBrowseReq.IncludeReposts = includeReposts
	gnBrowseReq.Limit = req.Limit
	gnBrowseReq.Offset = req.Offset
	gnBrowseReq.MediumEntityTypes = feedDefaults.MediaEntityTypes

	// Counting the posts and reading the page do not wait for each other:
	// on banu.io each took about 40 ms, one after the other (its speed
	// plan, item 9).
	var (
		nodes               []*entities.AnahitaNode
		countErr, readErr   error
		countTook, readTook time.Duration
		wg                  sync.WaitGroup
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		start := time.Now()
		resp.Pagination.Total, countErr = h.Srv.FeedActorGRPC.Count(gnCountReq, viewer)
		countTook = time.Since(start)
	}()
	start := time.Now()
	nodes, readErr = h.Srv.FeedActorGRPC.Browse(gnBrowseReq, viewer)
	readTook = time.Since(start)
	wg.Wait()
	steps.Took("count", countTook)
	steps.Took("browse", readTook)
	steps.Mark()

	for _, err := range []error{countErr, readErr} {
		if err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}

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
