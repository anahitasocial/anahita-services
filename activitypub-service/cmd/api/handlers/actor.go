package handlers

import (
	"log"
	"net/http"
	"regexp"

	"activitypub/ap"

	"anahita-libs/data/entities"

	"github.com/labstack/echo/v4"
)

var uuidShape = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// actorOf is the person an address names, if they are on the fediverse.
func (h *Handlers) actorOf(c echo.Context) *entities.AnahitaNode {
	return h.federating(h.personByUUID(c.Param("uuid")))
}

// Actor describes a person here to another server.
//
// It is what a server fetches when it first hears of somebody, and again
// whenever it wants to check a signature: the public half of their key is
// in it.
func (h *Handlers) Actor(c echo.Context) error {
	person := h.actorOf(c)
	if person == nil {
		return c.NoContent(http.StatusNotFound)
	}

	publicKey, err := h.publicKeyOf(person.ID)
	if err != nil {
		log.Println("activitypub key:", err)
		return c.NoContent(http.StatusServiceUnavailable)
	}

	described := h.actorDescribed(person, publicKey)
	c.Response().Header().Set("Cache-Control", "public, max-age=180")
	return pageOrActivity(c, described.URL, described)
}

// Followers says how many follow a person, and not who.
func (h *Handlers) Followers(c echo.Context) error {
	person := h.actorOf(c)
	if person == nil {
		return c.NoContent(http.StatusNotFound)
	}
	return activityJSON(c, ap.NewCollection(h.addresses.Followers(person.UUID), person.FollowerCount))
}

// Following says how many a person follows, and not who.
func (h *Handlers) Following(c echo.Context) error {
	person := h.actorOf(c)
	if person == nil {
		return c.NoContent(http.StatusNotFound)
	}
	return activityJSON(c, ap.NewCollection(h.addresses.Following(person.UUID), person.LeaderCount))
}

// actorDescribed is a person as other servers are told of them, with what they
// chose about being listed and found.
func (h *Handlers) actorDescribed(person *entities.AnahitaNode, publicKey string) *ap.Actor {
	actor := ap.NewActor(h.addresses, person, publicKey)
	actor.AssertionMethod = h.multikeysOf(person.ID, actor.ID)
	if account, err := h.Accounts.Read(person.ID); err == nil && account != nil {
		actor.Discoverable, actor.Indexable = account.Discoverable, account.Indexable
		actor.AlsoKnownAs, actor.MovedTo = account.AlsoKnownAs, account.MovedTo
	}
	// A group says whether only its admins post, and where its admins on the
	// fediverse are listed: the same collection, for both readers (roadmap
	// row 73, phase 3).
	if isGroup(person) {
		actor.PostingRestrictedToMods = postingRestricted(person)
		actor.Moderators = h.addresses.Moderators(person.UUID)
		actor.AttributedTo = actor.Moderators
	}
	return actor
}

// Moderators lists a group's admins who are on the fediverse, and nobody else.
func (h *Handlers) Moderators(c echo.Context) error {
	group := h.actorOf(c)
	if group == nil || !isGroup(group) {
		return c.NoContent(http.StatusNotFound)
	}
	return activityJSON(c, ap.NewModerators(h.addresses.Moderators(group.UUID), h.moderatorsOf(group)))
}
