package bsky

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// Events, the kind people go to (roadmap row 200), as the Atmosphere has
// them: Lexicon Community's calendar records. An event is a record in its
// host's repository, and an answer to it a record in the answerer's.
// Bluesky's app shows neither; its post leading to the event's page is
// what people there see.

const (
	CalendarEventCollection = "community.lexicon.calendar.event"
	CalendarRsvpCollection  = "community.lexicon.calendar.rsvp"

	EventInPerson = CalendarEventCollection + "#inperson"
	EventVirtual  = CalendarEventCollection + "#virtual"
	EventHybrid   = CalendarEventCollection + "#hybrid"

	EventScheduled = CalendarEventCollection + "#scheduled"
	EventCancelled = CalendarEventCollection + "#cancelled"

	RsvpGoing      = CalendarRsvpCollection + "#going"
	RsvpInterested = CalendarRsvpCollection + "#interested"
	RsvpNotGoing   = CalendarRsvpCollection + "#notgoing"
)

// OutEvent is an event as it is written.
type OutEvent struct {
	Type        string     `json:"$type"`
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	CreatedAt   string     `json:"createdAt"`
	StartsAt    string     `json:"startsAt"`
	EndsAt      string     `json:"endsAt"`
	Mode        string     `json:"mode"`
	Status      string     `json:"status"`
	URIs        []EventURI `json:"uris,omitempty"`
}

// EventURI is an address that goes with an event: its page.
type EventURI struct {
	URI  string `json:"uri"`
	Name string `json:"name,omitempty"`
}

// OutRsvp is an answer to an event as it is written.
type OutRsvp struct {
	Type    string `json:"$type"`
	Subject Ref    `json:"subject"`
	Status  string `json:"status"`
}

// RecordURI is the address of a record of an account's.
func RecordURI(did, collection, rkey string) string {
	return "at://" + did + "/" + collection + "/" + rkey
}

// ParseRecordURI reads whose a record is, of which collection, and which,
// from its address.
func ParseRecordURI(uri string) (did, collection, rkey string, ok bool) {
	parts := strings.Split(strings.TrimPrefix(uri, "at://"), "/")
	if !strings.HasPrefix(uri, "at://") || len(parts) != 3 || !ValidDID(parts[0]) || !rkeyPattern.MatchString(parts[2]) {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

// RecordRef is a record of an account's as another record names it: its
// address and its CID, read from the server that holds it. ErrNobody when
// it is not there.
func (c *Client) RecordRef(ctx context.Context, pds, did, collection, rkey string) (*Ref, error) {
	query := url.Values{"repo": {did}, "collection": {collection}, "rkey": {rkey}}
	var answer struct {
		URI string `json:"uri"`
		CID string `json:"cid"`
	}
	if err := c.call(ctx, http.MethodGet, pds+"/xrpc/com.atproto.repo.getRecord?"+query.Encode(), "", nil, &answer); err != nil {
		return nil, err
	}
	if answer.CID == "" {
		return nil, ErrNobody
	}
	return &Ref{URI: RecordURI(did, collection, rkey), CID: answer.CID}, nil
}
