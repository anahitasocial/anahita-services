package handlers

import (
	"log"
	"net/http"

	an_handlers "anahita-libs/handlers"
	"message/constants"

	"github.com/labstack/echo/v4"
)

type SettingsHandler struct {
	*Env
}

// Read is who may message the viewer.
func (h *SettingsHandler) Read(c echo.Context) error {
	viewer := getViewer(c)
	allow, err := h.Settings.Allow(c.Request().Context(), viewer.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, SettingsResponse{Allow: allow, Choices: constants.Allows})
}

// Edit chooses who may message the viewer. Conversations they are in
// already stay as they are.
func (h *SettingsHandler) Edit(c echo.Context) error {
	viewer := getViewer(c)
	req := &SettingsEditRequest{}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}
	if err := h.Settings.Edit(c.Request().Context(), viewer.ID, req.Allow); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, SettingsResponse{Allow: req.Allow, Choices: constants.Allows})
}
