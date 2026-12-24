package handlers

import (
	"anahita-libs/federation"
	"anahita-libs/moderation"
	"anahita-libs/responses"
	"log"
	"net/http"
	"strconv"
	"strings"

	"activitypub/data/repositories"

	"github.com/labstack/echo/v4"
)

// The servers this installation will have nothing to do with, and those it
// limits (roadmap row 210 of anahita-web): a limited server's posts reach
// only those who follow its profiles, and a follow from it waits for
// approval.
//
// A list kept by super administrators, with the other settings that are
// the whole installation's: refusing a server is a choice made for
// everybody on it, not a decision about one report. A server on it is not
// listened to (what it
// sends is refused before its key is even fetched), is sent nothing, and
// nobody on it can be looked up. A name covers every name under it.
//
// Refusing a server does not remove what already came from it: people from
// it who are kept here stay, and so do their posts and the follows between
// them and people here; nothing more arrives and nothing more is sent.
// Removing them is done one by one, as any post or person is removed.

type BlockRequest struct {
	// The server's name, or an address or a handle on it.
	Domain string `json:"domain"`
	// `refuse`, unless `limit` is said.
	Severity string `json:"severity"`
	// Why it is refused or limited.
	Reason string `json:"reason"`
}

// How many of the list are sent at once, asked for or not.
const (
	blocksPage    = 50
	blocksPageMax = 200
)

// BrowseBlocks lists the servers that are refused, a page at a time, by
// name: `q` narrows it to the names and reasons it is found in, `limit`
// and `offset` say which page.
func (h *Handlers) BrowseBlocks(c echo.Context) error {
	if !getViewer(c).IsSuperAdmin() {
		return c.NoContent(http.StatusForbidden)
	}

	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	if limit < 1 || limit > blocksPageMax {
		limit = blocksPage
	}
	offset, _ := strconv.Atoi(c.QueryParam("start"))
	if offset < 0 {
		offset = 0
	}

	blocks, total, err := h.Blocks.Browse(c.QueryParam("q"), limit, offset)
	if err != nil {
		log.Println("activitypub blocks:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	return c.JSON(http.StatusOK, responses.List[*federation.DomainBlock]{
		Data: blocks,
		Pagination: responses.Pagination{
			Total:  uint64(total),
			Limit:  uint64(limit),
			Offset: uint64(offset),
		},
	})
}

// AddBlock refuses or limits a server, or changes which, or why.
func (h *Handlers) AddBlock(c echo.Context) error {
	viewer := getViewer(c)
	if !viewer.IsSuperAdmin() {
		return c.NoContent(http.StatusForbidden)
	}

	req := &BlockRequest{}
	if err := c.Bind(req); err != nil {
		return refuse(c, http.StatusBadRequest, "domain_required")
	}

	domain := repositories.CleanDomain(req.Domain)
	if !federation.IsDomainName(domain) {
		return refuse(c, http.StatusBadRequest, "domain_unreadable")
	}
	// Not this installation itself, by either of its names.
	if h.isOurDomain(domain) {
		return refuse(c, http.StatusBadRequest, "domain_is_here")
	}

	severity := strings.TrimSpace(req.Severity)
	if severity == "" {
		severity = federation.SeverityRefuse
	}
	if !federation.IsSeverity(severity) {
		return refuse(c, http.StatusBadRequest, "severity_unknown")
	}

	reason := cut(strings.TrimSpace(req.Reason), 500)

	block := &repositories.DomainBlock{Domain: domain, Severity: severity, Reason: reason, CreatedBy: viewer.ID}
	if err := h.Blocks.Add(block); err != nil {
		log.Println("activitypub blocks:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	action := moderation.ServerRefused
	if severity == federation.SeverityLimit {
		action = moderation.ServerLimited
	}
	details := map[string]any{}
	if reason != "" {
		details["reason"] = reason
	}
	h.serverLogged(viewer.ID, action, domain, details)
	return c.JSON(http.StatusCreated, block)
}

// DeleteBlock stops refusing or limiting a server.
func (h *Handlers) DeleteBlock(c echo.Context) error {
	viewer := getViewer(c)
	if !viewer.IsSuperAdmin() {
		return c.NoContent(http.StatusForbidden)
	}
	domain := repositories.CleanDomain(c.Param("domain"))
	if !federation.IsDomainName(domain) {
		return c.NoContent(http.StatusNotFound)
	}
	if err := h.Blocks.Delete(domain); err != nil {
		log.Println("activitypub blocks:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	h.serverLogged(viewer.ID, moderation.ServerUnrefused, domain, nil)
	return c.NoContent(http.StatusNoContent)
}
