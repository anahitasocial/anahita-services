// Package constants holds what message-service decides by: who may be in a
// chat, how long a message is, and how often one may write
// (docs/messages.md; anahita-web roadmap row 123).
package constants

import (
	"time"

	libs "anahita-libs/constants"
)

const MessageService = libs.MessageService

// The network a chat is on, never both (plans/direct-messages.md,
// Part 4). Phase 1 makes only the first, among people here.
const (
	NetworkActivityPub = "activitypub"
	NetworkATProto     = "atproto"
)

// Where somebody stands in a chat.
const (
	// In it: told of each message.
	StateAccepted = "accepted"
	// Asked to be in it by somebody their choice leaves out: they read it,
	// and accept or decline. Nobody else knows they read it.
	StateRequest = "request"
	// Declined the request: it is gone from their list, and nothing more of
	// it reaches them.
	StateDeclined = "declined"
	// Left it: nothing more of it reaches them.
	StateLeft = "left"
	// Asked to join by its invite link: an admin accepts them, or not.
	// They read nothing of it until then.
	StateAsking = "asking"
	// Taken out by an admin: nothing more of it reaches them.
	StateRemoved = "removed"
)

// Present says whether somebody in a state counts towards a chat's
// limit: in it, asked, or asking.
func Present(state string) bool {
	return state == StateAccepted || state == StateRequest || state == StateAsking
}

// A follower's role in a chat. Whoever begins a chat is its first admin;
// admins add and take out followers, make others admins, name it and make
// its invite link. When the last admin leaves, the follower there longest
// becomes one.
const (
	RoleAdmin    = "admin"
	RoleFollower = "follower"
)

// The longest name a chat may have, in characters.
const MaxNameLength = 100

// Who may message somebody (Settings › Privacy). Anybody else's message
// waits as a request, but with AllowNobody, which takes none.
const (
	// People they follow: the default (the user, 2026-12-25).
	AllowFollowing = "following"
	// People they follow, and their followers.
	AllowFollowingFollowers = "following_followers"
	AllowAnyone             = "anyone"
	AllowNobody             = "nobody"

	AllowDefault = AllowFollowing
)

// Allows is every choice, in the order they are offered.
var Allows = []string{AllowFollowing, AllowFollowingFollowers, AllowAnyone, AllowNobody}

// What seals a message's body: its chat's key. An encrypted
// chat's, MLS, would be another (plans/direct-messages.md, Part 5).
const SealChat = "chat"

const (
	// The most people in a chat begun here, whoever began it
	// among them (the user, 2026-12-25).
	MaxPeople = 10
	// The longest message, in characters: Bluesky's chat's, so that a
	// chat on either network takes the same.
	MaxLength = 1000
	// A page of messages, and of chats.
	PageSize = 30
	// A page asked for, at most.
	MaxPageSize = 100
)

// A report (docs/messages.md#reports).
const (
	// The messages one report may pick, at most.
	ReportMaxPicked = 10
	// The messages before the first one picked that go with them.
	ReportBefore = 5
	// The messages between the first picked and the last, at most: the
	// answers in between, so that nothing is read out of its place.
	ReportBetween = 20
)

// How often one person may write. Counted in Valkey (anahita-libs/ratelimit).
const (
	// Chats begun, an hour: each may put a request before somebody.
	ChatsPerHour   = 20
	RateLimitChats = "message_chats"
	// Messages sent, a minute.
	MessagesPerMinute = 30
	RateLimitMessages = "message_messages"

	ChatsWindow    = time.Hour
	MessagesWindow = time.Minute
)
