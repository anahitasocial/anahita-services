package ap

import (
	"encoding/json"
	"strings"
	"time"
)

// Events of other servers (roadmap row 200, phase 3), as Friendica sends
// them: an `Event` with a name, a description, and when it starts and ends.
// Its zone and whether it was called off are read when it says them.

// ReceivedEvent is an event as another server sent it.
type ReceivedEvent struct {
	ReceivedNote
	StartTime   string          `json:"startTime"`
	EndTime     string          `json:"endTime"`
	Timezone    string          `json:"timezone"`
	EventStatus string          `json:"eventStatus"`
	Image       json.RawMessage `json:"image"`
}

// eventWithoutEnd is how long an event that says no end is taken to last.
const eventWithoutEnd = time.Hour

// Event reads the event an activity carries, or nil when it carries none.
func (a *Activity) Event() *ReceivedEvent {
	var event ReceivedEvent
	if len(a.Object) == 0 || a.Object[0] != '{' || json.Unmarshal(a.Object, &event) != nil ||
		event.ID == "" || event.Type != "Event" {
		return nil
	}
	return &event
}

// IsEventObject says whether an activity carries an event.
func IsEventObject(a *Activity) bool { return a.Event() != nil }

// When is when it starts and ends, in UTC. False when it says no start
// that can be read, or ends before it starts. One with no end ends an hour
// after it starts.
func (e *ReceivedEvent) When() (time.Time, time.Time, bool) {
	starts, err := time.Parse(time.RFC3339, e.StartTime)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	ends := starts.Add(eventWithoutEnd)
	if e.EndTime != "" {
		if ends, err = time.Parse(time.RFC3339, e.EndTime); err != nil {
			return time.Time{}, time.Time{}, false
		}
	}
	if ends.Before(starts) {
		return time.Time{}, time.Time{}, false
	}
	return starts.UTC(), ends.UTC(), true
}

// Zone is the zone it says it was made in, when that is one IANA names;
// otherwise "".
func (e *ReceivedEvent) Zone() string {
	if e.Timezone == "" || len(e.Timezone) > 64 {
		return ""
	}
	if _, err := time.LoadLocation(e.Timezone); err != nil {
		return ""
	}
	return e.Timezone
}

// IsCancelled says whether it says it was called off.
func (e *ReceivedEvent) IsCancelled() bool {
	return strings.HasSuffix(e.EventStatus, "EventCancelled")
}

// Picture is the address of its picture, given as an address, as an
// Image, or as a list of them; "" when it has none.
func (e *ReceivedEvent) Picture() string {
	raw := e.Image
	if len(raw) > 0 && raw[0] == '[' {
		var many []json.RawMessage
		if json.Unmarshal(raw, &many) != nil || len(many) == 0 {
			return ""
		}
		raw = many[0]
	}
	if len(raw) > 0 && raw[0] == '{' {
		var image struct {
			URL json.RawMessage `json:"url"`
		}
		if json.Unmarshal(raw, &image) != nil {
			return ""
		}
		raw = image.URL
	}
	picture := idOf(raw)
	if !strings.HasPrefix(picture, "https://") {
		return ""
	}
	return picture
}

// NewEventAnswer is somebody here answering an event elsewhere, as Friendica
// reads it: `Accept` for going, `TentativeAccept` for maybe.
func NewEventAnswer(id, actor, kind, event, organiser string) *Sent {
	return &Sent{Context: contextActivityStreams, ID: id, Type: kind, Actor: actor, Object: event, To: []string{organiser}}
}

// NewUndoEventAnswer takes such an answer back.
func NewUndoEventAnswer(id, actor, kind, answerID, event, organiser string) *Sent {
	return &Sent{
		Context: contextActivityStreams,
		ID:      id,
		Type:    "Undo",
		Actor:   actor,
		Object:  FollowRef{ID: answerID, Type: kind, Actor: actor, Object: event},
		To:      []string{organiser},
	}
}
