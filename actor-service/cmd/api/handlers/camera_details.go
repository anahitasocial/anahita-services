package handlers

import (
	"actor/responses"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/requests"
	"log"
	"net/http"

	"github.com/labstack/echo/v4"
)

// Whether a person shares how their photos were taken (roadmap row 192 of
// anahita-web, docs/photos.md, "Camera details"): the camera and lens,
// focal length, aperture, shutter, ISO, flash and when, read from every
// photo as it is uploaded and kept beside it. Off until they turn it on;
// while it is off, nothing of them is shown or sent. A route of its own,
// as search engines have, so that a form editing something else cannot
// change it.

// EditCameraDetails sets it: PATCH /people/:id/camera-details.
func (h *personHandler) EditCameraDetails(c echo.Context) error {
	var (
		req    = &requests.PersonEditCameraDetailsRequest{}
		viewer = getViewer(c)
	)
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	person, err := h.fetchPerson(c, req.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}
	ctx, err := h.getActorAccessContext(person, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.Perms.People.CanEdit(ctx); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	person.CameraDetails = req.CameraDetails
	person.ModifiedBy = viewer.ID
	if _, err = h.Srv.ActorsGRPC.Edit(&person.AnahitaNode, viewer); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	person, err = h.fetchPerson(c, req.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}
	return c.JSON(http.StatusOK, responses.NewPersonResponse(viewer).MapNode(person))
}
