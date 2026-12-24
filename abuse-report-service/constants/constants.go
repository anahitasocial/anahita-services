package constants

const (
	ServiceName = "abuse-report-service"

	// A case is open until an administrator decides it. "Actioned" means
	// something was done about what was reported; "dismissed" means the
	// report was looked at and nothing needed doing.
	CaseStatusOpen      = "open"
	CaseStatusActioned  = "actioned"
	CaseStatusDismissed = "dismissed"

	// What was done, recorded with the decision. The service does none of
	// these itself: the administrator's client calls the service that owns
	// the thing, then records here what it did.
	ActionNone     = "none"
	ActionDeleted  = "deleted"
	ActionDisabled = "disabled"
	ActionArchived = "archived"
	ActionBlocked  = "blocked"
	ActionOther    = "other"
	// Removed as spam: destroyed at once, by a moderator (roadmap row 102).
	ActionRemovedAsSpam = "removed_as_spam"
	// Refused: an account from another network refused for the whole site,
	// and removed with what was here of it (docs/plans/done/refused-accounts.md).
	ActionRefused = "refused"
	// Warned: a post given a content warning by the administrators, which
	// its author may not take off (roadmap row 122, phase 4).
	ActionWarned = "warned"

	// ReasonRule is the reason given for breaking one of the rules: the
	// site's, or a group's or an event's. Not in the reasons file: the rules
	// are the reasons (roadmap row 102, part 6).
	ReasonRule = "rule"

	// ReasonFromServer is the reason of a report another server sent (a
	// Flag, roadmap row 177): its words say why, in its own terms. Not in
	// the reasons file either: nobody here chooses it.
	ReasonFromServer = "from_server"

	// DetailsMaxLength is how much a reporter may write. Enough to explain,
	// short enough that a queue of reports can be read.
	DetailsMaxLength = 1000

	NoteMaxLength = 2000

	// ReportsPerHour is how many reports one person may file in an hour.
	// Far more than anybody reporting in good faith needs, and few enough
	// that the queue cannot be flooded from one account.
	ReportsPerHour = 20

	RateLimitScopeReport = "abuse_report_reporter"

	// ServerReportsPerHour is how many reports one other server may send
	// in an hour (roadmap row 177): as many as one person here may file.
	ServerReportsPerHour = 20

	RateLimitScopeServer = "abuse_report_server"

	// AddressRetentionDays is how long a report keeps the network address it
	// came from. Long enough to look into a burst of false reports, and no
	// longer: an address is personal data with no use after that.
	AddressRetentionDays = 90

	DefaultLanguage = "en-GB"

	// ForwardLanguage is the language a reason is named in for another
	// server (roadmap row 177): English, which every server's moderators
	// can read, whatever this one's people speak.
	ForwardLanguage = "en-GB"

	// An appeal of a decision (roadmap row 158 of anahita-web) is open until
	// an administrator accepts it, which undoes the decision, or rejects it.
	AppealStatusOpen     = "open"
	AppealStatusAccepted = "accepted"
	AppealStatusRejected = "rejected"

	// AppealTextMaxLength is how much somebody appealing may write: as much
	// as a report's details.
	AppealTextMaxLength = 1000

	DefaultBrowseLimit = 20
	MaxBrowseLimit     = 100
)

// CaseStatuses are the values a case's status may hold.
var CaseStatuses = []string{CaseStatusOpen, CaseStatusActioned, CaseStatusDismissed}

// AppealStatuses are the values an appeal's status may hold.
var AppealStatuses = []string{AppealStatusOpen, AppealStatusAccepted, AppealStatusRejected}

// Actions are the values a decision's action may hold.
var Actions = []string{
	ActionNone, ActionDeleted, ActionDisabled, ActionArchived, ActionBlocked, ActionOther,
	ActionRemovedAsSpam, ActionRefused, ActionWarned,
}
