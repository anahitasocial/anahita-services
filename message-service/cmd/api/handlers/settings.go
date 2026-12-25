package handlers

import (
	"log"
	"net/http"

	an_handlers "anahita-libs/handlers"
	"message/constants"
	"message/data/repositories"

	"github.com/labstack/echo/v4"
)

type SettingsHandler struct {
	*Env
}

func settingsResponse(setting repositories.Setting) SettingsResponse {
	return SettingsResponse{Allow: setting.Allow, InDownloads: setting.InDownloads, Choices: constants.Allows}
}

// Read is who may message the viewer, and whether their messages go in
// other people's downloads.
func (h *SettingsHandler) Read(c echo.Context) error {
	viewer := getViewer(c)
	setting, err := h.Settings.Read(c.Request().Context(), viewer.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, settingsResponse(setting))
}

// Edit chooses who may message the viewer, whether their messages go in
// other people's downloads, or both. Conversations they are in already
// stay as they are.
func (h *SettingsHandler) Edit(c echo.Context) error {
	viewer := getViewer(c)
	req := &SettingsEditRequest{}
	if !an_handlers.Bound(c, req) || (req.Allow == "" && req.InDownloads == nil) {
		return c.NoContent(http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	setting, err := h.Settings.Read(ctx, viewer.ID)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if req.Allow != "" {
		setting.Allow = req.Allow
	}
	if req.InDownloads != nil {
		setting.InDownloads = *req.InDownloads
	}
	if err := h.Settings.Edit(ctx, viewer.ID, setting); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	return c.JSON(http.StatusOK, settingsResponse(setting))
}
