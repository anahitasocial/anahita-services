package handlers

import (
	"anahita-libs/constants"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/permissions"
	libs_requests "anahita-libs/requests"
	"anahita-libs/responses"
	"log"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
)

// Saved posts: a person's own list of posts to find again.
//
// PRIVATE. Every route here is about the person asking and nobody else:
// there is no way to ask what somebody else saved, or who saved a post, and
// the author of a post is not told that it was. Nothing is counted on the
// post. Served under /bookmarks/, for posts of any kind, a photo included,
// as replies are served under /notes/ whatever they answer.

// bookmarkHandler serves a person's saved posts. It shares the media
// handler's helpers, as notes and articles do.
type bookmarkHandler struct {
	*mediumHandler
}

// NewBookmarkHandler makes the handler of saved posts.
func NewBookmarkHandler(env *Env) *bookmarkHandler {
	return &bookmarkHandler{NewMediumHandler(env)}
}

type SavedBrowseRequest struct {
	// How many to pass over.
	Offset uint64 `query:"start"`
	// The most to send: up to 100.
	Limit uint64 `query:"limit" validate:"omitempty,max=100"`
}

// Browse returns what the viewer saved, most recently saved first.
//
// GET /bookmarks/
//
// As the viewer may see each post now. One saved while it was public and
// since made private, or whose author has since blocked them, is left out:
// saving a post does not keep it open. It comes back if it is opened again.
func (h *bookmarkHandler) Browse(c echo.Context) error {
	var (
		req    = &SavedBrowseRequest{Limit: constants.RequestLimitDefault}
		viewer = getViewer(c)
	)

	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	resp := &responses.List[*responses.MediumNodeItem]{Data: []*responses.MediumNodeItem{}}
	req.Limit = libs_requests.PageSize(req.Limit)
	resp.Pagination.Limit = req.Limit
	resp.Pagination.Offset = req.Offset

	media, total, err := h.Srv.MediaGRPC.BrowseSaved(req.Limit, req.Offset, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	resp.Pagination.Total = total

	for _, medium := range media {
		if err = h.onAfterFetched(c, medium); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}

	an_handlers.SetDownloadFlags(media, viewer)
	batchPresignPaths(h.Env, media)

	mediaResp := &responses.MediumNodeResponse{}
	resp.Data = mediaResp.MapMediumNodeItems(media)

	return c.JSON(http.StatusOK, resp)
}

// Add saves a post for the viewer, and Delete takes it out of what they
// saved.
//
// PUT and DELETE /bookmarks/:id
//
// Saving needs the post to be one the viewer may see. Taking one out does
// not: somebody can always clear out their own list, whatever has become of
// the post since.
func (h *bookmarkHandler) Add(c echo.Context) error {
	return h.setSaved(c, true)
}

func (h *bookmarkHandler) Delete(c echo.Context) error {
	return h.setSaved(c, false)
}

func (h *bookmarkHandler) setSaved(c echo.Context, saved bool) error {
	viewer := getViewer(c)

	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.NoContent(http.StatusBadRequest)
	}

	// Asked of the gate, not of the read, which hands a post to anybody.
	if saved && !permissions.CanReadByID(h.Srv.GraphNodeGRPC, id, viewer) {
		return c.NoContent(http.StatusNotFound)
	}

	if err := h.Srv.MediaGRPC.EditSaved(id, saved, viewer); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	return c.JSON(http.StatusOK, SavedAnswer{ID: id, IsSavedByViewer: saved})
}
