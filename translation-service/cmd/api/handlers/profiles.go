package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"translation/pieces"
	"translation/providers"

	libs_constants "anahita-libs/constants"
	libs_services "anahita-libs/data/services"
	"anahita-libs/language"
	"anahita-libs/permissions"
	"anahita-libs/ratelimit"

	"github.com/labstack/echo/v4"
)

// Translating a profile's About text, and telling which language a post or a
// profile is in (roadmap row 255 of anahita-web,
// plans/profile-translation.md). A profile from another server says no
// language, nor do many posts from there: it is detected, and Translate is
// offered where it is known.

// TranslateProfileRequest asks for a profile's About text in a language.
type TranslateProfileRequest struct {
	// The profile: a person, a group, an event or a channel, from here or
	// from another server.
	ProfileID int64 `json:"profile_id" validate:"required,min=1"`
	// The language wanted, as a language tag: `en`, `fr-CA`, `pt-BR`.
	Language string `json:"language" validate:"required,max=12"`
}

// ProfileTranslation is a profile's About text in another language.
type ProfileTranslation struct {
	// The profile translated.
	ProfileID int64 `json:"profile_id"`
	// The language it is in now, as it was asked for.
	Language string `json:"language"`
	// The language its About text is in, as detected, or its owner's own.
	From string `json:"from"`
	// What translated it: `bergamot` or `deepl`, to be said under it.
	Provider string `json:"provider"`
	// The About text, in Markdown as the profile's own is.
	Content string `json:"content"`
}

// TranslateProfile answers with a profile's About text in the language asked
// for.
func (h *translationsHandler) TranslateProfile(c echo.Context) error {
	viewer, status := whoAsks(c)
	if status != 0 {
		return c.NoContent(status)
	}
	req := &TranslateProfileRequest{}
	if err := c.Bind(req); err != nil || c.Validate(req) != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	to, ok := language.Normalize(req.Language)
	if !ok || to == language.Undetermined {
		return refuse(c, http.StatusBadRequest, "language_invalid", "The language is not a language tag.")
	}

	// A profile the reader may not see, or one they see only the name and
	// picture of, is one there is none of.
	if !permissions.CanReadByID(h.Srv.GraphNodeGRPC, req.ProfileID, viewer) {
		return c.NoContent(http.StatusNotFound)
	}
	profile, err := h.Srv.GraphNodeGRPC.Read(req.ProfileID)
	if err != nil || profile == nil || !strings.HasPrefix(profile.Type, libs_constants.NodeActorPrefixEntityType) {
		return c.NoContent(http.StatusNotFound)
	}

	from, refused := h.fromTo(c, profile, to)
	if refused != nil {
		return refused()
	}

	key := fmt.Sprintf("translation:profile:%d:%d:%d:%s", keptVersion, profile.ID, profile.UpdatedAt.Unix(), to)
	translation := &ProfileTranslation{}
	if h.found(key, translation) {
		return c.JSON(http.StatusOK, translation)
	}
	if ratelimit.Exceeded(h.Limiter, "translate", fmt.Sprint(viewer.ID), translateLimit) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	body := pieces.Markdown(profile.Body)
	if len(body.Texts) == 0 {
		return failed(c, providers.ErrPair)
	}
	translated, err := h.Translator.Translate(c.Request().Context(), body.Texts, from, to, h.openToEverybody(profile.ID))
	if err != nil {
		return failed(c, err)
	}
	translation = &ProfileTranslation{
		ProfileID: profile.ID,
		Language:  to,
		From:      from,
		Provider:  translated.Provider,
		Content:   body.Rebuild(translated.Texts),
	}
	h.keep(key, translation)
	return c.JSON(http.StatusOK, translation)
}

// mostDetected is the most posts and profiles asked about at once: a page
// of a list.
const mostDetected = 50

// How many lists one person may ask about in a minute: a page of profiles
// or posts is one.
var detectLimit = ratelimit.Limit{Max: 60, Window: time.Minute}

// DetectionsRequest names the posts and profiles asked about.
type DetectionsRequest struct {
	// Their ids, separated by commas: at most 50.
	IDs string `query:"ids" validate:"required,max=1000"`
}

// Detection is the language a post's or a profile's words are in.
type Detection struct {
	// The post or the profile.
	ID int64 `json:"id"`
	// Its language, as a language tag without a region: `de`, `ja`.
	Language string `json:"language"`
}

// BrowseDetections answers with the language of each post and profile
// asked about whose language is known: a post's, as its author gave it or
// as detected; a profile's About text, as detected or its owner's own. One
// the reader may not see, or whose language is not known, is left out.
func (h *translationsHandler) BrowseDetections(c echo.Context) error {
	viewer, status := whoAsks(c)
	if status != 0 {
		return c.NoContent(status)
	}
	req := &DetectionsRequest{}
	if err := c.Bind(req); err != nil || c.Validate(req) != nil {
		return c.NoContent(http.StatusBadRequest)
	}
	var ids []int64
	for _, field := range strings.Split(req.IDs, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(field), 10, 64)
		if err != nil || id <= 0 {
			return c.NoContent(http.StatusBadRequest)
		}
		ids = append(ids, id)
	}
	if len(ids) > mostDetected {
		return c.NoContent(http.StatusBadRequest)
	}
	if ratelimit.Exceeded(h.Limiter, "detect", fmt.Sprint(viewer.ID), detectLimit) {
		return c.NoContent(http.StatusTooManyRequests)
	}

	readable, err := permissions.CanReadEach(h.Srv.GraphNodeGRPC, ids, viewer)
	if err != nil {
		return c.NoContent(http.StatusServiceUnavailable)
	}
	var visible []int64
	for _, id := range ids {
		if readable[id] {
			visible = append(visible, id)
		}
	}

	detections := []Detection{}
	if len(visible) == 0 {
		return c.JSON(http.StatusOK, detections)
	}
	nodes, err := h.Srv.GraphNodeGRPC.BatchRead(&libs_services.GraphNodeBatchReadRequest{IDs: visible, Viewer: viewer})
	if err != nil {
		return c.NoContent(http.StatusServiceUnavailable)
	}
	ctx := c.Request().Context()
	for _, node := range nodes {
		if node == nil || len(wordsOf(node)) == 0 {
			continue
		}
		if !strings.HasPrefix(node.Type, libs_constants.NodeActorPrefixEntityType) &&
			!strings.HasPrefix(node.Type, libs_constants.NodeMediumPrefixEntityType) {
			continue
		}
		if found := h.languageOf(ctx, node); found != "" {
			detections = append(detections, Detection{ID: node.ID, Language: providers.Base(found)})
		}
	}
	return c.JSON(http.StatusOK, detections)
}
