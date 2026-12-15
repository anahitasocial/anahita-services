package handlers

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"anahita-libs/ratelimit"

	"activitypub/data/repositories"
	"activitypub/fetch"
	"activitypub/remote"

	"github.com/labstack/echo/v4"
)

// How long what another server said of somebody is believed before it is
// asked again, when their profile is opened here: an hour (the user,
// 2026-11-07), so that a change there shows almost as soon as anybody
// looks. At most one fetch an hour for a profile, and only when it is
// opened, which costs their server nothing beside what its followers'
// servers ask.
const refreshAfter = time.Hour

// Before anybody here follows somebody, their latest posts are read once a
// day at most, whoever opens their profile (roadmap row 218), and the
// answer waits for them this long.
var previewLimit = ratelimit.Limit{Max: 1, Window: 24 * time.Hour}

const (
	previewWait    = 5 * time.Second
	previewReading = time.Minute
)

// Refreshed is whether somebody's profile was read again from their server,
// and what was kept of their latest posts.
type Refreshed struct {
	// True when it was, so that what was shown is to be read again here.
	Refreshed bool `json:"refreshed"`
	// How many of their latest posts were kept, for somebody nobody here
	// follows: their posts are to be read again here when any was.
	Kept int `json:"kept"`
	// Whether the reading of their posts is over. When it is not, it goes
	// on, and what it keeps is there to be read in a few seconds.
	Done bool `json:"done"`
}

// RefreshPerson reads somebody on another server again, when what was kept
// of them is more than an hour old: opening their profile asks for it, so
// that whether they approve their followers, their name and their words
// are as their server says now (roadmap row 130). Nobody has to know to
// look them up again. For somebody nobody here follows, their three latest
// posts are read too, once a day at most, so that they can be judged
// before they are followed (roadmap row 218). Nothing is said of a
// failure: what was kept stands.
func (h *Handlers) RefreshPerson(c echo.Context) error {
	viewer := getViewer(c)

	if ok, reason := h.siteFederates(); !ok {
		return refuse(c, http.StatusConflict, reason)
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return refuse(c, http.StatusNotFound, errProfileNotKept)
	}
	kept, err := h.Actors.ReadByNode(id)
	if err != nil || kept == nil {
		return refuse(c, http.StatusNotFound, errProfileNotKept)
	}

	answer := Refreshed{Refreshed: h.refreshProfile(c.Request().Context(), viewer.ID, kept), Done: true}
	if !h.previewable(viewer.ID, kept) {
		return c.JSON(http.StatusOK, answer)
	}

	reading := &outboxReading{kept: kept, notes: previewNotes, preview: true, most: previewFetches}
	done := make(chan struct{})
	h.later(func() {
		defer close(done)
		ctx, cancel := context.WithTimeout(context.Background(), previewReading)
		defer cancel()
		h.preview(ctx, reading)
	})

	select {
	case <-done:
	case <-time.After(previewWait):
		answer.Done = false
	case <-c.Request().Context().Done():
		answer.Done = false
	}
	answer.Kept = reading.Kept()
	return c.JSON(http.StatusOK, answer)
}

// refreshProfile reads somebody's profile again when what was kept of it
// is more than an hour old, true when it was.
func (h *Handlers) refreshProfile(ctx context.Context, viewerID int64, kept *repositories.RemoteActor) bool {
	if time.Since(kept.FetchedAt) < refreshAfter {
		return false
	}
	if h.Limiter != nil && ratelimit.Exceeded(h.Limiter, "activitypub_refresh", fmt.Sprint(viewerID), lookupLimit) {
		return false
	}

	ctx, cancel := context.WithTimeout(ctx, 3*fetch.Timeout)
	defer cancel()
	fetched, err := h.refreshedActor(ctx, &remote.Actor{ID: kept.URI})
	if err != nil {
		log.Println("activitypub refresh:", kept.URI, ":", err)
		return false
	}
	// The collections they list on their profile, once a day at most.
	h.pullCollectionsDaily(kept, fetched)
	return true
}

// previewable is whether somebody's latest posts are to be read now: a
// person, not a group, nobody here follows, from a server and an account
// not refused, not read in the past day, and within what the viewer may
// ask.
func (h *Handlers) previewable(viewerID int64, kept *repositories.RemoteActor) bool {
	if !h.readable(kept) || kept.NodeID == 0 {
		return false
	}
	if node, err := h.Nodes.Read(kept.NodeID); err != nil || node == nil || node.ID == 0 || isGroupNode(node) {
		return false
	}
	if followed, err := h.Follows.IsFollowedFromHere(kept.NodeID); err != nil || followed {
		return false
	}
	if h.Limiter == nil {
		return true
	}
	if ratelimit.Exceeded(h.Limiter, "activitypub_preview_reader", fmt.Sprint(viewerID), lookupLimit) {
		return false
	}
	return !ratelimit.Exceeded(h.Limiter, "activitypub_preview", fmt.Sprint(kept.NodeID), previewLimit)
}
