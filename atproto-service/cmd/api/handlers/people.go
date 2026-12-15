package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"anahita-libs/ratelimit"

	"github.com/labstack/echo/v4"
)

// Somebody on Bluesky whom nobody here follows, as their profile is
// opened: their three latest posts are read, so that whoever opens it can
// judge whether to follow them without going to Bluesky (roadmap row 218).

// Once a day for a profile at most, whoever opens it.
var previewLimit = ratelimit.Limit{Max: 1, Window: 24 * time.Hour}

const (
	// How long the answer waits for the reading, and how long the reading
	// may take in all.
	previewWait    = 5 * time.Second
	previewReading = time.Minute
	// Why a profile is not read.
	errProfileNotKept = "profile_not_kept"
)

// PersonRequest names somebody on Bluesky by their id here.
type PersonRequest struct {
	// Their id here.
	ID int64 `param:"id"`
}

// PersonRefreshed is what came of reading somebody's latest posts.
type PersonRefreshed struct {
	// How many of their posts were kept: their posts are to be read again
	// here when any was.
	Kept int `json:"kept"`
	// Whether the reading is over. When it is not, it goes on, and what it
	// keeps is there to be read in a few seconds.
	Done bool `json:"done"`
}

// RefreshPerson reads the three latest posts of somebody on Bluesky whom
// nobody here follows. Nothing is said of a failure: what was kept stands.
func (h *Handlers) RefreshPerson(c echo.Context) error {
	viewer := getViewer(c)

	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return refuse(c, http.StatusNotFound, errProfileNotKept)
	}
	kept, err := h.Actors.ReadByNode(id)
	if err != nil || kept == nil {
		return refuse(c, http.StatusNotFound, errProfileNotKept)
	}

	over := func() error { return c.JSON(http.StatusOK, PersonRefreshed{Done: true}) }
	if h.Bluesky == nil || h.refused(kept.Handle) || h.refusedAccount(kept.DID) {
		return over()
	}
	if followed, err := h.Actors.IsFollowedFromHere(kept.NodeID); err != nil || followed {
		return over()
	}
	if h.Limiter != nil && ratelimit.Exceeded(h.Limiter, "atproto_preview_reader", fmt.Sprint(viewer.ID), lookupLimit) {
		return over()
	}
	if h.Limiter != nil && ratelimit.Exceeded(h.Limiter, "atproto_preview", fmt.Sprint(kept.NodeID), previewLimit) {
		return over()
	}

	count := &atomic.Int64{}
	done := make(chan struct{})
	h.later(func() {
		defer close(done)
		ctx, cancel := context.WithTimeout(context.Background(), previewReading)
		defer cancel()
		h.preview(ctx, kept, count)
	})

	select {
	case <-done:
		return c.JSON(http.StatusOK, PersonRefreshed{Kept: int(count.Load()), Done: true})
	case <-time.After(previewWait):
	case <-c.Request().Context().Done():
	}
	return c.JSON(http.StatusOK, PersonRefreshed{Kept: int(count.Load())})
}
