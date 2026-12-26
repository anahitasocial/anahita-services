package handlers

import (
	"context"
	"log"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
)

// A person's choice to be on the fediverse.
//
// Nobody is unless they say so. What is sent to another server cannot be
// called back: it is copied by servers this one has never heard of. So it
// is a switch each person turns on for themselves, it is off until they
// do, and it can only be turned on by somebody whose profile is already
// open to everybody.

// Settings is what a person is shown about being on the fediverse.
type Settings struct {
	// Whether they could be, and why not when they could not.
	Available bool `json:"available"`
	// Why not: `site_private`, `site_unreachable` or `profile_not_public`.
	Reason string `json:"reason,omitempty"`
	// Whether they are.
	Enabled bool `json:"enabled"`
	// What they are, or would be, called from other servers, and where
	// those servers find them.
	Handle string `json:"handle,omitempty"`
	// Where those servers find them.
	Actor string `json:"actor,omitempty"`
	// Whether other servers may list them in their directories.
	Discoverable bool `json:"discoverable"`
	// Whether other servers may find them in search.
	Indexable bool `json:"indexable"`
}

// SettingsRequest changes any of what a person chooses. What it leaves out
// stays as it is.
type SettingsRequest struct {
	// Whether the viewer is on the fediverse from now on. Leaving tells the
	// servers that knew them, and some of those do not take them back
	// (federation.md).
	Enabled *bool `json:"enabled"`
	// Whether other servers may list them in their directories.
	Discoverable *bool `json:"discoverable"`
	// Whether other servers may find them in search.
	Indexable *bool `json:"indexable"`
}

// ReadSettings says whether the viewer is on the fediverse and could be.
//
// An administrator may ask it of somebody else (?person_id=), to read and
// not to change: they can change that person's profile in ways that take
// them off the fediverse, and have to be able to see that it would. A
// channel's or a group's admins may ask it of the channel or the group,
// which they turn on and off as a person does for themselves.
func (h *Handlers) ReadSettings(c echo.Context) error {
	viewer := getViewer(c)

	personID := viewer.ID
	if asked := c.QueryParam("person_id"); asked != "" {
		id, err := strconv.ParseInt(asked, 10, 64)
		if err != nil || id <= 0 {
			return refuse(c, http.StatusBadRequest, "person_unreadable")
		}
		if id != viewer.ID && !viewer.IsAdmin() && !h.administers(viewer.ID, id) {
			return c.NoContent(http.StatusForbidden)
		}
		personID = id
	}

	settings, err := h.settingsOf(personID)
	if settings == nil && err == nil {
		return c.NoContent(http.StatusNotFound)
	}
	if err != nil {
		log.Println("activitypub settings:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}
	return c.JSON(http.StatusOK, settings)
}

// EditSettings turns it on or off for the viewer, or, for one of its
// admins, a channel or a group (?person_id=). Nobody else's: a site
// administrator reads a person's choice, and never makes it for them.
func (h *Handlers) EditSettings(c echo.Context) error {
	viewer := getViewer(c)

	personID := viewer.ID
	if asked := c.QueryParam("person_id"); asked != "" {
		id, err := strconv.ParseInt(asked, 10, 64)
		if err != nil || id <= 0 {
			return refuse(c, http.StatusBadRequest, "person_unreadable")
		}
		if id != viewer.ID && !h.administers(viewer.ID, id) {
			return c.NoContent(http.StatusForbidden)
		}
		personID = id
	}

	req := &SettingsRequest{}
	if err := c.Bind(req); err != nil ||
		(req.Enabled == nil && req.Discoverable == nil && req.Indexable == nil) {
		return refuse(c, http.StatusBadRequest, "enabled_required")
	}

	settings, err := h.settingsOf(personID)
	if err != nil {
		log.Println("activitypub settings:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}

	if req.Discoverable != nil || req.Indexable != nil {
		if err := h.changeListing(personID, settings, req); err != nil {
			log.Println("activitypub settings:", err)
			return refuse(c, http.StatusInternalServerError, "unavailable")
		}
	}
	if req.Enabled == nil {
		return c.JSON(http.StatusOK, settings)
	}

	// Off is always allowed. On only when they could be.
	if *req.Enabled && !settings.Available {
		return refuse(c, http.StatusConflict, settings.Reason)
	}

	if *req.Enabled {
		// The key is made before anybody is told they are here, so that
		// the first server to ask finds it.
		if _, err := h.publicKeyOf(personID); err != nil {
			log.Println("activitypub key:", err)
			return refuse(c, http.StatusInternalServerError, "unavailable")
		}
	}

	// Not while moved away: other servers would be told the account is
	// gone, and the way to the new one with it (moving_yourself.go).
	if !*req.Enabled && settings.Enabled {
		if account, err := h.Accounts.Read(personID); err == nil && account != nil && account.MovedTo != "" {
			return refuse(c, http.StatusConflict, "moved")
		}
	}

	// Off, having been on: every server that knows them is told to forget
	// them, and what crossed between servers is undone here.
	if !*req.Enabled && settings.Enabled {
		person, err := h.Nodes.Read(personID)
		if err == nil {
			err = h.leave(c.Request().Context(), person)
		}
		if err != nil {
			log.Println("activitypub leaving:", err)
			return refuse(c, http.StatusInternalServerError, "unavailable")
		}
	}

	if err := h.Accounts.EditEnabled(personID, *req.Enabled); err != nil {
		log.Println("activitypub settings:", err)
		return refuse(c, http.StatusInternalServerError, "unavailable")
	}

	settings.Enabled = *req.Enabled
	return c.JSON(http.StatusOK, settings)
}

// changeListing records what somebody chose about being listed and found.
// Other servers learn of it as they learn of a changed name: their followers'
// servers are told now, and others when they next read the profile. Unlike
// leaving, it can be changed back as often as they like.
func (h *Handlers) changeListing(personID int64, settings *Settings, req *SettingsRequest) error {
	if req.Discoverable != nil {
		settings.Discoverable = *req.Discoverable
	}
	if req.Indexable != nil {
		settings.Indexable = *req.Indexable
	}
	if err := h.Accounts.EditListing(personID, settings.Discoverable, settings.Indexable); err != nil {
		return err
	}
	// The same choice lists them on Explore and the People page here, or
	// not (roadmap row 185 of anahita-web).
	if h.Listing != nil && req.Discoverable != nil {
		if _, err := h.Listing.EditDiscoverable(personID, settings.Discoverable); err != nil {
			return err
		}
	}
	if settings.Enabled {
		h.later(func() {
			if err := h.listingChanged(context.Background(), personID); err != nil {
				log.Println("activitypub listing:", err)
			}
		})
	}
	return nil
}

// administers says whether the viewer is one of the admins of a channel or
// a group here (roadmap rows 147 and 73). Anything else is not theirs to
// ask about.
func (h *Handlers) administers(viewerID, id int64) bool {
	if h.Relations == nil {
		return false
	}
	profile, err := h.Nodes.Read(id)
	if err != nil || profile == nil || profile.IsRemote() || (!isChannel(profile) && !isGroupHere(profile)) {
		return false
	}
	// Read(actor, viewer).HasAdmin: the viewer administers the actor.
	rel, err := h.Relations.Read(profile.ID, viewerID)
	return err == nil && rel != nil && rel.HasAdmin
}

func (h *Handlers) settingsOf(personID int64) (*Settings, error) {
	settings := &Settings{}

	person, err := h.Nodes.Read(personID)
	if err != nil || person == nil {
		return nil, err
	}

	account, err := h.Accounts.Read(personID)
	if err != nil {
		return nil, err
	}
	settings.Enabled = account.Enabled
	settings.Discoverable = account.Discoverable
	settings.Indexable = account.Indexable

	if ok, reason := h.siteFederates(); !ok {
		settings.Reason = reason
		// A site that does not federate has nobody on the fediverse,
		// whatever they once chose.
		settings.Enabled = false
		return settings, nil
	}

	settings.Handle = h.Site.Handle(person.Alias)
	settings.Actor = h.addresses.Actor(person.UUID)

	if !h.mayFederate(person) {
		settings.Reason = reasonProfileNotPublic
		return settings, nil
	}

	settings.Available = true
	return settings, nil
}
