package handlers

import (
	"log"
	"net/http"

	"anahita-libs/data/entities"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/permissions"
	"anahita-libs/requests"
	"anahita-libs/responses"

	"github.com/labstack/echo/v4"
)

// Publish makes a draft collection one: from now, seen by whoever its
// audience says (decisions 50 and 51, docs/plans/done/collections.md). The graph
// dates it now and tells of it as made: its followers' servers are sent it
// when it is public, and the authors of the posts in it are told then, not
// while it was a draft. Whoever made it alone may.
func (h *CollectionHandler) Publish(c echo.Context) error {
	viewer := getViewer(c)
	req := &requests.MediumPublishRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	collection, status := h.editableCollection(req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	// Somebody else's draft is not there to them.
	if collection.Draft && collection.CreatedBy != viewer.ID {
		return c.NoContent(http.StatusNotFound)
	}
	if !collection.Draft {
		return c.NoContent(http.StatusConflict)
	}

	if req.Access != "" {
		mediumAccessCtx, err := h.getMediumAccessContext(collection, viewer)
		if err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
		if !permissions.IsMediumAudienceAllowed(mediumAccessCtx, req.Access) {
			log.Printf("refused: audience %q is not allowed on this profile", req.Access)
			return an_handlers.RefuseAudience(c, mediumAccessCtx)
		}
		collection.Access = an_handlers.DetermineMediumNodeAccess(req.Access, collection.Owner.Access)
	}

	collection, err := h.publishDraft(collection, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if collection, err = h.Srv.MediaGRPC.Read(collection.ID, viewer); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}
	if err := h.onAfterFetched(c, collection); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	batchPresignPaths(h.Env, []*entities.AnahitaNode{collection})
	return c.JSON(http.StatusOK, (&responses.MediumNodeResponse{}).MapMediumNode(collection))
}

// publishDraft publishes a draft as the viewer, by Publish or at the end
// of a recording that its maker asked to be published when done.
func (h *CollectionHandler) publishDraft(collection *entities.AnahitaNode, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	collection.Draft = false
	collection.ModifiedBy = viewer.ID
	// On a channel, the channel's own from now, written by one of its
	// admins: its writer's while it was a draft, so that they alone saw it.
	an_handlers.OwnPost(collection, viewer.ID)
	return h.Srv.MediaGRPC.Edit(collection, viewer)
}
