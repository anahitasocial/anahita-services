package handlers

import (
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/handlers"
	"anahita-libs/permissions"
	"anahita-libs/requests"
	"anahita-libs/responses"
	"anahita-libs/videos"
	"log"
	"net/http"
	"video/constants"

	"github.com/gosimple/slug"
	"github.com/labstack/echo/v4"
)

type videoHandler struct {
	*Env
}

// NewVideoHandler creates a new video handler
func NewVideoHandler(env *Env) *videoHandler {
	return &videoHandler{
		env,
	}
}

// Browse returns a list of video
func (h *videoHandler) Browse(c echo.Context) error {
	var (
		err    error
		req    = requests.NewMediumRequest().Browse
		gReq   = services.NewMediaGRPCRequest().Browse
		viewer = getViewer(c)
	)

	if ok, err := h.Perms.Media.CanBrowse(viewer); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	if !handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	type Response struct {
		Data       []*responses.MediumNodeItem `json:"data"`
		Pagination responses.Pagination        `json:"pagination"`
	}
	resp := &Response{}
	req.Limit = requests.PageSize(req.Limit)
	resp.Pagination.Limit = req.Limit
	resp.Pagination.Offset = req.Offset

	// A profile's audio posts with ?type=audio (roadmap row 137); its
	// videos otherwise.
	gReq.Types = []string{constants.NodeMediumVideoType}
	if c.QueryParam("type") == videos.KindAudio {
		gReq.Types = []string{constants.NodeMediumAudioType}
	}
	gReq.Offset = req.Offset
	gReq.Limit = req.Limit
	gReq.Ordering = req.Ordering
	gReq.Direction = req.Direction
	gReq.Disabled = req.Disabled
	gReq.OwnerID = req.OwnerID
	// The viewer's own media library: all their own, with what they put up
	// from inside the article editor, which no other list holds.
	if req.Library {
		if viewer.ID <= 0 {
			return c.NoContent(http.StatusForbidden)
		}
		gReq.OwnerID = viewer.ID
		gReq.Library = true
	}
	if err := c.Validate(gReq); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	resp.Pagination.Total, err = h.Srv.MediaGRPC.Count(gReq, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	gReq.Place = entities.ListPlace(gReq.OwnerID)
	nodes, err := h.Srv.MediaGRPC.Browse(gReq, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if len(nodes) == 0 {
		return c.JSON(http.StatusOK, resp)
	}

	for _, node := range nodes {
		if err = h.onAfterFetched(c, node); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}

	batchPresignPaths(h.Env, nodes)
	// What the viewer may do with each, as a post's own page says.
	handlers.SetListPostFlags(c, h.Srv.ActorsGRPC, h.Srv.SocialgraphGRPC, nodes, viewer)

	mediaResp := &responses.MediumNodeResponse{}
	resp.Data = mediaResp.MapMediumNodeItems(nodes)

	return c.JSON(http.StatusOK, resp)
}

// Read returns a video
func (h *videoHandler) Read(c echo.Context) error {
	var (
		req    = requests.NewMediumRequest().Read
		viewer = getViewer(c)
	)

	if !handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	medium, err := h.Srv.MediaGRPC.Read(req.ID, viewer)
	if err != nil || medium == nil || !videos.IsOurs(medium.Type) {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	mediumAccessCtx, err := h.getMediumAccessContext(medium, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.mayRead(c, medium, viewer, mediumAccessCtx); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	// Out of sight for every reader where the profile it is on has blocked
	// its writer (docs/permissions.md): the graph's own judgement, which the
	// lists use too. 404, as for anything the viewer may not see.
	if !permissions.CanReadByID(h.Srv.GraphNodeGRPC, medium.ID, viewer) {
		return c.NoContent(http.StatusNotFound)
	}

	if err = h.onAfterFetched(c, medium); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	batchPresignPaths(h.Env, []*entities.AnahitaNode{medium})

	mediaResp := &responses.MediumNodeResponse{}
	resp := mediaResp.MapMediumNode(medium)

	return c.JSON(http.StatusOK, resp)
}

// VideoEditRequest changes what a video post says: its title and its
// words, both optional, since the video is the post.
type VideoEditRequest struct {
	// The post's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// Its title, if it has one.
	Title string `json:"title" form:"title" validate:"omitempty,max=100"`
	// Its words, as Markdown. Up to 500 characters, a link counted as 23.
	Content string `json:"content" form:"content" validate:"omitempty,max=8000,post_length"`
	// The language it is written in, as a BCP 47 tag.
	Language string `json:"language" form:"language" validate:"omitempty,max=12"`
	// An audio album's recordings' names, in order, one for each, none
	// empty (anahita-web row 205). Left out, they stay as they are; the
	// recordings themselves are final.
	Recordings []string `json:"recordings" validate:"omitempty,max=20,dive,max=255"`
}

// Edit updates a video
func (h *videoHandler) Edit(c echo.Context) error {
	var (
		req    = &VideoEditRequest{}
		viewer = getViewer(c)
	)

	if !handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	medium, err := h.Srv.MediaGRPC.Read(req.ID, viewer)
	if err != nil || medium == nil || !videos.IsOurs(medium.Type) {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	mediumAccessCtx, err := h.getMediumAccessContext(medium, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.mayEdit(c, medium, viewer, mediumAccessCtx); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	if len(req.Recordings) > 0 {
		renamed, ok := videos.RenameAlbum(medium.Meta, req.Recordings)
		if !ok {
			return c.NoContent(http.StatusBadRequest)
		}
		medium.Meta = renamed
	}

	medium.Name = req.Title
	medium.Alias = slug.Make(medium.Name)
	medium.Body = req.Content
	// No longer than its profile's posts may be: 300 where it has a
	// Bluesky account connected, whoever it is for (anahita-web row 224).
	if limit := handlers.TooLong(c.Request().Context(), h.Limits, medium, medium.Body); limit > 0 {
		return handlers.RefuseTooLong(c, limit)
	}

	// The language the author says it is written in. Not saying is not an
	// error; a tag that is not one is.
	if language, valid := handlers.RequestLanguage(req.Language); !valid {
		return handlers.RefuseLanguage(c)
	} else if language != "" {
		medium.Language = language
	}
	medium.ModifiedBy = viewer.ID
	medium, err = h.Srv.MediaGRPC.Edit(medium, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	if err = h.onAfterFetched(c, medium); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	batchPresignPaths(h.Env, []*entities.AnahitaNode{medium})

	mediaResp := &responses.MediumNodeResponse{}
	resp := mediaResp.MapMediumNode(medium)

	return c.JSON(http.StatusOK, resp)
}

// Delete removes a video
func (h *videoHandler) Delete(c echo.Context) error {
	var (
		err    error
		req    = requests.NewMediumRequest().Delete
		viewer = getViewer(c)
	)

	if err = c.Bind(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	if err = c.Validate(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	medium, err := h.Srv.MediaGRPC.Read(req.ID, viewer)
	if err != nil || medium == nil || !videos.IsOurs(medium.Type) {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	mediumAccessCtx, err := h.getMediumAccessContext(medium, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.mayDelete(c, medium, viewer, mediumAccessCtx); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	// Its files, a video's or an audio post's, read before the post goes:
	// afterwards nothing says which they were.
	files := videos.FilesOf(medium.Meta)

	// Why, when an administrator deletes what is not theirs (row 158).
	if !handlers.TakeModeration(viewer, req.Moderation) {
		return handlers.RefuseReason(c)
	}

	held, err := h.Srv.MediaGRPC.DeleteOrHold(medium.ID, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	// Held, an administrator having deleted it, its files stay until it is
	// swept, for an appeal to bring back (roadmap row 158 of anahita-web).
	if !held {
		h.deleteStored(files)
	}

	return c.NoContent(http.StatusOK)
}

// onAfterFetched is a callback function that is called after fetching a video
func (h *videoHandler) onAfterFetched(c echo.Context, item *entities.AnahitaNode) error {
	viewer := getViewer(c)

	// A reply: what may be done with it is its thread's to say.
	if item.RootID > 0 {
		if item.Authorized == nil {
			item.Authorized = &entities.AnahitaNodeAuthorized{}
		}
		if thread, err := handlers.Thread(c, h.readers(), item.RootID, viewer); err == nil {
			handlers.SetReplyFlags(thread, item)
			handlers.SetThreadWrittenBy(h.Srv.ActorsGRPC, thread, []*entities.AnahitaNode{item})
		}
		return nil
	}

	mediumAccessCtx, err := handlers.RequestAccessContext(c, h.Srv.SocialgraphGRPC, item, viewer)
	if err != nil {
		return err
	}

	item.Authorized.Edit, _ = h.Perms.Media.CanEdit(mediumAccessCtx)
	// Who it may be shown to, for whoever may change that: the rule the
	// change-access route enforces, so the web app offers only audiences
	// that will be accepted.
	if item.Authorized.Edit {
		item.Authorized.Audiences = permissions.MediumAudiences(mediumAccessCtx)
	}
	item.Authorized.Delete, _ = h.Perms.Media.CanDelete(mediumAccessCtx)
	item.Authorized.Administration, _ = h.Perms.Media.CanAdministrate(mediumAccessCtx)

	// Who may comment on and like it, so the web app shows only the
	// buttons that will work.
	handlers.SetPostFlags(c, h.Srv.ActorsGRPC, item, viewer, mediumAccessCtx.OwnerViewerRel)

	return nil
}
