package entities

import "time"

// Decision is an administrator's decision, from the moderation log, that
// can be appealed (roadmap row 158 of anahita-web), with its appeal when
// there is one.
type Decision struct {
	// The entry's id in moderation_log.
	ID int64
	// The administrator who made it.
	ActorID    int64
	Action     string
	TargetType string
	TargetID   int64
	// What it was done to, named as it was then.
	TargetName string
	// The person it was about.
	SubjectID int64
	// The entry's details: the reason and the rule among them.
	Details   string
	CreatedAt time.Time
	// Its appeal, or nil.
	Appeal *Appeal
}

// Appeal is somebody asking for a decision to be looked at again, and the
// answer.
type Appeal struct {
	ID int64
	// The decision, in moderation_log.
	LogID int64
	// Who appealed.
	PersonID int64
	Text     string
	// "open", "accepted" or "rejected".
	Status    string
	DecidedBy int64
	DecidedAt *time.Time
	Note      string
	CreatedAt time.Time
	// The decision appealed, when read with it.
	Decision *Decision
}
