package handlers

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"google.golang.org/grpc/status"

	"atproto/bsky"
	"atproto/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/federation"
	"anahita-libs/permissions"
)

// Events here on Bluesky (roadmap row 200, phase 4). An event anybody may
// see goes with its host, when the host, the person who made it or the
// channel that hosts it, has connected a Bluesky account: as Lexicon
// Community's calendar record in that account, written again when it
// changes, and a post leading to its page, which is what Bluesky's app
// shows and which stays as it was. Deleted, or no longer for everybody,
// both are taken away. Archived, nothing is done. Its mode says in person,
// online or both, and nothing of where.
//
// An answer to it here, going or maybe, by somebody who connected an
// account, is written in theirs as an RSVP record naming the event's, and
// taken away when the answer is.

// EventsReader reads what only an event has.
type EventsReader interface {
	Read(ids []int64, personID int64) (map[int64]*entities.EventDetails, error)
	// Rsvp records an answer heard from Bluesky (events_in.go).
	Rsvp(eventID int64, personID int64, rsvp string) (string, error)
}

// isEventProfile says whether a profile's bus event is an event's:
// node.actor.actor.event.edited.v1.
func isEventProfile(name string) bool {
	parts := strings.Split(name, ".")
	return len(parts) > 3 && parts[0] == "node" && parts[1] == "actor" && parts[3] == "event"
}

// eventPage is where an event is read in the web app.
func (h *Handlers) eventPage(event *entities.AnahitaNode) string {
	return h.Site.Web(fmt.Sprintf("/events/%d", event.ID))
}

// eventGoes is the account an event here is written as, and its details;
// nil when it is not written.
func (h *Handlers) eventGoes(event *entities.AnahitaNode) (*repositories.Account, *entities.EventDetails) {
	if h.Events == nil || event == nil || event.ID == 0 || event.Type != constants.NodeActorEventEntityType || event.IsRemote() ||
		!event.Enabled || event.DeletedAt != nil || event.ArchivedAt != nil {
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
	host := event.CreatedBy
	if details.HostID > 0 {
		host = details.HostID
	}
	account := h.connected(host)
	if account == nil {
		return nil, nil
	}
	return account, details
}

// localEventSaved is an event here made, changed, called off or gone: its
// record written, again, or taken away.
func (h *Handlers) localEventSaved(ctx context.Context, eventID int64) error {
	if !h.canWrite() {
		return nil
	}
	event, err := h.Nodes.Read(eventID)
	if err != nil && !isGone(err) {
		return err
	}
	if err != nil {
		event = nil
	}
	if event != nil && event.ArchivedAt != nil {
		return nil
	}
	account, _ := h.eventGoes(event)
	if account == nil {
		return h.eventTakenBack(ctx, eventID)
	}

	written, err := h.Sent.Read(repositories.SentEvent, eventID, account.PersonID)
	if err != nil {
		return err
	}
	if written != nil {
		// Written again, under the same name: as it is now.
		return h.enqueue(ctx, account.PersonID, &write{
			Op: "create", Collection: bsky.CalendarEventCollection, RKey: written.RKey, NodeID: eventID,
		})
	}
	if err := h.begin(ctx, account, repositories.SentEvent, eventID, "", eventID); err != nil {
		return err
	}
	return h.begin(ctx, account, repositories.SentPost, eventID, "", eventID)
}

// eventTakenBack takes away an event's record and its post, when they were
// written.
func (h *Handlers) eventTakenBack(ctx context.Context, eventID int64) error {
	if err := h.takeBack(ctx, repositories.SentEvent, eventID, 0); err != nil {
		return err
	}
	return h.localRemoved(ctx, eventID)
}

// localRsvp is somebody here answering an event, changing their answer or
// taking it back: written in their account when the event's record is on
// Bluesky.
func (h *Handlers) localRsvp(ctx context.Context, personID, eventID int64) error {
	if !h.canWrite() || h.Events == nil {
		return nil
	}
	account := h.connected(personID)
	if account == nil {
		return nil
	}
	read, err := h.Events.Read([]int64{eventID}, personID)
	if err != nil {
		return err
	}
	answer := ""
	if read[eventID] != nil {
		answer = read[eventID].ViewerRsvp
	}
	if answer == "" {
		return h.takeBack(ctx, repositories.SentRsvp, eventID, personID)
	}
	event, err := h.Sent.Read(repositories.SentEvent, eventID, 0)
	if err != nil || event == nil {
		return err
	}
	subject := bsky.RecordURI(event.DID, bsky.CalendarEventCollection, event.RKey)

	written, err := h.Sent.Read(repositories.SentRsvp, eventID, personID)
	if err != nil {
		return err
	}
	if written != nil {
		return h.enqueue(ctx, personID, &write{
			Op: "create", Collection: bsky.CalendarRsvpCollection, RKey: written.RKey, Subject: subject, NodeID: eventID,
		})
	}
	return h.begin(ctx, account, repositories.SentRsvp, eventID, subject, eventID)
}

// eventRecord is an event's record as it is now; nil when there is nothing
// to write.
func (h *Handlers) eventRecord(event *entities.AnahitaNode) (any, error) {
	account, details := h.eventGoes(event)
	if account == nil {
		return nil, nil
	}
	status := bsky.EventScheduled
	if details.CancelledAt != nil {
		status = bsky.EventCancelled
	}
	// In person, online, or both: never where, nor how to join.
	mode := bsky.EventInPerson
	online, there := details.OnlineURL != "", strings.TrimSpace(event.GeoAddress) != ""
	switch {
	case online && there:
		mode = bsky.EventHybrid
	case online:
		mode = bsky.EventVirtual
	}
	page := h.eventPage(event)
	return &bsky.OutEvent{
		Type:        bsky.CalendarEventCollection,
		Name:        strings.TrimSpace(event.Name),
		Description: bsky.PlainText(event.Body),
		CreatedAt:   bsky.Stamp(event.CreatedAt),
		StartsAt:    bsky.Stamp(event.StartsAt),
		EndsAt:      bsky.Stamp(event.EndsAt),
		Mode:        mode,
		Status:      status,
		URIs:        []bsky.EventURI{{URI: page, Name: strings.TrimSpace(event.Name)}},
	}, nil
}

// eventPost is the post that leads to an event's page: its name and when it
// is, with a card to the page.
func (h *Handlers) eventPost(event *entities.AnahitaNode, upload uploader) (any, error) {
	_, details := h.eventGoes(event)
	if details == nil {
		return nil, nil
	}
	when := federation.EventTimes(event.StartsAt, event.EndsAt, details.TimezoneName)
	post := bsky.NewOutPost(strings.TrimSpace(event.Name)+"\n"+when, event.Language, writtenAt(event))
	post.WithCard(h.eventPage(event), strings.TrimSpace(event.Name), articleOpening(event), h.coverPicture(event, upload))
	return post, nil
}

// rsvpRecord is an answer as it is now, by whoever's account it is written
// in; nil when they have taken it back.
func (h *Handlers) rsvpRecord(ctx context.Context, personID int64, w *write) (any, error) {
	if h.Events == nil {
		return nil, nil
	}
	read, err := h.Events.Read([]int64{w.NodeID}, personID)
	if err != nil {
		return nil, err
	}
	status := ""
	if read[w.NodeID] != nil {
		switch read[w.NodeID].ViewerRsvp {
		case constants.EventRsvpGoing:
			status = bsky.RsvpGoing
		case constants.EventRsvpMaybe:
			status = bsky.RsvpInterested
		}
	}
	if status == "" {
		return nil, nil
	}
	subject, err := h.eventRef(ctx, w.Subject)
	if err != nil || subject == nil {
		return nil, err
	}
	return &bsky.OutRsvp{Type: bsky.CalendarRsvpCollection, Subject: *subject, Status: status}, nil
}

// calendarRecord is an event's record or an answer's, as it is now; nil
// when there is nothing to write.
func (h *Handlers) calendarRecord(ctx context.Context, account *repositories.Account, w *write) (any, error) {
	if w.Collection == bsky.CalendarRsvpCollection {
		return h.rsvpRecord(ctx, account.PersonID, w)
	}
	event, err := h.Nodes.Read(w.NodeID)
	if isGone(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return h.eventRecord(event)
}

// isGone is a node read from graph-grpc-service that is not there, as the
// graph says it in the words of the database's own error.
func isGone(err error) bool {
	return err != nil && status.Convert(err).Message() == sql.ErrNoRows.Error()
}

// eventRef is an event's record as an answer names it, read from its host's
// server; nil when it is not written there now.
func (h *Handlers) eventRef(ctx context.Context, uri string) (*bsky.Ref, error) {
	did, collection, rkey, ok := bsky.ParseRecordURI(uri)
	if !ok || collection != bsky.CalendarEventCollection {
		return nil, nil
	}
	sent, err := h.Sent.ReadByName(did, repositories.SentEvent, rkey)
	if err != nil || sent == nil {
		return nil, err
	}
	host, err := h.Accounts.Read(sent.PersonID)
	if err != nil || host == nil || host.PDS == "" {
		return nil, err
	}
	ref, err := h.Writer.RecordRef(ctx, host.PDS, did, collection, rkey)
	if err == bsky.ErrNobody {
		// Not written yet: tried again.
		return nil, errNotWrittenYet
	}
	return ref, err
}
