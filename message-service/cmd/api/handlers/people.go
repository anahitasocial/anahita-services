package handlers

import (
	"net/http"

	an_handlers "anahita-libs/handlers"

	"github.com/labstack/echo/v4"
)

// PersonHandler answers what the viewer may do with one person in
// messages: for a profile to offer Message only where writing is let.
type PersonHandler struct {
	*Env
}

// Read is whether the viewer may write to a person: in a chat, or asking
// as a request. Never which choice they made. No, for the viewer
// themselves, a block either way, somebody who takes no messages, one who
// is not a person here or on the fediverse, somebody from elsewhere
// while the viewer has the fediverse off, and somebody on Bluesky whom
// Bluesky does not let the viewer's own account write to, or while it
// has none that allows messages.
func (h *PersonHandler) Read(c echo.Context) error {
	viewer := getViewer(c)
	req := &PersonRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	if req.ID == viewer.ID {
		return c.JSON(http.StatusOK, PersonResponse{})
	}
	ctx := c.Request().Context()
	_, _, bluesky, status, _ := h.place(ctx, []int64{req.ID}, []int64{viewer.ID}, viewer)
	if status == http.StatusInternalServerError {
		return c.NoContent(status)
	}
	// Somebody on Bluesky, if Bluesky lets the viewer's account write to
	// them.
	if status == 0 && bluesky != 0 {
		convo, status, _ := h.blueskyConvo(ctx, viewer.ID, bluesky, false)
		return c.JSON(http.StatusOK, PersonResponse{May: status == 0 && convo.Refused == ""})
	}
	return c.JSON(http.StatusOK, PersonResponse{May: status == 0})
}
