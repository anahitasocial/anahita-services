package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"activitypub/ap"
	"activitypub/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/event"
	"anahita-libs/permissions"

	"github.com/labstack/echo/v4"
)

// Events here on the fediverse (roadmap row 200, phase 1). An event goes
// out with its host, with no switch of its own: when anybody may see it,
// and its host, the group or the channel that hosts it or else the person
// who made it, is on the fediverse. The host sends it, as an `Event`, to
// its followers' servers: made, changed, called off and deleted. Archived,
// nothing is sent. Who is going is never sent, nor where it is held or
// where to join it online.

// EventDetailsReader reads what only an event has: its zone, its host, and
// whether it was called off; and records an answer to one from elsewhere
// (events_answers.go).
type EventDetailsReader interface {
	Read(ids []int64, personID int64) (map[int64]*entities.EventDetails, error)
	Rsvp(eventID int64, personID int64, rsvp string) (string, error)
	// For an event of another server (events_in.go): its details kept, and
	// whoever answered here told that it was called off or moved.
	Save(details *entities.EventDetails) error
	Cancel(eventID int64, viewerID int64) (bool, error)
	AnnounceChange(eventID int64, viewerID int64) error
}

func isEventHere(node *entities.AnahitaNode) bool {
	return node != nil && node.Type == constants.NodeActorEventEntityType && !node.IsRemote()
}

// isEventName says whether a profile's bus event is an event's:
// node.actor.actor.event.edited.v1.
func isEventName(name string) bool {
	parts := strings.Split(name, ".")
	return len(parts) > 3 && parts[0] == "node" && parts[1] == "actor" && parts[3] == "event"
}

// eventGoesOut is the host an event goes out with, and its details; nil
// when it does not go out.
func (h *Handlers) eventGoesOut(event *entities.AnahitaNode) (*entities.AnahitaNode, *entities.EventDetails) {
	if h.Events == nil || !isEventHere(event) || event.UUID == "" || !event.Enabled || event.DeletedAt != nil {
		return nil, nil
	}
	if event.Access != constants.AnahitaAccessPublic || !permissions.CanReadByID(h.Nodes, event.ID, entities.NewViewer()) {
		return nil, nil
	}
	read, err := h.Events.Read([]int64{event.ID}, 0)
	if err != nil || read[event.ID] == nil {
		return nil, nil
	}
	details := read[event.ID]

	hostID := event.CreatedBy
	if details.HostID > 0 {
		hostID = details.HostID
	}
	host, err := h.Nodes.Read(hostID)
	if err != nil || host == nil {
		return nil, nil
	}
	if h.federating(host) == nil {
		return nil, nil
	}
	return host, details
}

// sentEvent is an event as it goes out from its host.
func (h *Handlers) sentEvent(event, host *entities.AnahitaNode, details *entities.EventDetails) *ap.Event {
	sent := ap.NewEvent(h.addresses, event, host, ap.EventWhen{Timezone: details.TimezoneName, CancelledAt: details.CancelledAt}, h.linksFor(event.Body))
	sent.WithPlaces(h.placesOf(event))
	if isGroupHere(host) {
		sent.InGroup(h.addresses.Actor(host.UUID))
	}
	return sent
}

// tellOfEvent tells other servers of an event as it is now: made, changed
// or called off; or, when it no longer goes out, that it is gone.
func (h *Handlers) tellOfEvent(ctx context.Context, event *entities.AnahitaNode) error {
	// Archived, nothing is sent: what other servers have stays as it was.
	if event.ArchivedAt != nil {
		return nil
	}
	host, details := h.eventGoesOut(event)
	if host == nil {
		return h.removed(ctx, event.ID)
	}

	sent := h.sentEvent(event, host, details)
	begun, err := h.Objects.Begin(&repositories.Object{NodeID: event.ID, UUID: event.UUID, ActorID: host.ID, Kind: repositories.KindEvent})
	if err != nil {
		return err
	}
	print := eventPrint(sent)
	if begun {
		if err := h.toFollowers(ctx, host, ap.NewCreateEvent(h.addresses, sent, event.UUID), "create:"+event.UUID); err != nil {
			return err
		}
		return h.Objects.Printed(event.ID, print, event.UpdatedAt)
	}

	// Known already. Its details (when, its zone, whether it was called
	// off) change apart from the profile's own dates, and are heard of
	// more than once for one change, so a change is known by what would
	// be sent: the same event is not sent twice.
	if known, err := h.Objects.Read(event.ID); err != nil || known == nil || known.Print == print {
		return err
	}
	when := time.Now().UTC().Format(time.RFC3339)
	sent.Updated = when
	if err := h.toFollowers(ctx, host, ap.NewUpdateEvent(h.addresses.Activity(newUUID()), sent, when), "update:"+event.UUID+":"+print); err != nil {
		return err
	}
	return h.Objects.Printed(event.ID, print, event.UpdatedAt)
}

// eventPrint is what an event says, short: the same for the same event.
func eventPrint(sent *ap.Event) string {
	alone := *sent
	alone.Updated = ""
	body, _ := json.Marshal(&alone)
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:8])
}

// eventRemoved tells the servers that have an event that it is gone, from
// the host that sent it.
func (h *Handlers) eventRemoved(ctx context.Context, object *repositories.Object, host *entities.AnahitaNode) error {
	return h.toFollowers(ctx, host,
		ap.NewDelete(h.addresses.Activity(newUUID()), h.addresses.Actor(host.UUID), h.addresses.Event(object.UUID)),
		"delete:"+object.UUID)
}

// Event serves an event made here to a server that asks for it, while it
// goes out.
func (h *Handlers) Event(c echo.Context) error {
	uuid := c.Param("uuid")
	if !uuidShape.MatchString(uuid) {
		return c.NoContent(http.StatusNotFound)
	}
	if ok, _ := h.siteFederates(); !ok {
		return c.NoContent(http.StatusNotFound)
	}
	event, err := h.Nodes.ReadByUUID(uuid)
	if err != nil || !isEventHere(event) || event.ArchivedAt != nil {
		return c.NoContent(http.StatusNotFound)
	}
	host, details := h.eventGoesOut(event)
	if host == nil {
		return c.NoContent(http.StatusNotFound)
	}
	sent := h.sentEvent(event, host, details)
	c.Response().Header().Set("Cache-Control", "public, max-age=180")
	return pageOrActivity(c, sent.URL, sent.WithContext())
}

// eventChangedAction says whether what the bus says of an event's profile
// is told to other servers: its making is heard of once its details are
// saved (event.*.saved.v1), and archived sends nothing.
func eventChangedAction(action string) bool {
	return action != event.ActionAdded && action != "archived"
}
