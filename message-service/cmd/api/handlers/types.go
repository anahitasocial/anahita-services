package handlers

import (
	"time"

	"anahita-libs/responses"
	"message/data/entities"
)

// --- What the routes take ---

// ConversationsBrowseRequest is a page of the viewer's conversations.
type ConversationsBrowseRequest struct {
	// `accepted`, those they are in, the default; or `request`, those
	// waiting for them to accept.
	State string `query:"state" validate:"omitempty,oneof=accepted request"`
	// How many to leave out, and how many to send: 30 unless said, at
	// most 100.
	Start uint64 `query:"start" validate:"omitempty,numeric"`
	Limit uint64 `query:"limit" validate:"omitempty,numeric,max=100"`
}

// ConversationAddRequest begins a conversation, or writes in the one there
// is with exactly these people.
type ConversationAddRequest struct {
	// The people to write to, here, besides the viewer: one to nine.
	People []int64 `json:"people" validate:"required,min=1,max=9,dive,required,numeric,min=1"`
	MessageFields
}

// MessageFields is what a message says: words, a post, or both.
type MessageFields struct {
	// Its words, up to 1,000 characters. May be left out when it shares a
	// post.
	Text string `json:"text" validate:"omitempty"`
	// A post shared, which the writer may see: each reader sees it as they
	// may, never a copy.
	Post *PostRef `json:"post" validate:"omitempty"`
}

// PostRef names a post by its id.
type PostRef struct {
	ID int64 `json:"id" validate:"required,numeric,min=1"`
}

// ConversationRequest names a conversation.
type ConversationRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
}

// MessagesBrowseRequest is a page of a conversation's messages, newest
// first.
type MessagesBrowseRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
	// Only those before this message, for the next page back.
	Before int64 `query:"before" validate:"omitempty,numeric"`
	// 30 unless said, at most 100.
	Limit uint64 `query:"limit" validate:"omitempty,numeric,max=100"`
}

// MessageAddRequest writes in a conversation.
type MessageAddRequest struct {
	ID int64 `param:"id" validate:"required,numeric,min=1"`
	MessageFields
}

// MessageRequest names a message in a conversation.
type MessageRequest struct {
	ID        int64 `param:"id" validate:"required,numeric,min=1"`
	MessageID int64 `param:"message_id" validate:"required,numeric,min=1"`
}

// ReadRequest marks a conversation read as far as a message.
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
	// their conversations; false, the default, leaves them out there.
	InDownloads *bool `json:"in_downloads"`
}

// --- What they send ---

// ConversationResponse is a conversation, as the viewer sees it.
type ConversationResponse struct {
	ID int64 `json:"id"`
	// The network it is on: `activitypub`, here and the fediverse, or
	// `atproto`, Bluesky.
	Network string `json:"network"`
	// Where the viewer stands in it: `accepted`, or `request`, waiting for
	// them to accept.
	State string `json:"state"`
	// Everybody else in it, but those who left.
	People []*responses.ActorBrief `json:"people"`
	// Whether it has a message from somebody else the viewer has not read.
	Unread bool `json:"unread"`
	// Its newest message the viewer may see.
	LastMessage *MessageResponse `json:"last_message,omitempty"`
	CreatedAt   time.Time        `json:"created_at"`
	// When its newest message was written.
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

// MessageResponse is one message.
type MessageResponse struct {
	ID             int64 `json:"id"`
	ConversationID int64 `json:"conversation_id"`
	// Who wrote it.
	AuthorID int64 `json:"author_id"`
	// Its words; links in them are links, with no preview.
	Text string `json:"text"`
	// The post it shares, by id and kind: read by each reader with their
	// own permissions, through the post's own route.
	Post      *entities.SharedPost `json:"post,omitempty"`
	CreatedAt time.Time            `json:"created_at"`
}

// MessagesResponse is a page of messages, newest first.
type MessagesResponse struct {
	Data []*MessageResponse `json:"data"`
	// Whether there are older ones: ask with `before` the last one's id.
	HasMore bool `json:"has_more"`
}

// UnreadResponse is what waits for the viewer.
type UnreadResponse struct {
	// Conversations with a message they have not read.
	Conversations uint64 `json:"conversations"`
	// Requests waiting for them to accept or decline.
	Requests uint64 `json:"requests"`
}

// SettingsResponse is who may message the viewer, and whether their
// messages go in other people's downloads.
type SettingsResponse struct {
	// Their choice.
	Allow string `json:"allow"`
	// Whether the messages they write go in the downloads of the others in
	// their conversations; false unless they said so.
	InDownloads bool `json:"in_downloads"`
	// Every choice, in the order they are offered.
	Choices []string `json:"choices"`
}
