package moderation

// The actions, each a short fixed word, and the kind each belongs to, by
// which the log is filtered. A new action is a line here, not a change to
// the table.
const (
	// Profiles: people, groups, events and channels.
	ProfileDeleted     = "profile-deleted"
	ProfileRestored    = "profile-restored"
	ProfileArchived    = "profile-archived"
	ProfileDisabled    = "profile-disabled"
	ProfileEnabled     = "profile-enabled"
	PurgeRequested     = "purge-requested"
	ProfilePurged      = "profile-purged"
	RemovedAsSpam      = "removed-as-spam"
	AccountTypeChanged = "account-type-changed"
	ProfileFeatured    = "profile-featured"
	ProfileUnfeatured  = "profile-unfeatured"
	RulesSet           = "rules-set"
	AdminRemoved       = "admin-removed"
	SignInEntryDeleted = "sign-in-entry-deleted"

	// Posts, and what posts are tagged with.
	PostDeleted     = "post-deleted"
	WarningSet      = "warning-set"
	WarningRemoved  = "warning-removed"
	HashtagDeleted  = "hashtag-deleted"
	LocationDeleted = "location-deleted"

	// Reports.
	CaseDecided    = "case-decided"
	CaseReopened   = "case-reopened"
	AppealAccepted = "appeal-accepted"
	AppealRejected = "appeal-rejected"

	// Sign-ups and invites.
	SignupApproved     = "signup-approved"
	SignupDeclined     = "signup-declined"
	DomainRuleSet      = "domain-rule-set"
	DomainRuleRemoved  = "domain-rule-removed"
	AddressRuleAdded   = "address-rule-added"
	AddressRuleRemoved = "address-rule-removed"
	InviteSent         = "invite-sent"
	InviteWithdrawn    = "invite-withdrawn"

	// Other servers.
	ServerRefused    = "server-refused"
	ServerLimited    = "server-limited"
	ServerUnrefused  = "server-unrefused"
	ServersImported  = "servers-imported"
	ServerAllowed    = "server-allowed"
	ServerUnallowed  = "server-unallowed"
	AllowOnlyChanged = "allow-only-changed"
	AccountRefused   = "account-refused"
	AccountUnrefused = "account-unrefused"

	// The server itself.
	OAuthClientAdded     = "oauth-client-added"
	OAuthClientEdited    = "oauth-client-edited"
	OAuthClientDeleted   = "oauth-client-deleted"
	OAuthSecretRotated   = "oauth-secret-rotated"
	SigningKeyChanged    = "signing-key-changed"
	MadePublicRegistered = "made-public-registered"
)

// The kinds the log is filtered by.
const (
	KindProfiles = "profiles"
	KindPosts    = "posts"
	KindReports  = "reports"
	KindSignups  = "signups"
	KindServers  = "servers"
	KindServer   = "server"
)

// Kinds are the kinds, in the order they are offered.
var Kinds = []string{KindProfiles, KindPosts, KindReports, KindSignups, KindServers, KindServer}

// kindOf is each action's kind.
var kindOf = map[string]string{
	ProfileDeleted: KindProfiles, ProfileRestored: KindProfiles, ProfileArchived: KindProfiles,
	ProfileDisabled: KindProfiles, ProfileEnabled: KindProfiles, PurgeRequested: KindProfiles,
	ProfilePurged: KindProfiles, RemovedAsSpam: KindProfiles, AccountTypeChanged: KindProfiles,
	ProfileFeatured: KindProfiles, ProfileUnfeatured: KindProfiles, RulesSet: KindProfiles,
	AdminRemoved: KindProfiles, SignInEntryDeleted: KindProfiles,

	PostDeleted: KindPosts, WarningSet: KindPosts, WarningRemoved: KindPosts,
	HashtagDeleted: KindPosts, LocationDeleted: KindPosts,

	CaseDecided: KindReports, CaseReopened: KindReports,
	AppealAccepted: KindReports, AppealRejected: KindReports,

	SignupApproved: KindSignups, SignupDeclined: KindSignups, DomainRuleSet: KindSignups,
	DomainRuleRemoved: KindSignups, AddressRuleAdded: KindSignups, AddressRuleRemoved: KindSignups,
	InviteSent: KindSignups, InviteWithdrawn: KindSignups,

	ServerRefused: KindServers, ServerLimited: KindServers, ServerUnrefused: KindServers,
	ServersImported: KindServers, ServerAllowed: KindServers, ServerUnallowed: KindServers,
	AllowOnlyChanged: KindServers, AccountRefused: KindServers, AccountUnrefused: KindServers,

	OAuthClientAdded: KindServer, OAuthClientEdited: KindServer, OAuthClientDeleted: KindServer,
	OAuthSecretRotated: KindServer, SigningKeyChanged: KindServer, MadePublicRegistered: KindServer,
}

// KindOf is an action's kind, or "" for one this code does not know.
func KindOf(action string) string {
	return kindOf[action]
}

// ActionsOf are the actions of a kind.
func ActionsOf(kind string) []string {
	var actions []string
	for action, of := range kindOf {
		if of == kind {
			actions = append(actions, action)
		}
	}
	return actions
}
