package handlers

import (
	"anahita-libs/data/entities"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/permissions"
	"anahita-libs/requests"
	"anahita-libs/responses"
	"log"
	"net/http"

	"github.com/labstack/echo/v4"
)

type mediumHandler struct {
	*Env
}

// NewMediumHandler creates a new medium handler
func NewMediumHandler(env *Env) *mediumHandler {
	return &mediumHandler{
		env,
	}
}

// Read returns a medium by ID
func (h *mediumHandler) Read(c echo.Context) error {
	var (
		req    = requests.NewMediumRequest().Read
		viewer = getViewer(c)
		// Who the viewer is to the post's writer and profile, read once.
		accessCtx *permissions.MediumAccessContext
	)

	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	medium, err := h.Srv.MediaGRPC.Read(req.ID, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	// A reply is read by whoever can read the post at the top of its
	// thread. Judged as a note it would be judged by its author's profile.
	if medium.RootID > 0 {
		if medium.DeletedAt != nil {
			return c.NoContent(http.StatusGone)
		}
		if _, refused := h.replyRuling(c, medium, viewer, permissions.CanSeeThread); refused != 0 {
			return c.NoContent(refused)
		}
	} else {
		accessCtx, err = h.getMediumAccessContext(medium, viewer)
		if err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
		if ok, err := h.Perms.Medium.CanRead(accessCtx); !ok {
			log.Println(err)
			return c.NoContent(http.StatusForbidden)
		}
	}

	// Out of sight for every reader where the profile it is on has blocked
	// its writer (docs/permissions.md): the graph's own judgement, which the
	// lists use too. 404, as for anything the viewer may not see.
	if !permissions.CanReadByID(h.Srv.GraphNodeGRPC, medium.ID, viewer) {
		return c.NoContent(http.StatusNotFound)
	}

	// With what was read of the viewer and the post's writer above, which
	// is not asked for again (roadmap row 170).
	if err = h.onAfterFetchedWith(c, medium, accessCtx); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	batchPresignPaths(h.Env, []*entities.AnahitaNode{medium})

	mediaResp := &responses.MediumNodeResponse{}
	resp := mediaResp.MapMediumNode(medium)

	return c.JSON(http.StatusOK, resp)
}

func (h *mediumHandler) Delete(c echo.Context) error {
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
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	// A reply can be removed by its author and by whoever looks after the
	// thread it is in, which is not who could remove a note of the author's.
	if medium.RootID > 0 {
		if _, refused := h.replyRuling(c, medium, viewer, permissions.CanDeleteReply); refused != 0 {
			return c.NoContent(refused)
		}
	} else {
		mediumAccessCtx, err := h.getMediumAccessContext(medium, viewer)
		if err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
		if ok, err := h.Perms.Medium.CanDelete(mediumAccessCtx); !ok {
			log.Println(err)
			return c.NoContent(http.StatusForbidden)
		}
	}

	// Why, when an administrator deletes what is not theirs (row 158).
	if !an_handlers.TakeModeration(viewer, req.Moderation) {
		return an_handlers.RefuseReason(c)
	}

	if err = h.Srv.MediaGRPC.Delete(medium.ID, viewer); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	return c.NoContent(http.StatusOK)
}

// onAfterFetched says what the viewer may do with a post just read.
func (h *mediumHandler) onAfterFetched(c echo.Context, item *entities.AnahitaNode) error {
	return h.onAfterFetchedWith(c, item, nil)
}

// onAfterFetchedWith is onAfterFetched given the post's access context where
// it was read already, or nil to read it.
func (h *mediumHandler) onAfterFetchedWith(c echo.Context, item *entities.AnahitaNode, known *permissions.MediumAccessContext) error {
	var (
		err    error
		viewer = getViewer(c)
	)

	// A note that quotes a post is sent that post, as this viewer may see
	// it.
	h.setQuotes([]*entities.AnahitaNode{item}, viewer)

	// A reply's answers come from its thread, not from its author's
	// profile. If the thread cannot be read it is left with none, which
	// shows no controls.
	if item.RootID > 0 {
		if thread, err := h.thread(c, item.RootID, viewer); err == nil {
			setReplyFlags(thread, item)
			an_handlers.SetThreadWrittenBy(h.Srv.ActorsGRPC, thread, []*entities.AnahitaNode{item})
			// What it is a reply to, for a page that shows the reply on
			// its own. Only to somebody who may see the thread.
			if permissions.CanSeeThread(thread) {
				item.Root = thread.Root
				// With the profile the thread is on, whose picture has to
				// be made ready like any other.
				batchPresignPaths(h.Env, []*entities.AnahitaNode{thread.Root})
			}
		}
		return nil
	}

	mediumAccessCtx := known
	if mediumAccessCtx == nil {
		if mediumAccessCtx, err = an_handlers.RequestAccessContext(c, h.Srv.SocialgraphGRPC, item, viewer); err != nil {
			return err
		}
	}

	// Not a channel's own note, which follows its site.
	item.Authorized.Edit, _ = h.Perms.Medium.CanEdit(mediumAccessCtx)
	item.Authorized.Edit = item.Authorized.Edit && !permissions.IsChannelFeedItem(item)
	// Who it may be shown to, for whoever may change that: the rule the
	// change-access route enforces, so the web app offers only audiences
	// that will be accepted.
	if item.Authorized.Edit {
		item.Authorized.Audiences = permissions.MediumAudiences(mediumAccessCtx)
		// A chat's kept messages: who may see them is not offered.
		if permissions.IsChatArchive(item) {
			item.Authorized.Audiences = nil
		}
	}
	item.Authorized.Delete, _ = h.Perms.Medium.CanDelete(mediumAccessCtx)
	item.Authorized.Administration, _ = h.Perms.Medium.CanAdministrate(mediumAccessCtx)

	// Who may comment on and like it, so the web app shows only the
	// buttons that will work.
	an_handlers.SetPostFlags(c, h.Srv.ActorsGRPC, item, viewer, mediumAccessCtx.OwnerViewerRel)

	return err
}
