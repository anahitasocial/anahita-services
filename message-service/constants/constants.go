// Package constants holds what message-service decides by: who may be in a
// chat, how long a message is, and how often one may write
// (docs/messages.md; anahita-web roadmap row 123).
package constants

import (
	"time"

	libs "anahita-libs/constants"
)

const MessageService = libs.MessageService

// The network a chat is on, never both (plans/done/direct-messages.md,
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

// A chat's photo: stored in the sizes a profile photo is, under a folder of
// its own, and seen by its followers alone, through addresses that last a
// short while.
const (
	// Its sizes' folder: assets/v1/message-service/chats/{chat id}/.
	AvatarFolder = "assets/v1/message-service/chats/%d/"
	// The largest file taken, and the most pixels: a profile photo's.
	AvatarMaxBytes  = 10 * 1024 * 1024
	AvatarMaxPixels = 50_000_000
	// The largest size stored: under what one call to the file service
	// carries.
	AvatarMaxStored = 4*1024*1024 - 64*1024
)

// Becoming a group (plans/done/direct-messages.md, Part 3, item 17).
const (
	// The day after an admin asks, through which any follower may stop it.
	GroupNotice = 24 * time.Hour
	// How long its admins may go on after that day, before it lapses and
	// is asked for again.
	GroupLapse = 7 * 24 * time.Hour

	GroupWaiting = "waiting"
	GroupReady   = "ready"
)

// Notices a chat shows, each a message written by the service in the name
// of whoever did it. Never in a download, nor in a report: they are not
// anybody's words.
const (
	// An admin asked to make it a group; Keep says whether its messages
	// are kept.
	NoticeGroupAsked = "group_asked"
	// Somebody stopped it.
	NoticeGroupStopped = "group_stopped"
	// Somebody set the chat's timer, or turned it off (roadmap row 132 of
	// anahita-web); the Body's VanishAfter says to what.
	NoticeVanish = "vanish"
)

// Vanishing messages (roadmap row 132 of anahita-web): the timers a chat
// may have, in seconds: off, a day, a week and four weeks.
var VanishChoices = []int64{0, 24 * 60 * 60, 7 * 24 * 60 * 60, 28 * 24 * 60 * 60}

const (
	// VanishSweepEvery is how often the messages past their time are
	// deleted; until then they are shown to nobody.
	VanishSweepEvery = 10 * time.Minute
	// VanishSweepBatch is the most one sweep deletes; the rest go in the
	// next.
	VanishSweepBatch = 500
)

// IsVanishChoice is whether seconds is one of the timers offered.
func IsVanishChoice(seconds int64) bool {
	for _, each := range VanishChoices {
		if each == seconds {
			return true
		}
	}
	return false
}

// AvatarSize is one size a chat's photo is stored in: as wide as Width,
// and square when Square.
type AvatarSize struct {
	Name   string
	Width  int
	Square bool
}

// AvatarSizes are a profile photo's (anahita-libs/data/entities
// node_avatar.go), so that the app shows either the same way.
var AvatarSizes = []AvatarSize{
	{Name: "small", Width: 160},
	{Name: "medium", Width: 320},
	{Name: "large", Width: 480},
	{Name: "square", Width: 160, Square: true},
}

// Who may message somebody (Settings › Privacy). Anybody else's message
// waits as a request, but with AllowNobody, which takes none.
const (
	// People they follow: the default (2026-12-25).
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
// chat's, MLS, would be another (plans/done/direct-messages.md, Part 5).
const SealChat = "chat"

const (
	// The most people in a chat begun here, whoever began it
	// among them (2026-12-25).
	MaxPeople = 10
	// The longest message, in characters: Bluesky's chat's, so that a
	// chat on either network takes the same.
	MaxLength = 1000
	// The longest message from another server: kept whole up to here,
	// and cut beyond (2026-12-26).
	MaxRemoteLength = 5000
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
	// Messages translated, a minute (anahita-web row 254).
	RateLimitTranslations = "message_translations"
	// Photos added, a minute: as many as messages.
	PhotosPerMinute = 30
	RateLimitPhotos = "message_photos"
	// Voice notes added, a minute (anahita-web row 256).
	VoiceNotesPerMinute = 10
	RateLimitVoiceNotes = "message_voice_notes"

	ChatsWindow    = time.Hour
	MessagesWindow = time.Minute
)

// Photos in messages (anahita-web roadmap row 250;
// plans/done/photos-in-messages.md): a post's limits and sizes, each size sealed
// with the chat's key before it is stored.
const (
	// Its sizes' folder: assets/v1/message-service/photos/{chat id}/. The
	// file service stores what is under it as it is, unread, for it is
	// sealed (file-grpc-service, SealedPrefix).
	PhotoFolder = "assets/v1/message-service/photos/%d/"
	// What each sealed size's name ends with.
	PhotoExtension = "sealed"
	// The most photos in a message: Mastodon's, in a private mention.
	MaxPhotos = 4
	// The largest file taken, the most pixels, and the largest size
	// stored, sealed: a post's photo's (photo-service).
	PhotoMaxBytes  = 10 * 1024 * 1024
	PhotoMaxPixels = 50_000_000
	PhotoMaxStored = 4*1024*1024 - 64*1024
	// The longest side of the largest size.
	PhotoMaxSide = 2048
	// The largest size kept, what a download holds.
	PhotoLargest = "original"
	// The longest description: Mastodon's, so that it goes whole.
	MaxPhotoDescription = 1500
	// How long a photo added and never sent is kept.
	PhotoUnsentFor = 24 * time.Hour
	// How often what is no longer anybody's is swept.
	PhotoSweepEvery = 10 * time.Minute
)

// Voice notes in messages (anahita-web roadmap row 256;
// plans/done/voice-notes.md): one M4A each, sealed with the chat's key before it
// is stored, swept with the photos.
const (
	// Its folder: assets/v1/message-service/voice-notes/{chat id}/, sealed
	// as the photos' is (file-grpc-service, SealedVoiceNotesPrefix).
	VoiceNoteFolder = "assets/v1/message-service/voice-notes/%d/"
	// The longest voice note, in seconds; a second more is let by, for
	// how a recording ends.
	VoiceNoteMaxSeconds = 300
	// The largest recording taken: what the gateway takes, and twice what a
	// browser records in five minutes.
	VoiceNoteMaxBytes = 10 * 1024 * 1024
	// What it is once opened.
	VoiceNoteMimetype = "audio/mp4"
	// How many bars its waveform has.
	VoiceNotePeaks = 48
)

// PhotoSize is one size a photo in a message is stored in: its longest
// side, or a square of it.
type PhotoSize struct {
	Name   string
	Side   int
	Square bool
}

// PhotoSizes are a post's photo's (anahita-libs/data/entities
// node_portrait.go), so that the app shows either the same way. The
// original is the largest kept, up to PhotoMaxSide; Side 0 says so.
var PhotoSizes = []PhotoSize{
	{Name: "square", Side: 640, Square: true},
	{Name: "small", Side: 640},
	{Name: "medium", Side: 1080},
	{Name: "large", Side: 1440},
	{Name: "xlarge", Side: 1920},
	{Name: "xxlarge", Side: 2048},
	{Name: "original"},
}
