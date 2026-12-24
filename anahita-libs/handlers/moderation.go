package handlers

import (
	"net/http"

	"anahita-libs/data/entities"
	"anahita-libs/responses"

	"github.com/labstack/echo/v4"
)

// ErrReasonInvalid is the error a request gets when the reason an
// administrator gave is longer than a reason may be.
const ErrReasonInvalid = "reason_invalid"

// TakeModeration puts on the viewer why they do what the request does
// (roadmap row 158), for the graph to write in the moderation log. It says
// false, and nothing is put, when the reason or the rule is too long. Only
// an administrator's reason is kept: anybody else's is dropped.
func TakeModeration(viewer *entities.Viewer, why entities.Moderation) bool {
	why, ok := why.Clean()
	if !ok {
		return false
	}
	if viewer != nil && viewer.IsAdminOrSuperAdmin() {
		viewer.Moderation = why
	}
	return true
}

// RefuseReason answers a request whose reason is too long: 400.
func RefuseReason(c echo.Context) error {
	return c.JSON(http.StatusBadRequest, responses.Refusal{
		Error:       ErrReasonInvalid,
		Description: "reason may be up to 1,000 characters, and rule up to 100",
	})
}
