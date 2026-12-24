package entities

import "time"

// Decision is an administrator's decision that a notification tells of
// (roadmap row 158 of anahita-web): its entry in the moderation log, read
// when the notification is. The administrator is not named: it was the
// server that decided.
type Decision struct {
	// ID is the entry's, the notification's object.
	ID int64
	// Action is what was decided: post-deleted, warning-set,
	// profile-disabled, profile-deleted or profile-archived.
	Action string
	// TargetType and TargetName are what it was done to, as it was then: a
	// post's or a profile's type, and its name, title or opening words.
	TargetType string
	TargetID   int64
	TargetName string
	// Reason and Rule are why, when the administrator said.
	Reason string
	Rule   string
	// CreatedAt is when it was decided.
	CreatedAt time.Time
	// AppealStatus and AppealNote are its appeal's answer, once there is
	// one: open, accepted or rejected, and what the administrator said.
	AppealStatus string
	AppealNote   string
}
