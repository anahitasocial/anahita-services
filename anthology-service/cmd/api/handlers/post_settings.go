package handlers

import (
	"log"
	"net/http"

	"anahita-libs/data/entities"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/permissions"
	"anahita-libs/responses"

	"github.com/labstack/echo/v4"
)

// The settings of a collection, each on a route of its own: who may see
// it, who may reply, who may quote it, its content warning and its pin.
// The same for every kind of post, in anahita-libs/handlers
// (PostSettings).

func (h *collectionHandler) settings() an_handlers.PostSettings {
	return an_handlers.PostSettings{
		Media:       h.Srv.MediaGRPC,
		Socialgraph: h.Srv.SocialgraphGRPC,
		Perms:       h.Perms.Media,
		Thread: an_handlers.ThreadReaders{
			Media:       h.Srv.MediaGRPC,
			Actors:      h.Srv.ActorsGRPC,
			Socialgraph: h.Srv.SocialgraphGRPC,
		},
		Answer: h.answerPost,
	}
}

func (h *collectionHandler) EditAccess(c echo.Context) error { return h.settings().EditAccess(c) }
func (h *collectionHandler) EditCommentStatus(c echo.Context) error {
	return h.settings().EditCommentStatus(c)
}
func (h *collectionHandler) EditReplyAccess(c echo.Context) error {
	return h.settings().EditReplyAccess(c)
}
func (h *collectionHandler) EditQuotePolicy(c echo.Context) error {
	return h.settings().EditQuotePolicy(c)
}
func (h *collectionHandler) EditWarning(c echo.Context) error { return h.settings().EditWarning(c) }
func (h *collectionHandler) Pin(c echo.Context) error         { return h.settings().Pin(c) }
func (h *collectionHandler) Unpin(c echo.Context) error       { return h.settings().Unpin(c) }

// answerPost answers with a collection: what the viewer may do with it,
// and its cover signed.
func (h *collectionHandler) answerPost(c echo.Context, post *entities.AnahitaNode) error {
	if err := h.onAfterFetched(c, post); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	batchPresignPaths(h.Env, []*entities.AnahitaNode{post})
	return c.JSON(http.StatusOK, (&responses.MediumNodeResponse{}).MapMediumNode(post))
}

// getMediumAccessContext is who the viewer is to a post's owner and author.
func (h *collectionHandler) getMediumAccessContext(post *entities.AnahitaNode, viewer *entities.Viewer) (*permissions.MediumAccessContext, error) {
	return an_handlers.AccessContext(h.Srv.SocialgraphGRPC, post, viewer)
}
