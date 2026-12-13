package handlers

import (
	"actor/responses"
	"anahita-libs/data/entities"
	"anahita-libs/requests"
	libs_responses "anahita-libs/responses"
	"log"
	"net/http"
	"slices"
	"time"

	"github.com/labstack/echo/v4"
)

// A person's word filters (roadmap row 211 of anahita-web,
// docs/plans/word-filters.md): words and phrases that fold, blur or hide
// the posts they read, where they choose, until they end; as much as
// Mastodon and Pixelfed offer, with Pixelfed's limits. Theirs alone to
// read and change, as their content choices are.

const (
	// ErrWordFilterInvalid is a filter with something wrong with it, said
	// in the refusal's description.
	ErrWordFilterInvalid = "word_filter_invalid"
	// ErrWordFiltersFull is a twenty-first filter, or an eleventh post.
	ErrWordFiltersFull = "word_filters_full"
)

// now is the time, for tests to set.
var now = func() time.Time { return time.Now().UTC() }

func refuseFilter(c echo.Context, code, description string) error {
	return c.JSON(http.StatusBadRequest, libs_responses.Refusal{Error: code, Description: description})
}

// BrowseWordFilters is the viewer's filters, in the order they were made.
//
// GET /people/:id/word-filters
func (h *personHandler) BrowseWordFilters(c echo.Context) error {
	req := &requests.PersonWordFiltersRequest{}
	if err := c.Bind(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	viewer := getViewer(c)
	if viewer == nil || viewer.ID != req.ID {
		return c.NoContent(http.StatusForbidden)
	}

	filters, err := h.Srv.ActorsGRPC.ReadWordFilters(viewer.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, responses.WordFilters{Filters: filters})
}

// AddWordFilter makes a filter. Left out, it applies everywhere and warns.
//
// POST /people/:id/word-filters
func (h *personHandler) AddWordFilter(c echo.Context) error {
	return h.editWordFilter(c, true)
}

// EditWordFilter changes a filter: what is left out stays as it was.
//
// PATCH /people/:id/word-filters/:filter_id
func (h *personHandler) EditWordFilter(c echo.Context) error {
	return h.editWordFilter(c, false)
}

func (h *personHandler) editWordFilter(c echo.Context, adding bool) error {
	req := &requests.PersonEditWordFilterRequest{}
	if err := c.Bind(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	viewer := getViewer(c)
	if viewer == nil || viewer.ID != req.ID {
		return c.NoContent(http.StatusForbidden)
	}

	filters, err := h.Srv.ActorsGRPC.ReadWordFilters(viewer.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	var filter entities.WordFilter
	at := -1
	if adding {
		if len(filters) >= entities.WordFiltersMost {
			return refuseFilter(c, ErrWordFiltersFull, "20 filters at most")
		}
		filter = entities.WordFilter{
			ID:     nextFilterID(filters),
			Places: slices.Clone(entities.FilterPlaces),
			Action: entities.FilterActionWarn,
			Words:  []entities.FilterWord{},
			Posts:  []int64{},
		}
		if req.PostID > 0 {
			filter.Posts = append(filter.Posts, req.PostID)
		}
	} else {
		if at = filterAt(filters, req.FilterID); at < 0 {
			return c.NoContent(http.StatusNotFound)
		}
		filter = filters[at]
	}

	if req.Name != nil {
		filter.Name = *req.Name
	}
	if req.Words != nil {
		filter.Words = make([]entities.FilterWord, 0, len(*req.Words))
		for _, word := range *req.Words {
			filter.Words = append(filter.Words, entities.FilterWord{Text: word.Text, WholeWord: word.WholeWord})
		}
	}
	if req.Places != nil {
		filter.Places = *req.Places
	}
	if req.Action != nil {
		filter.Action = *req.Action
	}
	if req.EndsIn != nil {
		switch {
		case *req.EndsIn == 0:
			filter.EndsAt = nil
		case entities.IsFilterEnd(*req.EndsIn):
			ends := now().Add(time.Duration(*req.EndsIn) * time.Second).Truncate(time.Second)
			filter.EndsAt = &ends
		default:
			return refuseFilter(c, ErrWordFilterInvalid, "it ends after 30 minutes, an hour, 6 hours, 12 hours, a day or a week, or never")
		}
	}
	if wrong := entities.CleanWordFilter(&filter); wrong != "" {
		return refuseFilter(c, ErrWordFilterInvalid, wrong)
	}

	if adding {
		filters = append(filters, filter)
	} else {
		filters[at] = filter
	}
	if _, err := h.Srv.ActorsGRPC.SaveWordFilters(viewer.ID, filters); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if adding {
		return c.JSON(http.StatusCreated, filter)
	}
	return c.JSON(http.StatusOK, filter)
}

// DeleteWordFilter takes a filter away.
//
// DELETE /people/:id/word-filters/:filter_id
func (h *personHandler) DeleteWordFilter(c echo.Context) error {
	req := &requests.PersonWordFilterRequest{}
	if err := c.Bind(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	viewer := getViewer(c)
	if viewer == nil || viewer.ID != req.ID {
		return c.NoContent(http.StatusForbidden)
	}

	filters, err := h.Srv.ActorsGRPC.ReadWordFilters(viewer.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	at := filterAt(filters, req.FilterID)
	if at < 0 {
		return c.NoContent(http.StatusNotFound)
	}
	if _, err := h.Srv.ActorsGRPC.SaveWordFilters(viewer.ID, slices.Delete(filters, at, at+1)); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.NoContent(http.StatusNoContent)
}

// AddWordFilterPost adds a post to a filter, which then matches it
// whatever it says: Filter this post, in a post's menu.
//
// POST /people/:id/word-filters/:filter_id/posts
func (h *personHandler) AddWordFilterPost(c echo.Context) error {
	return h.editWordFilterPost(c, true)
}

// DeleteWordFilterPost takes a post out of a filter.
//
// DELETE /people/:id/word-filters/:filter_id/posts/:post_id
func (h *personHandler) DeleteWordFilterPost(c echo.Context) error {
	return h.editWordFilterPost(c, false)
}

func (h *personHandler) editWordFilterPost(c echo.Context, adding bool) error {
	req := &requests.PersonWordFilterPostRequest{}
	if err := c.Bind(req); err != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	viewer := getViewer(c)
	if viewer == nil || viewer.ID != req.ID {
		return c.NoContent(http.StatusForbidden)
	}
	if req.PostID <= 0 {
		return refuseFilter(c, ErrWordFilterInvalid, "a post is needed")
	}

	filters, err := h.Srv.ActorsGRPC.ReadWordFilters(viewer.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	at := filterAt(filters, req.FilterID)
	if at < 0 {
		return c.NoContent(http.StatusNotFound)
	}

	filter := &filters[at]
	has := slices.Contains(filter.Posts, req.PostID)
	switch {
	case adding && has, !adding && !has:
		return c.JSON(http.StatusOK, filter)
	case adding && len(filter.Posts) >= entities.FilterPostsMost:
		return refuseFilter(c, ErrWordFiltersFull, "10 posts in a filter at most")
	case adding:
		filter.Posts = append(filter.Posts, req.PostID)
	default:
		filter.Posts = slices.DeleteFunc(filter.Posts, func(id int64) bool { return id == req.PostID })
		if len(filter.Words) == 0 && len(filter.Posts) == 0 {
			return refuseFilter(c, ErrWordFilterInvalid, "a filter needs a word or phrase, or a post: delete it instead")
		}
	}

	if _, err := h.Srv.ActorsGRPC.SaveWordFilters(viewer.ID, filters); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, filter)
}

// filterAt is where a filter is among a person's, or -1.
func filterAt(filters []entities.WordFilter, id int64) int {
	return slices.IndexFunc(filters, func(f entities.WordFilter) bool { return f.ID == id })
}

// nextFilterID is a number none of a person's filters has had lately: one
// more than the highest.
func nextFilterID(filters []entities.WordFilter) int64 {
	var highest int64
	for _, f := range filters {
		highest = max(highest, f.ID)
	}
	return highest + 1
}
