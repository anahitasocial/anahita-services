package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	libs "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/feeds"
	"anahita-libs/posts"
	"anahita-libs/ratelimit"
	"anahita-libs/responses"
	"anahita-libs/timelines"
	"curation/constants"

	"github.com/labstack/echo/v4"
)

// An auto-generated timeline (anahita-web roadmap row 203,
// docs/plans/generated-timelines.md): a new timeline that gathers, as it is
// made, the posts matching a custom
// feed's terms between a start and an end. The terms are a feed's
// definition, read and checked by the feeds' own code (feeds.Parse), so
// that what a feed may ask for and what a timeline may gather are one and
// the same; and the posts are read as a feed is, by the graph, as whoever
// makes it may see them. Each goes in at the minute it was posted, with no
// caption, into a draft, its maker's alone until Publish.

// GenerateRequest is what a timeline gathers as it is made.
type GenerateRequest struct {
	// What its posts are, as a custom feed's definition (feeds.md): its
	// sources, filters and exclusions, under the same rules and limits.
	Definition json.RawMessage `json:"definition" validate:"required"`
	// From when, as RFC 3339: "2026-07-10T09:00:00-07:00". Now or in the
	// past, as far back as one likes.
	Start string `json:"start" validate:"required,max=40"`
	// Until when, as RFC 3339, later than the start; left out, it has no
	// end, and gathers up to now. One still to come gathers up to now too.
	End string `json:"end" validate:"omitempty,max=40"`
	// How many days it records, gathering again until then; at most what
	// the server allows. Left out, it is made stopped: Record runs it
	// (recording.go).
	Days int `json:"days" validate:"omitempty,min=1,max=366"`
	// How often it gathers while it records, "hourly" or "daily", of what
	// the server allows. Left out, hourly where it may.
	Every string `json:"every" validate:"omitempty,oneof=hourly daily"`
	// Whether its draft is published when a run ends by itself, its days
	// up or its posts a timeline's 100; not when it is stopped by hand.
	PublishWhenDone bool `json:"publish_when_done"`
}

// GeneratePreviewRequest asks how many posts a timeline would gather.
type GeneratePreviewRequest struct {
	Generate GenerateRequest `json:"generate"`
	// The profile the timeline is on: its own posts are counted whoever
	// may see them, others' only when public. Left out, the viewer's.
	OwnerID int64 `json:"owner_id" validate:"omitempty,min=1"`
}

// GeneratePreviewResponse is how many posts a timeline would gather.
type GeneratePreviewResponse struct {
	// How many, up to 100.
	Count int `json:"count"`
	// More than a timeline holds: the terms or the times are to be
	// narrowed, not the posts cut.
	TooMany bool `json:"too_many"`
}

// Why the terms or the times are refused, besides a feed's own reasons
// (feeds.md, Limits).
const (
	ErrTimesInvalid = "times_invalid"
	ErrTooManyPosts = "too_many_posts"
	ErrNearLive     = "near_live"
)

// gatherLimit is how often one person gathers, in an hour: each is a feed
// read through, a page at a time.
var gatherLimit = ratelimit.Limit{Max: constants.GatheringsPerHour, Window: time.Hour}

// gatherPage is how many posts are read at once.
const gatherPage = feeds.MaxPage

// gathered is what the terms find: the posts, oldest first, or
// why they cannot be gathered, as a refusal to answer with.
type gathered struct {
	posts   []*entities.AnahitaNode
	tooMany bool
	refusal *responses.Refusal
	status  int
}

// refuse is a gathering refused with a reason.
func refuse(reason, description string) *gathered {
	return &gathered{
		status:  http.StatusUnprocessableEntity,
		refusal: &responses.Refusal{Error: reason, Description: description},
	}
}

// gather reads the posts the terms find between its start and its
// end, as the viewer may see them, at most a timeline's worth: past that,
// tooMany, and no posts. Replies and collections are left out, as a
// timeline holds neither, and so is what mayGather keeps out of a
// timeline on the profile ownerID.
func (h *CollectionHandler) gather(req *GenerateRequest, viewer *entities.Viewer, ownerID int64, now time.Time) *gathered {
	def, err := feeds.Parse(req.Definition)
	if err != nil {
		reason := string(feeds.RefusedMalformed)
		if refusal, ok := feeds.AsRefusal(err); ok {
			reason = string(refusal)
		}
		return refuse(reason, "the terms are a custom feed's definition, under its rules (feeds.md)")
	}
	// An area around wherever its reader is has no place in a timeline,
	// which is read by others, elsewhere.
	if def.NeedsPoint() {
		return refuse(ErrNearLive, "an area is a fixed one, not wherever the reader is")
	}
	def.IncludeReplies = false

	start, end, ok := window(req, now)
	if !ok {
		return refuse(ErrTimesInvalid, "a start as RFC 3339, now or past, and an end, if any, after it")
	}

	// Newest first from the end, a page at a time, until the start.
	before := feeds.Cursor{CreatedAt: end.UTC(), ID: math.MaxInt64}
	found := []*entities.AnahitaNode{}
	for {
		page, err := h.Srv.FeedCustomGRPC.Browse(def, viewer.ID, before, gatherPage, viewer, "")
		if err != nil {
			if errors.Is(err, services.ErrFeedTooBroad) {
				return refuse(string(feeds.RefusedTooBroad), "too much to look through: the terms are to be narrowed")
			}
			log.Println("gathering:", err)
			return &gathered{status: http.StatusInternalServerError}
		}
		for _, post := range page {
			if post.CreatedAt.Before(start) {
				return &gathered{posts: oldestFirst(found)}
			}
			if post.RootID > 0 || posts.IsCollection(post.Type) || !mayGather(post, ownerID) {
				continue
			}
			if len(found) == constants.MaxItems {
				return &gathered{tooMany: true}
			}
			found = append(found, post)
		}
		if len(page) < gatherPage {
			return &gathered{posts: oldestFirst(found)}
		}
		last := page[len(page)-1]
		before = feeds.Cursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
}

// mayGather is whether terms may put a post in a timeline on the profile
// ownerID (the user, 2026-12-16): any post on that profile, whoever may see
// it, so that a private group's or event's timeline holds its own private
// posts, and a person's their own; anything else only when it is public
// information, the post and the profile it is on both public. Its maker
// seeing it is not enough: a timeline is read by others, elsewhere. A post
// put in by hand is its maker's choice, as before.
func mayGather(post *entities.AnahitaNode, ownerID int64) bool {
	if post.OwnerID == ownerID {
		return true
	}
	if !isPublic(post.Access) || post.Owner == nil {
		return false
	}
	// No access of its own, read as NULL, is public, as the graph has it.
	return post.Owner.Access == "" || isPublic(post.Owner.Access)
}

// isPublic is whether an access, one level or several by commas, is open
// to anyone.
func isPublic(access string) bool {
	return slices.Contains(strings.Split(access, ","), libs.AnahitaAccessPublic)
}

// window is what a timeline gathers from: its start to its end, or to now
// when it has none or its end is still to come. A start not yet come, or
// an end not after it, is no window.
func window(req *GenerateRequest, now time.Time) (time.Time, time.Time, bool) {
	start, err := time.Parse(time.RFC3339, req.Start)
	if err != nil || start.After(now) {
		return start, now, false
	}
	end := now
	if req.End != "" {
		until, err := time.Parse(time.RFC3339, req.End)
		if err != nil || !start.Before(until) {
			return start, now, false
		}
		if until.Before(now) {
			end = until
		}
	}
	return start, end, true
}

// oldestFirst turns a feed's page, newest first, around.
func oldestFirst(found []*entities.AnahitaNode) []*entities.AnahitaNode {
	for i, j := 0, len(found)-1; i < j; i, j = i+1, j-1 {
		found[i], found[j] = found[j], found[i]
	}
	return found
}

// gatheringExceeded counts a gathering against the viewer's hourly limit.
func (h *CollectionHandler) gatheringExceeded(viewer *entities.Viewer) bool {
	return h.Limiter != nil && ratelimit.Exceeded(h.Limiter, constants.RateLimitScopeGather,
		strconv.FormatInt(viewer.ID, 10), gatherLimit)
}

// PreviewGenerate says how many posts a timeline made with these terms
// and times would gather, up to 100, so that they can be narrowed before
// it is made.
func (h *CollectionHandler) PreviewGenerate(c echo.Context) error {
	viewer := getViewer(c)
	if !h.kind.Dated {
		return c.NoContent(http.StatusNotFound)
	}
	req := &GeneratePreviewRequest{}
	if err := c.Bind(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	if err := c.Validate(&req.Generate); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	if h.gatheringExceeded(viewer) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	now := time.Now()
	if refusal := h.recordingRefusal(&req.Generate, now); refusal != nil {
		return c.JSON(http.StatusUnprocessableEntity, refusal)
	}
	ownerID := req.OwnerID
	if ownerID == 0 {
		ownerID = viewer.ID
	}
	found := h.gather(&req.Generate, viewer, ownerID, now)
	if found.status != 0 {
		if found.refusal != nil {
			return c.JSON(found.status, found.refusal)
		}
		return c.NoContent(found.status)
	}
	if found.tooMany {
		return c.JSON(http.StatusOK, GeneratePreviewResponse{Count: constants.MaxItems, TooMany: true})
	}
	return c.JSON(http.StatusOK, GeneratePreviewResponse{Count: len(found.posts)})
}

// putGathered puts the gathered posts in a new timeline, each at the
// minute it was posted, put in by whoever made it. Its authors are told
// when it is published, as for any draft.
func (h *CollectionHandler) putGathered(timeline *entities.AnahitaNode, found []*entities.AnahitaNode, viewer *entities.Viewer) error {
	if len(found) == 0 {
		return nil
	}
	edges := make([]*entities.AnahitaEdge, 0, len(found))
	for i, post := range found {
		edges = append(edges, &entities.AnahitaEdge{
			Type:       libs.EdgeMediumCitationType,
			NodeAID:    timeline.ID,
			NodeAType:  timeline.Type,
			NodeBID:    post.ID,
			NodeBType:  post.Type,
			Meta:       timelines.Meta(timelines.Of(post.CreatedAt)),
			CreatedBy:  viewer.ID,
			ModifiedBy: viewer.ID,
			Ordering:   int32(i + 1),
		})
	}
	added, err := h.Srv.GraphEdgeGRPC.BatchAdd(edges)
	if err != nil {
		return err
	}
	return h.arrange(added, viewer)
}
