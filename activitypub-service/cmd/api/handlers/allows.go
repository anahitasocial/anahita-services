package handlers

import (
	"anahita-libs/federation"
	"anahita-libs/moderation"
	"anahita-libs/responses"
	"log"
	"net/http"
	"strconv"

	"activitypub/data/repositories"

	"github.com/labstack/echo/v4"
)

// Only chosen servers (roadmap row 209 of anahita-web): a list of the
// servers this installation federates with, and a switch, kept by super
// administrators. With the switch on, every server not on the list is
// refused as a refused server is (federation.Blocks.IsBlocked). `bsky.app`
// is Bluesky, as a whole.
//
// The switch cannot be turned on while the list is empty, nor the last
// server taken off while it is on: nobody ends federation by accident.

type AllowRequest struct {
	// The server's name, or an address or a handle on it.
	Domain string `json:"domain"`
}

type OnlyAllowedRequest struct {
	// Whether only the servers on the list are federated with.
	Only bool `json:"only"`
}

// AllowsList is a page of the list, and the switch.
type AllowsList struct {
	responses.List[*federation.DomainAllow]
	// Whether only the servers on the list are federated with.
	Only bool `json:"only"`
}

// BrowseAllows lists the servers allowed, a page at a time, by name, with
// the switch.
func (h *Handlers) BrowseAllows(c echo.Context) error {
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

	allows, total, err := h.Allows.BrowseAllowed(c.QueryParam("q"), limit, offset)
	if err != nil {
		log.Println("activitypub allows:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	only, err := h.Allows.ReadOnlyAllowed()
	if err != nil {
		log.Println("activitypub allows:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	return c.JSON(http.StatusOK, AllowsList{
		List: responses.List[*federation.DomainAllow]{
			Data: allows,
			Pagination: responses.Pagination{
				Total:  uint64(total),
				Limit:  uint64(limit),
				Offset: uint64(offset),
			},
		},
		Only: only,
	})
}

// AddAllow puts a server on the list.
func (h *Handlers) AddAllow(c echo.Context) error {
	viewer := getViewer(c)
	if !viewer.IsSuperAdmin() {
		return c.NoContent(http.StatusForbidden)
	}

	req := &AllowRequest{}
	if err := c.Bind(req); err != nil {
		return refuse(c, http.StatusBadRequest, "domain_required")
	}
	domain := repositories.CleanDomain(req.Domain)
	if !federation.IsDomainName(domain) {
		return refuse(c, http.StatusBadRequest, "domain_unreadable")
	}
	if h.isOurDomain(domain) {
		return refuse(c, http.StatusBadRequest, "domain_is_here")
	}

	allow := &federation.DomainAllow{Domain: domain, CreatedBy: viewer.ID}
	if err := h.Allows.Allow(allow); err != nil {
		log.Println("activitypub allows:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	h.serverLogged(viewer.ID, moderation.ServerAllowed, domain, nil)
	return c.JSON(http.StatusCreated, allow)
}

// DeleteAllow takes a server off the list; not the last while only the
// list is federated with.
func (h *Handlers) DeleteAllow(c echo.Context) error {
	viewer := getViewer(c)
	if !viewer.IsSuperAdmin() {
		return c.NoContent(http.StatusForbidden)
	}
	domain := repositories.CleanDomain(c.Param("domain"))
	if !federation.IsDomainName(domain) {
		return c.NoContent(http.StatusNotFound)
	}

	only, err := h.Allows.ReadOnlyAllowed()
	if err != nil {
		log.Println("activitypub allows:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	if only {
		count, err := h.Allows.CountAllowed()
		if err != nil {
			log.Println("activitypub allows:", err)
			return refuse(c, http.StatusInternalServerError, "unavailable")
		}
		if count <= 1 {
			return refuse(c, http.StatusConflict, "allowlist_last")
		}
	}

	if err := h.Allows.Disallow(domain); err != nil {
		log.Println("activitypub allows:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	h.serverLogged(viewer.ID, moderation.ServerUnallowed, domain, nil)
	return c.NoContent(http.StatusNoContent)
}

// EditOnlyAllowed turns the switch on or off; on only with a server on the
// list.
func (h *Handlers) EditOnlyAllowed(c echo.Context) error {
	viewer := getViewer(c)
	if !viewer.IsSuperAdmin() {
		return c.NoContent(http.StatusForbidden)
	}

	req := &OnlyAllowedRequest{}
	if err := c.Bind(req); err != nil {
		return refuse(c, http.StatusBadRequest, "only_required")
	}
	if req.Only {
		count, err := h.Allows.CountAllowed()
		if err != nil {
			log.Println("activitypub allows:", err)
			return refuse(c, http.StatusInternalServerError, "unavailable")
		}
		if count == 0 {
			return refuse(c, http.StatusConflict, "allowlist_empty")
		}
	}
	if err := h.Allows.EditOnlyAllowed(req.Only, viewer.ID); err != nil {
		log.Println("activitypub allows:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	h.moderated(moderation.Entry{
		ActorID: viewer.ID, Action: moderation.AllowOnlyChanged,
		TargetType: moderation.TargetServer, Details: map[string]any{"only": req.Only},
	})
	return c.JSON(http.StatusOK, req)
}
