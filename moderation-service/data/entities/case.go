package entities

import "time"

// Case is one reported node and what was decided about it. Everybody who
// reports the same node while its case is open joins that case.
type Case struct {
	ID            int64
	TargetID      int64
	TargetType    string
	TargetOwnerID int64 // zero when the target has no owner: a hashtag, a place
	Status        string
	ReportCount   int

	FirstReportedAt time.Time
	LastReportedAt  time.Time

	DecidedBy      int64
	DecidedAt      *time.Time
	DecisionAction string
	DecisionNote   string

	TargetGoneAt *time.Time
}

// Report is one person's complaint inside a case.
type Report struct {
	ID         int64
	CaseID     int64
	ReporterID int64
	// The server a report came from, when another server sent it
	// (ReporterID 0); "" for a person's.
	ReporterServer string
	ReasonKey      string
	Details        string
	// With ReasonKey "rule": the rule broken, and whose rule it is, 0 for
	// the site's.
	RuleTitle     string
	RuleProfileID int64
	// Where it was sent on, at the reporter's choice: the reported thing's
	// server, or bsky.app; and when.
	ForwardedTo string
	ForwardedAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	CreatedIP   string
	// The messages reported, and those before them, sealed under the
	// server's key; "" for anything else (anahita-web row 123).
	Messages string
}

// ReasonCount is how many reports in a case gave one reason.
type ReasonCount struct {
	CaseID    int64
	ReasonKey string
	Count     int
}
