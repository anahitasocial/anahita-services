package responses

import (
	"time"

	"abusereport/data/entities"

	"anahita-libs/moderation"
	libs_responses "anahita-libs/responses"
)

// Decision is an administrator's decision as the person it was about sees
// it (roadmap row 158 of anahita-web): what was done and why, never who did
// it.
type Decision struct {
	// Its id in the moderation log.
	ID int64 `json:"id"`
	// `post-deleted`, `warning-set`, `profile-disabled`, `profile-deleted`
	// or `profile-archived`.
	Action string `json:"action"`
	// What it was done to: its type, its id, and its name then.
	TargetType string `json:"target_type"`
	TargetID   int64  `json:"target_id"`
	TargetName string `json:"target_name"`
	// It as it is now, absent once it is gone.
	Target *libs_responses.NodeItem `json:"target,omitempty"`
	// The administrator's reason, and the rule broken, when given.
	Reason string `json:"reason,omitempty"`
	Rule   string `json:"rule,omitempty"`
	// When it was made.
	CreatedAt time.Time `json:"created_at"`
	// Until when it can be appealed (APPEAL_DAYS).
	AppealEndsAt time.Time `json:"appeal_ends_at"`
	// Whether it can be appealed now: in time, and not appealed yet.
	CanAppeal bool `json:"can_appeal"`
	// Its appeal, once there is one.
	Appeal *AppealAnswer `json:"appeal,omitempty"`
}

// AppealAnswer is an appeal as the person who made it sees it.
type AppealAnswer struct {
	// Its id.
	ID int64 `json:"id"`
	// `open`, `accepted` or `rejected`.
	Status string `json:"status"`
	// Their words.
	Text string `json:"text"`
	// What the administrator said with the answer.
	Note string `json:"note,omitempty"`
	// When it was made, and when it was answered.
	CreatedAt  time.Time  `json:"created_at"`
	AnsweredAt *time.Time `json:"answered_at,omitempty"`
}

// Appeal is an appeal as an administrator sees it: with the decision, who
// made it, and who appealed.
type Appeal struct {
	AppealAnswer
	// Who appealed.
	Person *libs_responses.NodeItem `json:"person,omitempty"`
	// Who answered.
	AnsweredBy *libs_responses.NodeItem `json:"answered_by,omitempty"`
	// The decision appealed.
	Decision Decision `json:"decision"`
	// The administrator who made it.
	DecidedBy *libs_responses.NodeItem `json:"decided_by,omitempty"`
	// Whether the viewer may answer it: open, and not of their own
	// decision while another administrator could.
	CanAnswer bool `json:"can_answer"`
}

// Decision maps a decision, for the person it was about.
func (m *Mapper) Decision(d *entities.Decision, now time.Time) Decision {
	why := moderation.WhyOf(d.Details)
	ends := moderation.AppealEndsAt(d.CreatedAt)
	mapped := Decision{
		ID:           d.ID,
		Action:       d.Action,
		TargetType:   d.TargetType,
		TargetID:     d.TargetID,
		TargetName:   d.TargetName,
		Target:       m.node(d.TargetID),
		Reason:       why.Reason,
		Rule:         why.Rule,
		CreatedAt:    d.CreatedAt,
		AppealEndsAt: ends,
		CanAppeal:    d.Appeal == nil && now.Before(ends),
	}
	if d.Appeal != nil {
		answer := answerOf(d.Appeal)
		mapped.Appeal = &answer
	}
	return mapped
}

func answerOf(a *entities.Appeal) AppealAnswer {
	return AppealAnswer{
		ID:         a.ID,
		Status:     a.Status,
		Text:       a.Text,
		Note:       a.Note,
		CreatedAt:  a.CreatedAt,
		AnsweredAt: a.DecidedAt,
	}
}

// Appeal maps an appeal, for an administrator.
func (m *Mapper) Appeal(a *entities.Appeal, now time.Time, canAnswer bool) Appeal {
	mapped := Appeal{
		AppealAnswer: answerOf(a),
		Person:       m.node(a.PersonID),
		AnsweredBy:   m.node(a.DecidedBy),
		CanAnswer:    canAnswer,
	}
	if a.Decision != nil {
		mapped.Decision = m.Decision(a.Decision, now)
		mapped.DecidedBy = m.node(a.Decision.ActorID)
	}
	return mapped
}
