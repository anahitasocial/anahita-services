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
// once and kept: an hour for a post, a day for a profile. A post's is kept
// as found and ranked for each viewer by their own weights; a profile's is
// kept ranked. For each viewer,
// what the graph keeps from them (FilterVisible) and what they kept from
// themselves (a mute, a block, a server refused) is then taken out.

type similarHandler struct {
	*Env
	// What was found for each post, before it is ranked: ranked for each
	// viewer by their own weights (roadmap row 216 of anahita-web).
	keptFound *kept[map[string][]scoring.Hit]
	// Each profile's similar profiles, ranked: the same for everybody.
	keptRanked *kept[[]scoring.Suggestion]
}

func newSimilarHandler(env *Env) *similarHandler {
	return &similarHandler{
		Env:        env,
		keptFound:  newKept[map[string][]scoring.Hit](),
		keptRanked: newKept[[]scoring.Suggestion](),
	}
}

// SimilarRequest asks for what goes with one post or one profile.
type SimilarRequest struct {
	// The post's or the profile's id.
	ID int64 `param:"id" validate:"required,min=1"`
	// How many to pass over, for the whole list.
	Start int `query:"start" validate:"omitempty,min=0"`
	// The most to send, up to 50; when left out, nine related posts, or
	// three similar profiles.
	Limit int `query:"limit" validate:"omitempty,min=1,max=50"`
	// For related posts: `photo` for the photo posts among them alone, the
	// web app's grid of pictures, or `other` for every kind but photos,
	// the rows under it. Every kind when left out.
	Kind string `query:"kind" validate:"omitempty,oneof=photo other"`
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
	// A page of them, best first: nine unless asked otherwise.
	Items []*RelatedPostItem `json:"items"`
	// How many there are for the viewer, of every kind, a hundred at most.
	Total int `json:"total"`
	// What the reasons name, for saying them in words: the collections,
	// the articles, the hashtags, the locations. The ones the viewer may
	// see.
	Related []*responses.ActorBrief `json:"related"`
}

// SimilarProfilesResponse is the profiles similar to a profile, of its own
// kind.
type SimilarProfilesResponse struct {
	// A page of them, best first: three unless asked otherwise. Their
	// reasons are `collected_with`, `cited_alongside`,
	// `posts_about_the_same`, `same_admins` or `same_area`
	// (recommendations.md).
	Items []*SuggestionItem `json:"items"`
	// How many there are for the viewer, a hundred at most.
	Total int `json:"total"`
	// What the reasons name, as for related posts.
	Related []*responses.ActorBrief `json:"related"`
}

// RelatedPosts returns the posts related to a post.
func (h *similarHandler) RelatedPosts(c echo.Context) error {
	viewer := getViewer(c)
	req, ok := h.target(c, viewer)
	if !ok {
		return c.NoContent(http.StatusNotFound)
	}
	id := req.ID
	if req.Limit == 0 {
		req.Limit = constants.RelatedLimit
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

	found, err := h.keptFound.get("post:"+strconv.FormatInt(id, 10), constants.RelatedKeptFor, func() (map[string][]scoring.Hit, error) {
		return h.Repos.Similar.RelatedPosts(id)
	})
	if err != nil {
		log.Println("related posts:", err)
		return c.NoContent(http.StatusInternalServerError)
	}
	ranked := strongest(scoring.RankBy(found, constants.RelatedOrder, h.relatedWeights(viewer)), constants.RelatedMost)

	// All of them the viewer may see, for the total, then the page asked
	// for.
	all := h.forViewer(ranked, viewer, constants.RelatedMost)
	resp.Total = len(all)
	if req.Kind != "" {
		if all, err = h.ofKind(all, req.Kind == constants.KindPhoto); err != nil {
			log.Println("related posts:", err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}
	if req.Start >= len(all) {
		return c.JSON(http.StatusOK, resp)
	}
	kept := all[req.Start:min(req.Start+req.Limit, len(all))]

	posts := h.readPosts(kept, viewer)
	h.markViewerState(posts, viewer)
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
	req, ok := h.target(c, viewer)
	if !ok {
		return c.NoContent(http.StatusNotFound)
	}
	id := req.ID
	if req.Limit == 0 {
		req.Limit = constants.SimilarLimit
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

	ranked, err := h.keptRanked.get("profile:"+strconv.FormatInt(id, 10), constants.SimilarKeptFor, func() ([]scoring.Suggestion, error) {
		found, err := h.Repos.Similar.SimilarProfiles(id, kind)
		if err != nil {
			return nil, err
		}
		return strongest(scoring.RankBy(found, constants.SimilarOrder, constants.SimilarWeights), constants.SimilarMost), nil
	})
	if err != nil {
		log.Println("similar profiles:", err)
		return c.NoContent(http.StatusInternalServerError)
	}

	// All of them the viewer may see, for the total, then the page asked
	// for.
	all := h.notFollowed(h.forViewer(ranked, viewer, constants.SimilarMost), viewer)
	resp.Total = len(all)
	if req.Start >= len(all) {
		return c.JSON(http.StatusOK, resp)
	}
	kept := all[req.Start:min(req.Start+req.Limit, len(all))]

	actors := (&actorsHandler{Env: h.Env}).readActors(kept, viewer)
	list := make([]*entities.AnahitaNode, 0, len(actors))
	for _, actor := range actors {
		list = append(list, actor)
	}
	// Each with its Follow button: whether the viewer follows it, and
	// whether it follows the viewer, for + Follow back. Similar profiles
	// may be ones the viewer follows already.
	an_handlers.SetViewerRelations(h.Srv.SocialgraphGRPC, list, viewer)
	if kind == constants.KindEvent {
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

// target is what is asked, when the viewer may see the node it is about.
func (h *similarHandler) target(c echo.Context, viewer *entities.Viewer) (*SimilarRequest, bool) {
	req := &SimilarRequest{}
	if err := c.Bind(req); err != nil || c.Validate(req) != nil {
		return nil, false
	}
	visible, err := h.Srv.GraphNodeGRPC.FilterVisible([]int64{req.ID}, viewer)
	if err != nil {
		log.Println("similar: visibility:", err)
		return nil, false
	}
	return req, len(visible) == 1 && visible[0] == req.ID
}

// strongest is what scored enough to be sent, `most` of it kept, and
// after it what only fills (by the same writer): none, rather than weak
// ones alone.
// relatedWeights is what a viewer's related posts are ranked by: their own
// weights where they have set them (roadmap row 216 of anahita-web), the
// service's own for a visitor and for anybody who has set none. Their
// preferences that cannot be read are the service's own.
func (h *similarHandler) relatedWeights(viewer *entities.Viewer) map[string]constants.Weight {
	if !signedIn(viewer) || h.Repos.Preferences == nil {
		return constants.RelatedWeights
	}
	prefs, err := h.Repos.Preferences.Read(viewer.ID)
	if err != nil {
		log.Println("related posts: preferences:", err)
		return constants.RelatedWeights
	}
	return constants.RelatedWeightsFor(prefs.RelatedWeights)
}

func strongest(ranked []scoring.Suggestion, most int) []scoring.Suggestion {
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

// ofKind is the photo posts among them, or every other, in their order:
// beside a post, the web app shows the photos as a grid of pictures, and a
// few of the rest as rows under it (the user, 2026-12-13).
func (h *similarHandler) ofKind(ranked []scoring.Suggestion, photos bool) ([]scoring.Suggestion, error) {
	ids := make([]int64, 0, len(ranked))
	for _, each := range ranked {
		ids = append(ids, each.ActorID)
	}
	types, err := h.Repos.Similar.TypesOf(ids)
	if err != nil {
		return nil, err
	}
	kept := []scoring.Suggestion{}
	for _, each := range ranked {
		if (types[each.ActorID] == an_const.NodeMediumPhotoEntityType) == photos {
			kept = append(kept, each)
		}
	}
	return kept, nil
}

// forViewer is the best few of what was found that this viewer may see and
// has not kept from themselves, `limit` at most; never the viewer.
func (h *similarHandler) forViewer(ranked []scoring.Suggestion, viewer *entities.Viewer, limit int) []scoring.Suggestion {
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
		if seen[each.ActorID] && !hidden[each.ActorID] && len(kept) < limit {
			kept = append(kept, each)
		}
	}
	return kept
}

// notFollowed leaves out the profiles the viewer follows, or asked to
// follow: a similar profile or a suggestion is one to find, and those are
// found already (the user, 2026-12-13). Nothing is asked for a visitor. When the social
// graph cannot say, all of them are kept: the Follow buttons beside them
// say Following, which is better than no list.
func (env *Env) notFollowed(kept []scoring.Suggestion, viewer *entities.Viewer) []scoring.Suggestion {
	if !signedIn(viewer) || len(kept) == 0 || env.Srv.SocialgraphGRPC == nil {
		return kept
	}
	ids := make([]int64, 0, len(kept))
	for _, each := range kept {
		ids = append(ids, each.ActorID)
	}
	rels, err := env.Srv.SocialgraphGRPC.Browse(ids, viewer.ID)
	if err != nil {
		log.Println("recommendations: whom the viewer follows:", err)
		return kept
	}
	left := make([]scoring.Suggestion, 0, len(kept))
	for _, each := range kept {
		if rel := rels[each.ActorID]; rel != nil && (rel.IsLeading || rel.HasRequested) {
			continue
		}
		left = append(left, each)
	}
	return left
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
		h.withPostPictures(list)
		return posts
	}

	authors, err := h.Srv.GraphNodeGRPC.BatchRead(&services.GraphNodeBatchReadRequest{IDs: authorIDs, Viewer: viewer})
	if err != nil {
		log.Println("related posts: reading their authors:", err)
		h.withPostPictures(list)
		return posts
	}
	byID := h.withPictures(authors)
	for _, post := range posts {
		post.Author = byID[writerOf(post)]
	}
	h.withPostPictures(list)
	return posts
}

// markViewerState says which of the posts the viewer likes and reposted,
// for the buttons under them, as a feed says (the user, 2026-12-13: See
// all steps through them in the web app's light box). Said to the viewer alone; a visitor is told
// nothing. A failure leaves it unsaid and is logged.
func (h *similarHandler) markViewerState(posts map[int64]*entities.AnahitaNode, viewer *entities.Viewer) {
	if viewer == nil || viewer.ID <= 0 || len(posts) == 0 {
		return
	}
	ids := make([]int64, 0, len(posts))
	for id := range posts {
		ids = append(ids, id)
	}
	if h.Srv.LikesGRPC != nil {
		liked, err := h.Srv.LikesGRPC.IsLikedMany(viewer.ID, ids)
		if err != nil {
			log.Println("related posts: what the viewer likes:", err)
		}
		for id, yes := range liked {
			if post := posts[id]; post != nil {
				post.IsLikedByViewer = yes
			}
		}
	}
	if h.Srv.RepostGRPC != nil {
		reposted, err := h.Srv.RepostGRPC.IsRepostedMany(viewer.ID, ids)
		if err != nil {
			log.Println("related posts: what the viewer reposted:", err)
		}
		for id, yes := range reposted {
			if post := posts[id]; post != nil {
				post.IsRepostedByViewer = yes
			}
		}
	}
}

// withPostPictures signs the addresses of the posts' own pictures, every
// one of a photo post's, so that related photos can be shown as pictures.
func (h *similarHandler) withPostPictures(list []*entities.AnahitaNode) {
	if h.Srv.FilesGRPC == nil {
		return
	}
	portraits := []entities.AnahitaNodePortraitInterface{}
	for _, post := range list {
		if post != nil && post.Filename != "" {
			portraits = append(portraits, post)
		}
	}
	if len(portraits) > 0 {
		services.BatchPresignPortrait(h.Srv.FilesGRPC, portraits)
	}
	if h.Srv.MediaGRPC != nil {
		services.AttachPhotoFiles(h.Srv.MediaGRPC, list)
	}
	services.BatchPresignPhotoFiles(h.Srv.FilesGRPC, list)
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

// kept holds what was worked out for each node, until it is too old.
// One process's own: each copy of the service works it out once for
// itself.
type kept[T any] struct {
	mu    sync.Mutex
	ranks map[string]keptOne[T]
	now   func() time.Time
	// The most kept at once; past it, the oldest go.
	most int
}

type keptOne[T any] struct {
	value T
	until time.Time
}

func newKept[T any]() *kept[T] {
	return newKeptAtMost[T](constants.SimilarKeptMost)
}

func newKeptAtMost[T any](most int) *kept[T] {
	return &kept[T]{ranks: map[string]keptOne[T]{}, now: time.Now, most: most}
}

// get is what is kept for key, or what work gives, kept for `keptFor`.
func (k *kept[T]) get(key string, keptFor time.Duration, work func() (T, error)) (T, error) {
	now := k.now()

	k.mu.Lock()
	if each, ok := k.ranks[key]; ok && now.Before(each.until) {
		k.mu.Unlock()
		return each.value, nil
	}
	k.mu.Unlock()

	ranked, err := work()
	if err != nil {
		var none T
		return none, err
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.ranks) >= k.most {
		for key, each := range k.ranks {
			if !now.Before(each.until) {
				delete(k.ranks, key)
			}
		}
		// Still full: begin again, rather than keep track of which is
		// oldest.
		if len(k.ranks) >= k.most {
			k.ranks = map[string]keptOne[T]{}
		}
	}
	k.ranks[key] = keptOne[T]{value: ranked, until: now.Add(keptFor)}
	return ranked, nil
}
