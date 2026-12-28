package handlers

import (
	"time"

	"anahita-libs/responses"
	"message/data/entities"
)

// --- What the routes take ---

// ChatsBrowseRequest is a page of the viewer's chats.
type ChatsBrowseRequest struct {
	// `accepted`, those they are in, the default; or `request`, those
	// waiting for them to accept.
	State string `query:"state" validate:"omitempty,oneof=accepted request"`
	// How many to leave out, and how many to send: 30 unless said, at
	// most 100.
	Start uint64 `query:"start" validate:"omitempty,numeric"`
	Limit uint64 `query:"limit" validate:"omitempty,numeric,max=100"`
	// A person's id: the viewer's chat of two with them alone, if there
	// is one they have not left, whatever its state. For opening it from
	// the person, before anything is written. With somebody on Bluesky,
	// their chat there.
	With int64 `query:"with" validate:"omitempty,min=1"`
}

// ChatAddRequest begins a chat, or, with one person, writes in the chat
// of two there is between them.
type ChatAddRequest struct {
	// The people to write to, here, besides the viewer: one to nine.
	People []int64 `json:"people" validate:"required,min=1,max=9,dive,required,numeric,min=1"`
	// A name for a chat of three or more, up to 100 characters; never for
	// a chat of two.
	Name string `json:"name" validate:"omitempty"`
	MessageFields
}

// ChatEditRequest names a chat, or takes its name away with "".
type ChatEditRequest struct {
	ID   int64   `param:"id" validate:"required,numeric,min=1"`
	Name *string `json:"name" validate:"required"`
}

// VanishEditRequest sets a chat's timer for vanishing messages.
type VanishEditRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
	// In seconds: 0 (off), 86400 (a day), 604800 (a week) or 2419200
	// (four weeks).
	After *int64 `json:"after" validate:"required"`
}

// FollowersAddRequest adds people to a chat, or accepts those asking to
// join it.
type FollowersAddRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
	// The people, here: up to the chat's limit of 10.
	People []int64 `json:"people" validate:"required,min=1,max=9,dive,required,numeric,min=1"`
}

// FollowerRequest names somebody in a chat.
type FollowerRequest struct {
	ID       int64 `param:"id" validate:"required,numeric,min=1"`
	PersonID int64 `param:"person_id" validate:"required,numeric,min=1"`
}

// RoleRequest makes somebody in a chat an admin, or a follower again.
type RoleRequest struct {
	ID       int64  `param:"id" validate:"required,numeric,min=1"`
	PersonID int64  `param:"person_id" validate:"required,numeric,min=1"`
	Role     string `json:"role" validate:"required,oneof=admin follower"`
}

// GroupAskRequest asks to make a chat a group.
type GroupAskRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
	// Whether its messages are kept, as a topic in the group its
	// followers alone see, with no replies; or deleted.
	Keep *bool `json:"keep" validate:"required"`
}

// GroupMoveRequest moves a chat into the group made for it.
type GroupMoveRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
	// The group, made by the viewer through POST /groups with from_chat.
	GroupID int64 `json:"group_id" validate:"required,numeric,min=1"`
}

// GroupMovedResponse is the group a chat became.
type GroupMovedResponse struct {
	GroupID int64 `json:"group_id"`
	// The topic its messages were kept in; 0 when they were not.
	TopicID int64 `json:"topic_id,omitempty"`
}

// KeepOutRequest takes the viewer's own messages out of what is kept, or
// puts them back.
type KeepOutRequest struct {
	ID  int64 `param:"id" validate:"required,numeric,min=1"`
	Out *bool `json:"out" validate:"required"`
}

// InviteRequest names an invite link by its code.
type InviteRequest struct {
	Code string `param:"code" validate:"required,max=32"`
}

// MessageFields is what a message says: words, a post, or both.
type MessageFields struct {
	// Its words, up to 1,000 characters. May be left out when it shares a
	// post.
	Text string `json:"text" validate:"omitempty"`
	// A post shared, which the writer may see: each reader sees it as they
	// may, never a copy.
	Post *PostRef `json:"post" validate:"omitempty"`
	// The message this one answers, in the same chat, which the writer
	// reads: quoted above it.
	ReplyTo int64 `json:"reply_to" validate:"omitempty,min=1"`
	// Its photos, in order: up to four, each added to the chat by the
	// writer with POST /messages/chats/{id}/photos and not yet sent. A
	// message may be photos alone. Not in a chat's first message.
	Photos []PhotoField `json:"photos" validate:"omitempty"`
	// Its voice note, added to the chat by the writer with POST
	// /messages/chats/{id}/voice-notes and not yet sent: a message with
	// one has no words, photos or post. Not in a chat's first message.
	VoiceNote *VoiceNoteField `json:"voice_note" validate:"omitempty"`
}

// VoiceNoteField is the voice note a message sends.
type VoiceNoteField struct {
	ID int64 `json:"id" validate:"required,numeric,min=1"`
}

// VoiceNoteResponse is a voice note in a message.
type VoiceNoteResponse struct {
	ID int64 `json:"id"`
	// Its length, in seconds.
	Duration float64 `json:"duration,omitempty"`
	// Its waveform: 48 numbers from 0 to 255, the loudest at 255.
	Peaks []int `json:"peaks,omitempty"`
	// Its address at message-service, which opens it, an M4A, for whoever
	// may read its message, a part of it when asked (Range). Read with the
	// viewer's own sign-in.
	URL string `json:"url,omitempty"`
}

// PhotoField is a photo a message sends, and what it shows, in words.
type PhotoField struct {
	ID int64 `json:"id" validate:"required,numeric,min=1"`
	// Up to 1,500 characters.
	Description string `json:"description" validate:"omitempty"`
}

// PhotoResponse is a photo in a message.
type PhotoResponse struct {
	ID int64 `json:"id"`
	// Its size in pixels, the largest kept: a message keeps its place
	// before the photo arrives.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
	// What it shows, in words, as its sender wrote it.
	Description string `json:"description,omitempty"`
	// The address of each size, at message-service, which opens it for
	// whoever may see it: square, small, medium, large, xlarge, xxlarge
	// and original, as a post's photo has. Read with the viewer's own
	// session, as any other route.
	URLs map[string]string `json:"urls,omitempty"`
}

// PostRef names a post by its id.
type PostRef struct {
	ID int64 `json:"id" validate:"required,numeric,min=1"`
}

// ChatRequest names a chat.
type ChatRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
}

// MessagesBrowseRequest is a page of a chat's messages, newest
// first.
type MessagesBrowseRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
	// Only those before this message, for the next page back.
	Before int64 `query:"before" validate:"omitempty,numeric"`
	// 30 unless said, at most 100.
	Limit uint64 `query:"limit" validate:"omitempty,numeric,max=100"`
}

// MessageAddRequest writes in a chat.
type MessageAddRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
	MessageFields
}

// MessageRequest names a message in a chat.
type MessageRequest struct {
	ID        int64 `param:"id" validate:"required,numeric,min=1"`
	MessageID int64 `param:"message_id" validate:"required,numeric,min=1"`
}

// ReadRequest marks a chat read as far as a message.
type ReadRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
	// The newest message read.
	MessageID int64 `json:"message_id" validate:"required,numeric,min=1"`
}

// SettingsEditRequest chooses who may message the viewer, and whether
// their messages go in other people's downloads. What is left out stays
// as it was.
type SettingsEditRequest struct {
	// `following`, people they follow (the default);
	// `following_followers`, and their followers; `anyone`; or `nobody`.
	// Anybody else's message waits as a request, but with `nobody`.
	Allow string `json:"allow" validate:"omitempty,oneof=following following_followers anyone nobody"`
	// Whether the messages they write go in the downloads of the others in
	// their chats; false, the default, leaves them out there.
	InDownloads *bool `json:"in_downloads"`
}

// --- What they send ---

// ChatResponse is a chat, as the viewer sees it.
type ChatResponse struct {
	ID int64 `json:"id"`
	// The network it is on: `activitypub`, here and the fediverse, or
	// `atproto`, Bluesky.
	Network string `json:"network"`
	// Whether it is a chat of two, to which nobody is added.
	Direct bool `json:"direct"`
	// Its name, given by an admin; left out when it has none.
	Name string `json:"name,omitempty"`
	// Its photo, in each size there is (`small`, `medium`, `large`,
	// `square`), at addresses that last a short while; left out when it
	// has none.
	Avatar map[string]responses.Image `json:"avatar_urls,omitempty"`
	// Where the viewer stands in it: `accepted`, or `request`, waiting for
	// them to accept.
	State string `json:"state"`
	// The viewer's role in it: `admin` or `follower`.
	Role string `json:"role"`
	// Everybody else in it, and those asked to be; those asking to join
	// by its invite link only for its admins.
	Followers []*FollowerResponse `json:"followers"`
	// Its invite link's code, for its admins, when it has one.
	InviteCode string `json:"invite_code,omitempty"`
	// Its timer, in seconds: a message sent while it is set vanishes that
	// long after it was sent, for everybody; 0 for off. Never on Bluesky.
	VanishAfter int64 `json:"vanish_after"`
	// Where it stands in becoming a group; left out when nobody asked.
	Group *GroupResponse `json:"group,omitempty"`
	// Whether it has a message from somebody else the viewer has not read.
	Unread bool `json:"unread"`
	// The newest message the viewer has read, 0 when none: theirs alone,
	// for a line above what is new to them, and never told to the others
	// (Nobody is tracked).
	ReadMessageID int64 `json:"read_message_id"`
	// Its newest message the viewer may see.
	LastMessage *MessageResponse `json:"last_message,omitempty"`
	CreatedAt   time.Time        `json:"created_at"`
	// When its newest message was written.
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

// GroupResponse is where a chat stands in becoming a group.
type GroupResponse struct {
	// `waiting`, through the day any follower may stop it; or `ready`,
	// while its admins may go on.
	Stage string `json:"stage"`
	// The admin who asked, and when.
	AskedBy int64     `json:"asked_by"`
	AskedAt time.Time `json:"asked_at"`
	// When its admins may go on, and when, if none has, it lapses.
	ReadyAt time.Time `json:"ready_at"`
	Lapses  time.Time `json:"lapses_at"`
	// Whether its messages are kept.
	Keep bool `json:"keep"`
	// Whether the viewer took their own messages out of what is kept.
	KeptOut bool `json:"kept_out"`
}

// FollowerResponse is somebody in a chat.
type FollowerResponse struct {
	responses.ActorBrief
	// `admin` or `follower`.
	Role string `json:"role"`
	// `accepted`; `request`, asked and not yet answered; or `asking`, asking
	// to join by the invite link.
	State string `json:"state"`
	// Somebody on another server that says, in its NodeInfo, that it keeps
	// messages encrypted, as this one does: their messages are drawn as
	// this server's people's.
	Sealed bool `json:"sealed,omitempty"`
}

// InviteResponse is a chat's invite link: its code, for whoever makes it,
// or what the link shows whoever opens it.
type InviteResponse struct {
	// The code, in the link the app makes of it.
	Code string `json:"code,omitempty"`
	// The chat's id, for its admin; for whoever opens the link, only once
	// they are in it.
	ChatID int64 `json:"chat_id,omitempty"`
	// What the link shows whoever opens it: its name, if any, and how many
	// are in it; never who.
	Name      string `json:"name,omitempty"`
	Followers int    `json:"followers"`
	// Where whoever opens it stands: "" when not in it, `asking`, or
	// `accepted`.
	State string `json:"state,omitempty"`
}

// MessageResponse is one message.
type MessageResponse struct {
	ID     int64 `json:"id"`
	ChatID int64 `json:"chat_id"`
	// Who wrote it.
	AuthorID int64 `json:"author_id"`
	// Its words; links in them are links, with no preview.
	Text string `json:"text"`
	// The post it shares, by id and kind: read by each reader with their
	// own permissions, through the post's own route.
	Post *entities.SharedPost `json:"post,omitempty"`
	// A notice the chat shows in place of words, in the name of whoever
	// did it: `group_asked`, an admin asked to make it a group, with
	// `keep`, whether its messages are kept; `group_stopped`, somebody
	// stopped it.
	Notice string `json:"notice,omitempty"`
	Keep   bool   `json:"keep,omitempty"`
	// With the notice `vanish`, the chat's timer then, in seconds; 0 for
	// off.
	VanishAfter int64     `json:"vanish_after,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	// When it vanishes, by its chat's timer when it was sent; left out for
	// never.
	VanishAt *time.Time `json:"vanish_at,omitempty"`
	// The message it answers, as the viewer may still read it.
	ReplyTo *QuoteResponse `json:"reply_to,omitempty"`
	// Who reacted, and with what: one emoji each, the earliest first.
	Reactions []ReactionResponse `json:"reactions,omitempty"`
	// Its photos, in order. In a chat's newest message, in the list of
	// chats, by id alone.
	Photos []PhotoResponse `json:"photos,omitempty"`
	// Its voice note. In a chat's newest message, in the list of chats, by
	// id alone.
	VoiceNote *VoiceNoteResponse `json:"voice_note,omitempty"`
	// The language its words are in, as a language tag without a region,
	// where the server can tell for sure and translates from it: somebody
	// else's message alone. An app offers Translate under one in another
	// language than the reader's (`private` of GET /translations/languages).
	Language string `json:"language,omitempty"`
}

// QuoteResponse is the message another answers: who wrote it and the start
// of what it says, up to 200 characters, for an app to cut shorter; or,
// when the viewer cannot read it any more, deleted, removed, or written
// before they joined, `gone` alone.
type QuoteResponse struct {
	ID       int64  `json:"id"`
	AuthorID int64  `json:"author_id,omitempty"`
	Text     string `json:"text,omitempty"`
	// Whether it shares a post.
	Post bool `json:"post,omitempty"`
	// How many photos it has.
	Photos int `json:"photos,omitempty"`
	// Whether it is a voice note.
	VoiceNote bool `json:"voice_note,omitempty"`
	Gone      bool `json:"gone,omitempty"`
}

// ReactionResponse is somebody's reaction to a message.
type ReactionResponse struct {
	PersonID int64  `json:"person_id"`
	Emoji    string `json:"emoji"`
}

// ReactionAddRequest reacts to a message with one emoji, in place of the
// one the viewer had.
type ReactionAddRequest struct {
	ID        int64  `param:"id" validate:"required,numeric,min=1"`
	MessageID int64  `param:"message_id" validate:"required,numeric,min=1"`
	Emoji     string `json:"emoji" validate:"required,max=32"`
}

// MessagesResponse is a page of messages, newest first.
type MessagesResponse struct {
	Data []*MessageResponse `json:"data"`
	// Whether there are older ones: ask with `before` the last one's id.
	HasMore bool `json:"has_more"`
}

// UnreadResponse is what waits for the viewer.
type UnreadResponse struct {
	// Chats with a message they have not read.
	Chats uint64 `json:"chats"`
	// Requests waiting for them to accept or decline.
	Requests uint64 `json:"requests"`
	// People asking to join, by its invite link, the chats they are an
	// admin of.
	Asking uint64 `json:"asking"`
}

// SettingsResponse is who may message the viewer, and whether their
// messages go in other people's downloads.
type SettingsResponse struct {
	// Their choice.
	Allow string `json:"allow"`
	// Whether the messages they write go in the downloads of the others in
	// their chats; false unless they said so.
	InDownloads bool `json:"in_downloads"`
	// Every choice, in the order they are offered.
	Choices []string `json:"choices"`
}

// PersonRequest is one person, by their id.
type PersonRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
}

// PersonResponse is whether the viewer may write to a person: a chat
// with them, or a request, by their choice. Which of the two is not said.
type PersonResponse struct {
	May bool `json:"may"`
}
