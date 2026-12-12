package handlers

import (
	"context"
	"html"
	"log"
	"strings"

	"activitypub/ap"
	"activitypub/data/repositories"
	"activitypub/remote"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/federation"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Events of other servers (roadmap row 200, phase 3). An `Event` sent by
// somebody elsewhere whom somebody here follows is kept as an event of its
// own kind, node.actor.activitypub-service.event.v1, hosted by them, its
// organiser. It is listed, read and answered as an event here is, and
// nothing else is done to it here: what is posted on it, its admins and its
// invitations stay with its own server. Its changes follow it, and calling
// it off or moving it tells whoever answered here, as for any event.
//
// Answering it is sent to its organiser as Friendica reads it: `Accept` for
// going, `TentativeAccept` for maybe, and the `Undo` of either; only for
// somebody who is on the fediverse. An answer by somebody who is not stays
// here.

// eventNameMax is the longest name an event from elsewhere keeps.
const eventNameMax = 255

// isEventElsewhere says whether a node is an event of another server.
func isEventElsewhere(node *entities.AnahitaNode) bool {
	return node != nil && node.ID != 0 && node.Type == constants.NodeActorActivityPubEventEntityType
}

// answerKind is the activity an answer is sent as.
func answerKind(rsvp string) string {
	if rsvp == constants.EventRsvpGoing {
		return "Accept"
	}
	return "TentativeAccept"
}

// eventReceived keeps an event its organiser sent, made or changed: when it
// is theirs, on their own server, and anybody may see it; new, only when
// somebody here follows them. One no longer open to everybody goes.
func (h *Handlers) eventReceived(ctx context.Context, from *remote.Actor, activity *ap.Activity) error {
	sent := activity.Event()
	if sent == nil || len(sent.ID) > 512 || h.Site.IsOurs(sent.ID) ||
		!sameHost(sent.ID, from.ID) || sent.Author() != from.ID {
		return nil
	}
	organiser, err := h.Actors.ReadByURI(from.ID)
	if err != nil || organiser == nil {
		return err
	}

	before, _ := h.Nodes.ReadByURI(sent.ID)
	known := before != nil && before.ID != 0
	if known && !isEventElsewhere(before) {
		return nil
	}
	if !sent.IsPublic() {
		if known {
			return h.eventGoneThere(before)
		}
		return nil
	}
	if !known {
		followed, err := h.Follows.IsFollowedFromHere(organiser.NodeID)
		if err != nil || !followed {
			return err
		}
	}

	starts, ends, ok := sent.When()
	name := federation.CutRunes(strings.TrimSpace(html.UnescapeString(sent.Name)), eventNameMax)
	if !ok || name == "" {
		return nil
	}

	node := entities.NewAnahitaNode()
	node.Type = constants.NodeActorActivityPubEventEntityType
	node.URI = sent.ID
	node.OriginDomain = hostOf(sent.ID)
	node.Name = name
	node.Body = federation.CutRunes(federation.PostToMarkdown(sent.Content), receivedNoteMax)
	node.Language = sent.Language()
	// Its page on its own server: where it is read in full, with where it
	// is held and how to join it, as its organiser wrote them.
	node.WebsiteURL = sent.Page()
	node.StartsAt, node.EndsAt = starts, ends

	saved, created, err := h.Nodes.UpsertRemote(node)
	if status.Code(err) == codes.InvalidArgument {
		log.Printf("%s is not kept: %v", sent.ID, err)
		return nil
	}
	if err != nil || saved == nil || saved.ID == 0 {
		return err
	}

	was, err := h.Events.Read([]int64{saved.ID}, 0)
	if err != nil {
		return err
	}
	if err := h.Events.Save(&entities.EventDetails{
		NodeID: saved.ID, TimezoneName: sent.Zone(), HostID: organiser.NodeID,
	}); err != nil {
		return err
	}

	// Called off there: whoever answered here is told, once. Moved: they
	// are told that too.
	calledOff := was[saved.ID] != nil && was[saved.ID].CancelledAt != nil
	switch {
	case sent.IsCancelled() && !calledOff:
		if _, err := h.Events.Cancel(saved.ID, 0); err != nil {
			return err
		}
	case known && !calledOff && (!before.StartsAt.Equal(starts) || !before.EndsAt.Equal(ends)):
		if err := h.Events.AnnounceChange(saved.ID, 0); err != nil {
			return err
		}
	}

	// Its picture, as its cover photo, when it is new.
	if picture := sent.Picture(); picture != "" && (created || saved.CoverFilename == "") {
		id := saved.ID
		h.later(func() { h.copyCover(id, picture) })
	}
	return nil
}

// eventWithdrawn is a Delete of an event elsewhere, from its organiser; it
// goes from here. False when what was deleted is not one.
func (h *Handlers) eventWithdrawn(organiser *repositories.RemoteActor, address string) (bool, error) {
	event, _ := h.Nodes.ReadByURI(address)
	if !isEventElsewhere(event) {
		return false, nil
	}
	details, err := h.Events.Read([]int64{event.ID}, 0)
	if err != nil {
		return true, err
	}
	if details[event.ID] == nil || details[event.ID].HostID != organiser.NodeID {
		return true, nil
	}
	return true, h.eventGoneThere(event)
}

// eventGoneThere takes away an event elsewhere, and the answers to it.
func (h *Handlers) eventGoneThere(event *entities.AnahitaNode) error {
	if err := h.Follows.DeleteAllWith(event.ID); err != nil {
		return err
	}
	_, err := h.Nodes.DeleteRemoteActor(event.URI)
	return err
}

// localAnswered is somebody here answering an event elsewhere, changing
// their answer, or taking it back: its organiser's server is told what it
// is now. Heard more than once, it is sent once.
func (h *Handlers) localAnswered(ctx context.Context, personID, eventID int64) error {
	event, err := h.Nodes.Read(eventID)
	if err != nil || !isEventElsewhere(event) {
		return err
	}
	person, err := h.Nodes.Read(personID)
	if err != nil || person == nil || person.ID == 0 || person.IsRemote() {
		return err
	}

	read, err := h.Events.Read([]int64{event.ID}, person.ID)
	if err != nil || read[event.ID] == nil {
		return err
	}
	rsvp := read[event.ID].ViewerRsvp
	kept, err := h.Follows.Read(person.ID, event.ID, repositories.FollowOut)
	if err != nil {
		return err
	}
	if rsvp == "" && kept == nil || kept != nil && kept.State == rsvp {
		return nil
	}

	organiser, err := h.Actors.ReadByNode(read[event.ID].HostID)
	if err != nil {
		return err
	}
	// Nobody there to tell, or nobody here they could find out about: the
	// answer stays here.
	if organiser == nil || h.federating(person) == nil ||
		h.Lab && !strings.HasSuffix(hostOf(organiser.URI), ".test") {
		return h.Follows.Delete(person.ID, event.ID, repositories.FollowOut)
	}

	actor := h.addresses.Actor(person.UUID)
	if rsvp == "" {
		if err := h.Follows.Delete(person.ID, event.ID, repositories.FollowOut); err != nil {
			return err
		}
		return h.send(ctx, person.ID, organiser.Inbox,
			ap.NewUndoEventAnswer(h.addresses.Activity(newUUID()), actor, answerKind(kept.State), kept.ActivityID, event.URI, organiser.URI),
			"undo:"+kept.ActivityID)
	}

	answer := &repositories.Follow{
		LocalID: person.ID, RemoteID: event.ID, Direction: repositories.FollowOut,
		ActivityID: h.addresses.Activity(newUUID()), State: rsvp,
	}
	if err := h.Follows.Save(answer); err != nil {
		return err
	}
	return h.send(ctx, person.ID, organiser.Inbox,
		ap.NewEventAnswer(answer.ActivityID, actor, answerKind(rsvp), event.URI, organiser.URI),
		"answer:"+answer.ActivityID)
}
