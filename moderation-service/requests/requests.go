package requests

// ReportAdd is one person reporting one node.
type ReportAdd struct {
	// The id of what is reported: a post, a reply, a profile.
	TargetID int64 `json:"target_id" validate:"required,min=1"`
	// Why, by the reason's key (GET /abuse-reports/reasons).
	ReasonKey string `json:"reason_key" validate:"required,max=64"`
	// What the reporter adds in their own words. Needed where the reason
	// says so.
	Details string `json:"details" validate:"max=1000"`
	// With reason_key "rule": the rule broken, by its title as the reporter
	// read it, and whose rule it is: 0 for the server's, or the group or event
	// the reported thing belongs to (roadmap row 102, part 6).
	RuleTitle     string `json:"rule" validate:"max=100"`
	RuleProfileID int64  `json:"rule_profile_id" validate:"min=0"`
	// Forward sends it on as well, to the server of the post or profile
	// reported, when it is from another server (roadmap row 177).
	Forward bool `json:"forward"`
	// The messages reported, with a person as the target: the ones picked,
	// all theirs, in one chat the reporter is in (anahita-web row
	// 123). The five before them go with them.
	Messages *MessagesPicked `json:"messages"`
}

// MessagesPicked is the messages a person picked to report.
type MessagesPicked struct {
	// The chat.
	ChatID int64 `json:"chat_id" validate:"required,min=1"`
	// The messages, at most 10.
	IDs []int64 `json:"ids" validate:"required,min=1,max=10,dive,min=1"`
}

// CaseResolve closes a case. Status is "actioned" or "dismissed"; Action says
// what was done.
type CaseResolve struct {
	// The case's id.
	ID int64 `param:"id"`
	// `actioned`, something was done; or `dismissed`, nothing needed doing.
	Status string `json:"status" validate:"required,oneof=actioned dismissed"`
	// What was done: `none`, `deleted`, `disabled`, `archived`, `blocked`,
	// `removed_as_spam`, `refused`, `warned` or `other`.
	Action string `json:"action" validate:"omitempty,oneof=none deleted disabled archived blocked removed_as_spam refused warned other"`
	// What the administrator wants remembered of it.
	Note string `json:"note" validate:"max=2000"`
}

// AppealAdd is somebody asking for a decision about them to be looked at
// again (roadmap row 158 of anahita-web).
type AppealAdd struct {
	// The decision, by its id in the moderation log.
	LogID int64 `json:"log_id" validate:"required,min=1"`
	// Why, in their own words.
	Text string `json:"text" validate:"required,max=1000"`
}

// AppealAnswer accepts an appeal, or turns it down.
type AppealAnswer struct {
	// The appeal's id.
	ID int64 `param:"id"`
	// What the person who appealed is told, with the answer.
	Note string `json:"note" validate:"max=2000"`
}

// ModerationLogBrowse narrows the moderation log.
type ModerationLogBrowse struct {
	// Who did it: a person's id.
	ActorID int64 `query:"actor_id"`
	// A kind of action: `profiles`, `posts`, `reports`, `signups`,
	// `servers` or `server`.
	Kind string `query:"kind"`
	// Who it was about: a person's id.
	SubjectID int64 `query:"subject_id"`
	// How many, 20 unless asked; 100 at most.
	Limit int `query:"limit"`
	// Where the page starts.
	Start int `query:"start"`
}
