package handlers

import (
	an_constants "anahita-libs/constants"
	"anahita-libs/data/entities"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/permissions"
	"anahita-libs/policy"
	"anahita-libs/requests"
	"anahita-libs/responses"
	"log"
	"net/http"

	"github.com/labstack/echo/v4"
)

// Edit updates the access of a group
func (h *groupHandler) EditAccess(c echo.Context) error {
	var (
		req    = requests.NewActorRequest().EditAccess
		viewer = getViewer(c)
	)

	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	actor, err := h.Srv.ActorsGRPC.ReadOfType(req.ID, h.nodeType, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	actorAccessCtx, err := h.getActorAccessContext(actor, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.Perms.Actors.CanEdit(actorAccessCtx); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	// A group made of a chat stays private: making it public asks its
	// followers' consent, which no workflow asks yet (plans/done/direct-messages.md,
	// Part 3, item 17).
	if permissions.FromChat(actor.Meta) && req.Access != an_constants.AnahitaAccessFollowers {
		return c.JSON(http.StatusForbidden, responses.Refusal{Error: permissions.ChatArchiveRefusal})
	}

	// An installation that allows nothing new to be public does not let a
	// profile be made public either. One that already is may stay so.
	if !policy.MayChangeAccess(actor.Access, req.Access) {
		log.Printf("refused: this installation does not allow a profile to be made %q", req.Access)
		return an_handlers.RefuseAccess(c, policy.Allowed([]string{
			an_constants.AnahitaAccessPublic, an_constants.AnahitaAccessRegistered,
			an_constants.AnahitaAccessFollowers, an_constants.AnahitaAccessAdmins,
		}))
	}

	actor.AllowFollowRequest = req.AllowFollowRequest
	actor.Access = an_handlers.DetermineActorNodeAccess(req.Access)

	// Changing access is a modification, and the edit validator requires a
	// modifier. See person_access.go for what its absence did.
	actor.ModifiedBy = viewer.ID
	if actor, err = h.Srv.ActorsGRPC.Edit(actor, viewer); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	if err = h.onAfterFetched(c, actor); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	actorResp := &responses.ActorResponse{}
	resp := actorResp.MapNode(actor)

	return c.JSON(http.StatusOK, resp)
}

// getActorAccessContext retrieves the ActorAccessContext for the given Viewer
func (h *groupHandler) getActorAccessContext(actor *entities.AnahitaNode, viewer *entities.Viewer) (*permissions.ActorAccessContext, error) {
	var (
		err error
		ctx *permissions.ActorAccessContext
	)

	ctx = &permissions.ActorAccessContext{
		Viewer: viewer,
		Actor:  actor,

		// Set here rather than at the one call site that needs it, so no
		// future caller of CanAdd can forget: left empty the level ranks
		// above every person type and nobody may create anything. Resolved
		// through the config getter, so the default is already applied.
		//
		// Which setting depends on what this handler serves: making a
		// group and making an event are asked separately.
		CreateLevel: h.createLevel(),
	}

	ctx.ActorViewerRel, err = h.Srv.SocialgraphGRPC.Read(actor.ID, viewer.ID)
	if err != nil {
		return nil, err
	}

	return ctx, nil
}

// kind is the kind this handler serves, as instance.json names it.
func (h *groupHandler) kind() string {
	switch h.nodeType {
	case an_constants.NodeActorEventEntityType:
		return "event"
	case an_constants.NodeActorChannelEntityType:
		return "channel"
	}
	return "group"
}

// createLevel is the least role that may make an actor of the kind this
// handler serves: GROUPS_FROM for a group, EVENTS_FROM for an event.
func (h *groupHandler) createLevel() string {
	if h.nodeType == an_constants.NodeActorEventEntityType {
		return h.Config.GetEventsFrom()
	}
	if h.nodeType == an_constants.NodeActorChannelEntityType {
		return h.Config.GetChannelsFrom()
	}

	return h.Config.GetGroupsFrom()
}
