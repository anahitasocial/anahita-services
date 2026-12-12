package ap

import (
	"html"
	"strings"
	"time"
	// Every zone's rules, built into the program: the image this runs in
	// has no zone database of its own.
	_ "time/tzdata"

	"anahita-libs/data/entities"
	"anahita-libs/federation"
)

// Events, the kind people go to (roadmap row 200), as other servers are
// sent them: an `Event`, as Friendica sends and reads one, with its zone
// and whether it was called off besides. Mastodon shows one as its name and
// a link; a calendar elsewhere, as an event.

// Event is an event made here, as other servers are sent it.
type Event struct {
	Context      any    `json:"@context,omitempty"`
	ID           string `json:"id"`
	Type         string `json:"type"`
	AttributedTo string `json:"attributedTo"`
	Name         string `json:"name"`
	// A first line saying when, or that it was called off, then its
	// description: what a server that shows only words has to go by.
	Content   string `json:"content"`
	StartTime string `json:"startTime"`
	EndTime   string `json:"endTime"`
	// The zone it was made in, as IANA names it, so that a calendar
	// elsewhere can say its times as its host does.
	Timezone string `json:"timezone,omitempty"`
	// schema.org's: EventScheduled, or EventCancelled once called off.
	EventStatus string   `json:"eventStatus"`
	Published   string   `json:"published,omitempty"`
	Updated     string   `json:"updated,omitempty"`
	URL         string   `json:"url,omitempty"`
	To          []string `json:"to"`
	Cc          []string `json:"cc"`
	Tag         []Tag    `json:"tag,omitempty"`
	// A public venue tagged on it, as a post's location goes. Never its
	// address, nor where to join it online.
	Location map[string]any `json:"location,omitempty"`
	Image    *Image         `json:"image,omitempty"`
	// The group here that hosts it, when one does (FEP-1b12).
	Audience string `json:"audience,omitempty"`
}

// The statuses an event goes out with.
const (
	EventScheduled = "https://schema.org/EventScheduled"
	EventCancelled = "https://schema.org/EventCancelled"
)

// eventContext declares what an event says that ActivityStreams does not.
var eventContext = []any{
	contextActivityStreams,
	map[string]any{
		"schema":      "http://schema.org/",
		"eventStatus": map[string]any{"@id": "schema:eventStatus", "@type": "@id"},
		"anahita":     "https://www.anahita.io/ns#",
		"timezone":    "anahita:timezone",
	},
}

// EventWhen is what makes an event an event, read from its details: its
// zone, and when it was called off, if it was.
type EventWhen struct {
	Timezone    string
	CancelledAt *time.Time
}

// NewEvent is an event made here, sent by its host: open to everybody, the
// host's followers named as who it is for.
func NewEvent(a Addresses, event, host *entities.AnahitaNode, when EventWhen, links federation.Links) *Event {
	sent := &Event{
		ID:           a.Event(event.UUID),
		Type:         "Event",
		AttributedTo: a.Actor(host.UUID),
		Name:         strings.TrimSpace(event.Name),
		StartTime:    event.StartsAt.UTC().Format(time.RFC3339),
		EndTime:      event.EndsAt.UTC().Format(time.RFC3339),
		Timezone:     when.Timezone,
		EventStatus:  EventScheduled,
		URL:          a.Profile(event.Alias),
		To:           []string{Public},
		Cc:           []string{a.Followers(host.UUID)},
	}

	first := EventTimes(event.StartsAt, event.EndsAt, when.Timezone)
	if when.CancelledAt != nil {
		sent.EventStatus = EventCancelled
		first = "Cancelled. It was " + first
	}
	rendered := federation.ToHTML(event.Body, links)
	sent.Content = "<p>" + html.EscapeString(first) + "</p>" + rendered.HTML
	for _, mention := range rendered.Mentions {
		sent.Tag = append(sent.Tag, Tag{Type: "Mention", Href: mention.Href, Name: mention.Name})
	}
	for _, hashtag := range rendered.Hashtags {
		sent.Tag = append(sent.Tag, Tag{Type: "Hashtag", Href: hashtag.Href, Name: hashtag.Name})
	}

	if event.CoverFilename != "" {
		sent.Image = &Image{Type: "Image", MediaType: mediaType(event.CoverFilename), URL: a.Cover(event.UUID, event.CoverFilename)}
	}
	if !event.CreatedAt.IsZero() && event.CreatedAt.Unix() > 0 {
		sent.Published = event.CreatedAt.UTC().Format(time.RFC3339)
	}
	if event.UpdatedAt.Sub(event.CreatedAt) > time.Second {
		sent.Updated = event.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return sent
}

// EventTimes says when an event is, in its own zone: "Saturday 19
// December 2026, 18:00 to 21:00, America/Vancouver", or from one day to
// another when it ends on a later day.
func EventTimes(startsAt, endsAt time.Time, zone string) string {
	location, err := time.LoadLocation(zone)
	if err != nil || zone == "" {
		location, zone = time.UTC, "UTC"
	}
	start, end := startsAt.In(location), endsAt.In(location)
	const day, hour = "Monday 2 January 2006", "15:04"
	if start.Format("2006-01-02") == end.Format("2006-01-02") {
		return start.Format(day) + ", " + start.Format(hour) + " to " + end.Format(hour) + ", " + zone
	}
	return start.Format(day+", "+hour) + " to " + end.Format(day+", "+hour) + ", " + zone
}

// WithPlaces gives the event the public venue tagged on it: the first as
// its `location`, and every one as a `Place` in its `tag`, as for a post.
func (e *Event) WithPlaces(places []federation.Place) *Event {
	for i, place := range places {
		if i == 0 {
			e.Location = place.AsLocation()
		}
		latitude, longitude := place.Latitude, place.Longitude
		e.Tag = append(e.Tag, Tag{Type: "Place", Href: place.URL, Name: place.Name, Latitude: &latitude, Longitude: &longitude})
	}
	return e
}

// InGroup says that a group here hosts it, by its address.
func (e *Event) InGroup(group string) *Event {
	e.Audience = group
	return e
}

// WithContext is the event served on its own.
func (e *Event) WithContext() *Event {
	alone := *e
	alone.Context = eventContext
	return &alone
}

// NewCreateEvent says an event was made.
func NewCreateEvent(a Addresses, event *Event, uuid string) *Posted {
	return &Posted{
		Context: eventContext, ID: a.EventCreate(uuid), Type: "Create",
		Actor: event.AttributedTo, Published: event.Published, To: event.To, Cc: event.Cc, Object: event,
	}
}

// NewUpdateEvent says an event was changed, or called off. A new name each
// time: it is a new thing that happened.
func NewUpdateEvent(id string, event *Event, when string) *Posted {
	return &Posted{
		Context: eventContext, ID: id, Type: "Update",
		Actor: event.AttributedTo, Published: when, To: event.To, Cc: event.Cc, Object: event,
	}
}
