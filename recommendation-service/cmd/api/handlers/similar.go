package handlers

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"recommendation/constants"
	"recommendation/data/repositories"
	"recommendation/scoring"

	an_const "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/responses"

	"github.com/labstack/echo/v4"
)

// Related posts and similar profiles (roadmap row 215 of anahita-web).
//
// What is found for a node is the same for everybody, so it is worked out
// once and kept: an hour for a post, a day for a profile. For each viewer,
// what the graph keeps from them (FilterVisible) and what they kept from
// themselves (a mute, a block, a server refused) is then taken out.

type similarHandler struct {
	*Env
	kept *keptRanks
}

// SimilarRequest asks for what goes with one post or one profile.
type SimilarRequest struct {
	// The post's or the profile's id.
	ID int64 `param:"id" validate:"required,min=1"`
}

// RelatedPostItem is one related post, and why.
type RelatedPostItem struct {
	// The post's id.
	PostID int64 `json:"post_id"`
	// What it scored: higher is better.
	Score float64 `json:"score"`
	// Why, the one that counted most first: `collected_together`,
	// `cited_together`, `cites_the_same`, `shares_hashtags`,
	// `same_location` or `same_author` (recommendations.md).
	Reasons []scoring.Reason `json:"reasons"`
	// The post, with its author.
	Post *responses.NodeItem `json:"post"`
}

// RelatedPostsResponse is the posts related to a post.
type RelatedPostsResponse struct {
	// Up to six, best first.
	Items []*RelatedPostItem `json:"items"`
	// What the reasons name, for saying them in words: the collections,
	// the articles, the hashtags, the locations. The ones the viewer may
	// see.
	Related []*responses.ActorBrief `json:"related"`
}

// SimilarProfilesResponse is the profiles similar to a profile, of its own
// kind.
type SimilarProfilesResponse struct {
	// Up to six, best first. Their reasons are `collected_with`,
	// `cited_alongside`, `posts_about_the_same`, `same_admins` or
	// `same_area` (recommendations.md).
	Items []*SuggestionItem `json:"items"`
	// What the reasons name, as for related posts.
	Related []*responses.ActorBrief `json:"related"`
}

// RelatedPosts returns the posts related to a post.
func (h *similarHandler) RelatedPosts(c echo.Context) error {
	viewer := getViewer(c)
	id, ok := h.target(c, viewer)
	if !ok {
		return c.NoContent(http.StatusNotFound)
	}

	resp := &RelatedPostsResponse{Items: []*RelatedPostItem{}, Related: []*responses.ActorBrief{}}

	node, err := h.Repos.Similar.Node(id)
	if errors.Is(err, repositories.ErrNotFound) || (err == nil && !strings.HasPrefix(node.Type, an_const.NodeMediumPrefixEntityType)) {
		return c.NoContent(http.StatusNotFound)
	}
	if err != nil {
		log.Println("related posts:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	// What is kept to a few says nothing of what it goes with.
	if !node.Open {
		return c.JSON(http.StatusOK, resp)
	}

	ranked, err := h.kept.get("post:"+strconv.FormatInt(id, 10), constants.RelatedKeptFor, func() ([]scoring.Suggestion, error) {
		found, err := h.Repos.Similar.RelatedPosts(id)
		if err != nil {
			return nil, err
		}
		return strongest(scoring.RankBy(found, constants.RelatedOrder, constants.RelatedWeights)), nil
	})
	if err != nil {
		log.Println("related posts:", err)
		return c.NoContent(http.StatusInternalServerError)
	}

	kept := h.forViewer(ranked, viewer)
	if len(kept) == 0 {
		return c.JSON(http.StatusOK, resp)
	}

	posts := h.readPosts(kept, viewer)
	nodeResp := &responses.NodeResponse{}
	for _, each := range kept {
		post, ok := posts[each.ActorID]
		if !ok {
			continue
		}
		resp.Items = append(resp.Items, &RelatedPostItem{
			PostID:  each.ActorID,
			Score:   each.Score,
			Reasons: each.Reasons,
			Post:    nodeResp.MapNodeItem(post),
		})
	}
	resp.Related = h.named(kept, viewer)

	return c.JSON(http.StatusOK, resp)
}

// SimilarProfiles returns the profiles similar to a profile, of its kind.
func (h *similarHandler) SimilarProfiles(c echo.Context) error {
	viewer := getViewer(c)
	id, ok := h.target(c, viewer)
	if !ok {
		return c.NoContent(http.StatusNotFound)
	}

	resp := &SimilarProfilesResponse{Items: []*SuggestionItem{}, Related: []*responses.ActorBrief{}}

	node, err := h.Repos.Similar.Node(id)
	kind := ""
	if err == nil {
		kind = repositories.KindOf(node.Type)
	}
	if errors.Is(err, repositories.ErrNotFound) || (err == nil && kind == "") {
		return c.NoContent(http.StatusNotFound)
	}
	if err != nil {
		log.Println("similar profiles:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if !node.Open {
		return c.JSON(http.StatusOK, resp)
	}

	ranked, err := h.kept.get("profile:"+strconv.FormatInt(id, 10), constants.SimilarKeptFor, func() ([]scoring.Suggestion, error) {
		found, err := h.Repos.Similar.SimilarProfiles(id, kind)
		if err != nil {
			return nil, err
		}
		return strongest(scoring.RankBy(found, constants.SimilarOrder, constants.SimilarWeights)), nil
	})
	if err != nil {
		log.Println("similar profiles:", err)
		return c.NoContent(http.StatusInternalServerError)
	}

	kept := h.forViewer(ranked, viewer)
	if len(kept) == 0 {
		return c.JSON(http.StatusOK, resp)
	}

	actors := (&actorsHandler{h.Env}).readActors(kept, viewer)
	if kind == constants.KindEvent {
		list := make([]*entities.AnahitaNode, 0, len(actors))
		for _, actor := range actors {
			list = append(list, actor)
		}
		an_handlers.SetEventDetails(h.Srv.EventsGRPC, list, viewer)
	}
	nodeResp := &responses.NodeResponse{}
	for _, each := range kept {
		actor, ok := actors[each.ActorID]
		if !ok {
			continue
		}
		resp.Items = append(resp.Items, &SuggestionItem{
			ActorID: each.ActorID,
			Score:   each.Score,
			Reasons: each.Reasons,
			Actor:   nodeResp.MapNodeItem(actor),
		})
	}
	resp.Related = h.named(kept, viewer)

	return c.JSON(http.StatusOK, resp)
}

// target is the id asked about, when the viewer may see it.
func (h *similarHandler) target(c echo.Context, viewer *entities.Viewer) (int64, bool) {
	req := &SimilarRequest{}
	if err := c.Bind(req); err != nil || c.Validate(req) != nil {
		return 0, false
	}
	visible, err := h.Srv.GraphNodeGRPC.FilterVisible([]int64{req.ID}, viewer)
	if err != nil {
		log.Println("similar: visibility:", err)
		return 0, false
	}
	return req.ID, len(visible) == 1 && visible[0] == req.ID
}

// strongest is what scored enough to be sent, at most the few kept, and
// after it what only fills (by the same writer): none, rather than weak
// ones alone.
func strongest(ranked []scoring.Suggestion) []scoring.Suggestion {
	most := constants.SimilarLimit * 3
	kept := make([]scoring.Suggestion, 0, most)
	fillers := []scoring.Suggestion{}
	for _, each := range ranked {
		switch {
		case each.Score >= constants.SimilarFloor:
			if len(kept) < most {
				kept = append(kept, each)
			}
		case len(each.Reasons) == 1 && each.Reasons[0].Type == constants.ReasonSameAuthor:
			fillers = append(fillers, each)
		}
	}
	if len(kept) == 0 {
		return kept
	}
	for _, each := range fillers {
		if len(kept) >= most {
			break
		}
		kept = append(kept, each)
	}
	return kept
}

// forViewer is the best few of what was found that this viewer may see and
// has not kept from themselves; never the viewer.
func (h *similarHandler) forViewer(ranked []scoring.Suggestion, viewer *entities.Viewer) []scoring.Suggestion {
	kept := []scoring.Suggestion{}
	if len(ranked) == 0 {
		return kept
	}

	ids := make([]int64, 0, len(ranked))
	for _, each := range ranked {
		ids = append(ids, each.ActorID)
	}
	visible, err := h.Srv.GraphNodeGRPC.FilterVisible(ids, viewer)
	if err != nil {
		log.Println("similar: visibility:", err)
		return kept
	}
	seen := toSet(visible)

	hidden := map[int64]bool{}
	if signedIn(viewer) {
		if hidden, err = h.Repos.Similar.Hidden(viewer.ID, visible); err != nil {
			log.Println("similar: what the viewer keeps from themselves:", err)
			return kept
		}
		hidden[viewer.ID] = true
	}

	for _, each := range ranked {
		if seen[each.ActorID] && !hidden[each.ActorID] && len(kept) < constants.SimilarLimit {
			kept = append(kept, each)
		}
	}
	return kept
}

// readPosts reads the posts to send, each with its author.
func (h *similarHandler) readPosts(kept []scoring.Suggestion, viewer *entities.Viewer) map[int64]*entities.AnahitaNode {
	ids := make([]int64, 0, len(kept))
	for _, each := range kept {
		ids = append(ids, each.ActorID)
	}
	list, err := h.Srv.GraphNodeGRPC.BatchRead(&services.GraphNodeBatchReadRequest{IDs: ids, Viewer: viewer})
	if err != nil {
		log.Println("related posts: reading them:", err)
		return map[int64]*entities.AnahitaNode{}
	}

	posts := make(map[int64]*entities.AnahitaNode, len(list))
	authorIDs := []int64{}
	seen := map[int64]bool{}
	for _, post := range list {
		if post == nil || post.ID == 0 {
			continue
		}
		posts[post.ID] = post
		if by := writerOf(post); by > 0 && !seen[by] {
			seen[by] = true
			authorIDs = append(authorIDs, by)
		}
	}
	if len(authorIDs) == 0 {
		return posts
	}

	authors, err := h.Srv.GraphNodeGRPC.BatchRead(&services.GraphNodeBatchReadRequest{IDs: authorIDs, Viewer: viewer})
	if err != nil {
		log.Println("related posts: reading their authors:", err)
		return posts
	}
	byID := h.withPictures(authors)
	for _, post := range posts {
		post.Author = byID[writerOf(post)]
	}
	return posts
}

// writerOf is who wrote a post: its writer, or where it was posted.
func writerOf(post *entities.AnahitaNode) int64 {
	if post.CreatedBy > 0 {
		return post.CreatedBy
	}
	return post.OwnerID
}

// named reads what the reasons name, the ones the viewer may see.
func (h *similarHandler) named(kept []scoring.Suggestion, viewer *entities.Viewer) []*responses.ActorBrief {
	named := []*responses.ActorBrief{}

	seen := map[int64]bool{}
	ids := []int64{}
	for _, each := range kept {
		for _, reason := range each.Reasons {
			for _, id := range reason.IDs {
				if !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
		}
	}
	if len(ids) == 0 {
		return named
	}

	visible, err := h.Srv.GraphNodeGRPC.FilterVisible(ids, viewer)
	if err != nil || len(visible) == 0 {
		return named
	}
	list, err := h.Srv.GraphNodeGRPC.BatchRead(&services.GraphNodeBatchReadRequest{IDs: visible, Viewer: viewer})
	if err != nil {
		log.Println("similar: reading what the reasons name:", err)
		return named
	}
	nodes := h.withPictures(list)
	for _, id := range visible {
		if node, ok := nodes[id]; ok {
			named = append(named, responses.NewActorBrief(node))
		}
	}
	return named
}

// keptRanks holds what was worked out for each node, until it is too old.
// One process's own: each copy of the service works it out once for
// itself.
type keptRanks struct {
	mu    sync.Mutex
	ranks map[string]keptRank
	now   func() time.Time
}

type keptRank struct {
	ranked []scoring.Suggestion
	until  time.Time
}

func newKeptRanks() *keptRanks {
	return &keptRanks{ranks: map[string]keptRank{}, now: time.Now}
}

// get is what is kept for key, or what work gives, kept for `keptFor`.
func (k *keptRanks) get(key string, keptFor time.Duration, work func() ([]scoring.Suggestion, error)) ([]scoring.Suggestion, error) {
	now := k.now()

	k.mu.Lock()
	if each, ok := k.ranks[key]; ok && now.Before(each.until) {
		k.mu.Unlock()
		return each.ranked, nil
	}
	k.mu.Unlock()

	ranked, err := work()
	if err != nil {
		return nil, err
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.ranks) >= constants.SimilarKeptMost {
		for key, each := range k.ranks {
			if !now.Before(each.until) {
				delete(k.ranks, key)
			}
		}
		// Still full: begin again, rather than keep track of which is
		// oldest.
		if len(k.ranks) >= constants.SimilarKeptMost {
			k.ranks = map[string]keptRank{}
		}
	}
	k.ranks[key] = keptRank{ranked: ranked, until: now.Add(keptFor)}
	return ranked, nil
}
