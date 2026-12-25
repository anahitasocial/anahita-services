// Package entities is what message-service keeps: conversations, who is
// in them, their messages, and who may message whom.
package entities

import "time"

// Conversation is between two people, or a few, on one network.
type Conversation struct {
	ID      int64
	Network string
	// Its own key, sealed under the server's key, and which server key
	// that was (anahita-libs/crypt).
	SealedKey  string
	KeyVersion string
	StartedBy  int64
	// Its newest message; 0 and zero before the first.
	LastMessageID int64
	LastMessageAt time.Time
	CreatedAt     time.Time
	// Everybody in it, whatever their state.
	Members []*Member
}

// Member is somebody in a conversation, and where they stand in it.
type Member struct {
	ConversationID int64
	PersonID       int64
	// constants.StateAccepted, StateRequest, StateDeclined or StateLeft.
	State string
	// The newest message they read: theirs alone.
	LastReadID int64
	JoinedAt   time.Time
}

// Member is the given person's place in it, or nil.
func (c *Conversation) Member(personID int64) *Member {
	for _, m := range c.Members {
		if m.PersonID == personID {
			return m
		}
	}
	return nil
}

// PersonIDs is everybody in it, whatever their state.
func (c *Conversation) PersonIDs() []int64 {
	ids := make([]int64, 0, len(c.Members))
	for _, m := range c.Members {
		ids = append(ids, m.PersonID)
	}
	return ids
}

// Message is one message, as stored: its body sealed.
type Message struct {
	ID             int64
	ConversationID int64
	AuthorID       int64
	// What seals Body: constants.SealConversation.
	Seal      string
	Body      []byte
	CreatedAt time.Time
}

// Body is what a message says, sealed as one: its words, and the post it
// shares, if any.
type Body struct {
	Text string      `json:"text"`
	Post *SharedPost `json:"post,omitempty"`
}

// SharedPost is a post shared in a message: read by each reader with their
// own permissions, never copied (plans/direct-messages.md, Part 3).
type SharedPost struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}
