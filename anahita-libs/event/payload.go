package event

import "strings"

type EventPayload struct {
	Name             string `json:"name"`
	SourceService    string `json:"source_service"`
	OwnerID          int64  `json:"owner_id"`
	OwnerType        string `json:"owner_type"`
	SubjectID        int64  `json:"subject_id"`
	SubjectType      string `json:"subject_type"`
	ObjectID         int64  `json:"object_id"`
	ObjectType       string `json:"object_type"`
	TargetID         int64  `json:"target_id"`
	TargetType       string `json:"target_type"`
	ViewerID         int64  `json:"viewer_id"`
	ViewerPersonType string `json:"viewer_user_type"`
	// Part is where a post is in a thread written in one go (roadmap row
	// 101): 1 for the first, 2 and on for the rest, 0 for a post made on its
	// own. Who is told of a thread is told of its first part.
	Part int `json:"part,omitempty"`
	// Quiet is a follow nobody is told of: one of many brought in at once,
	// as a person's followers on Bluesky are. The rest of what a follow
	// does is done.
	Quiet bool `json:"quiet,omitempty"`
	// ModerationID is the entry in the moderation log of an
	// administrator's decision, on what a profile's deletion, archiving or
	// disabling announces (roadmap row 158 of anahita-web): what the email
	// that tells of it reads the reason from. 0 when it was not one.
	ModerationID int64 `json:"moderation_id,omitempty"`
}

// What an event says was done: the word before its version, as "added" in
// node.medium.text-service.note.added.v1.
const (
	ActionAdded     = "added"
	ActionEdited    = "edited"
	ActionDeleted   = "deleted"
	ActionPurged    = "purged"
	ActionRequested = "requested"
	ActionAccepted  = "accepted"
	ActionAnswered  = "answered"
	ActionCancelled = "cancelled"
	ActionChanged   = "changed"
	ActionReminded  = "reminded"
	ActionDeclined  = "declined"
	ActionRestored  = "restored"
	ActionDisabled  = "disabled"
	ActionSaved     = "saved"
	ActionRsvp      = "rsvp"
)

// Action is what the event says was done, read from its name once rather
// than by each consumer (roadmap row 170): the word before its version,
// "added" in edge.follow.person-service.added.v1. Empty for a name with no
// version at its end.
func (p *EventPayload) Action() string {
	parts := strings.Split(p.Name, ".")
	if len(parts) < 3 || !strings.HasPrefix(parts[len(parts)-1], "v") {
		return ""
	}
	return parts[len(parts)-2]
}
