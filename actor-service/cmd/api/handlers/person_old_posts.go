package handlers

import (
	"actor/responses"
	"anahita-libs/data/entities"
	"anahita-libs/requests"
	libs_responses "anahita-libs/responses"
	"log"
	"net/http"
	"slices"

	"github.com/labstack/echo/v4"
)

// A person's choice to delete their old posts (roadmap row 132 of
// anahita-web, docs/plans/old-posts.md): off for everybody until they turn
// it on, theirs alone to read and change.

// ErrOldPostsInvalid is an age not offered, something to keep that is not
// one, or too many likes and reposts.
const ErrOldPostsInvalid = "old_posts_invalid"

var oldPostsKeeps = []string{
	entities.OldPostsKeepPinned,
	entities.OldPostsKeepSaved,
	entities.OldPostsKeepArticles,
	entities.OldPostsKeepInteractions,
}

// ReadOldPosts is the viewer's choice, with how many of their posts it
// takes by this time tomorrow. Given an age, that choice is counted
// instead, and nothing is saved.
//
// GET /people/:id/old-posts
func (h *personHandler) ReadOldPosts(c echo.Context) error {
	req := &requests.PersonOldPostsRequest{}
	if err := c.Bind(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	viewer := getViewer(c)
	if viewer == nil || viewer.ID != req.ID {
		return c.NoContent(http.StatusForbidden)
	}

	var trying *entities.OldPosts
	if c.QueryParams().Has("after_days") {
		choice, ok := oldPostsChoice(req.AfterDays, req.Keep, req.MinInteractions)
		if !ok {
			return refuseOldPosts(c)
		}
		trying = &choice
	}

	choice, count, err := h.Srv.ActorsGRPC.ReadOldPosts(viewer.ID, trying)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, oldPostsResponse(choice, count))
}

// EditOldPosts saves the viewer's choice. One that takes other posts than
// before starts a day later; turned off, nothing more is deleted.
//
// PATCH /people/:id/old-posts
func (h *personHandler) EditOldPosts(c echo.Context) error {
	req := &requests.PersonEditOldPostsRequest{}
	if err := c.Bind(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	viewer := getViewer(c)
	if viewer == nil || viewer.ID != req.ID {
		return c.NoContent(http.StatusForbidden)
	}

	choice, ok := oldPostsChoice(req.AfterDays, req.Keep, req.MinInteractions)
	if !ok {
		return refuseOldPosts(c)
	}

	saved, count, err := h.Srv.ActorsGRPC.EditOldPosts(viewer.ID, choice)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, oldPostsResponse(saved, count))
}

// oldPostsChoice is a choice as asked for, and whether it is one.
func oldPostsChoice(afterDays int64, keep []string, minInteractions int64) (entities.OldPosts, bool) {
	choice := entities.OldPosts{AfterDays: afterDays}
	if !entities.IsOldPostsAge(afterDays) {
		return choice, false
	}
	for _, each := range keep {
		if !slices.Contains(oldPostsKeeps, each) {
			return choice, false
		}
	}
	choice.KeepPinned = slices.Contains(keep, entities.OldPostsKeepPinned)
	choice.KeepSaved = slices.Contains(keep, entities.OldPostsKeepSaved)
	choice.KeepArticles = slices.Contains(keep, entities.OldPostsKeepArticles)
	if slices.Contains(keep, entities.OldPostsKeepInteractions) {
		if minInteractions == 0 {
			minInteractions = entities.OldPostsMinInteractions
		}
		if minInteractions < 1 || minInteractions > entities.OldPostsMaxInteractions {
			return choice, false
		}
		choice.MinInteractions = minInteractions
	}
	return choice, true
}

func oldPostsResponse(choice entities.OldPosts, count int64) responses.OldPosts {
	out := responses.OldPosts{
		AfterDays:       choice.AfterDays,
		Keep:            []string{},
		MinInteractions: choice.MinInteractions,
		WouldDelete:     count,
	}
	if choice.KeepPinned {
		out.Keep = append(out.Keep, entities.OldPostsKeepPinned)
	}
	if choice.KeepSaved {
		out.Keep = append(out.Keep, entities.OldPostsKeepSaved)
	}
	if choice.KeepArticles {
		out.Keep = append(out.Keep, entities.OldPostsKeepArticles)
	}
	if choice.MinInteractions > 0 {
		out.Keep = append(out.Keep, entities.OldPostsKeepInteractions)
	} else {
		out.MinInteractions = entities.OldPostsMinInteractions
	}
	if choice.AfterDays > 0 && !choice.StartsAt.IsZero() {
		startsAt := choice.StartsAt
		out.StartsAt = &startsAt
	}
	return out
}

func refuseOldPosts(c echo.Context) error {
	return c.JSON(http.StatusBadRequest, libs_responses.Refusal{
		Error:       ErrOldPostsInvalid,
		Description: "after_days must be 0, 30, 90, 180, 365 or 730; keep any of pinned, saved, articles and interactions; min_interactions 1 to 10000",
	})
}
