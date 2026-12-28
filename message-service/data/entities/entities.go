// Package entities is what message-service keeps: chats, their
// followers, their messages, and who may message whom.
package entities

import (
	"time"

	"message/constants"
)

// Chat is between two people, or a few, on one network: a group in
// waiting, kept here until it becomes one (plans/done/direct-messages.md,
// Part 3).
type Chat struct {
	ID      int64
	Network string
	// A chat of two, begun with one other person: nobody is added to it.
	Direct bool
	// Its name, given by an admin; "" for none.
	Name string
	// Its photo's stored name; "" for none (constants.AvatarPath).
	AvatarFilename string
	// Its own key, sealed under the server's key, and which server key
	// that was (anahita-libs/crypt).
	SealedKey  string
	KeyVersion string
	StartedBy  int64
	// Its invite link's code, and the admin who made it; "" and 0 for
	// none.
	InviteCode string
	InviteBy   int64
	// Becoming a group: the admin who asked, and when; 0 and zero when
	// nobody asked, or it was stopped. Whether its messages are kept.
	GroupAskedBy int64
	GroupAskedAt time.Time
	GroupKeep    bool
	// Its timer, in seconds: a message sent while it is set vanishes that
	// long after (roadmap row 132 of anahita-web); 0 for off.
	VanishAfter int64
	// Its newest message; 0 and zero before the first.
	LastMessageID int64
	LastMessageAt time.Time
	CreatedAt     time.Time
	// Its followers, whatever their state.
	Followers []*Follower
}

// Follower is somebody in a chat, and where they stand in it.
type Follower struct {
	ChatID   int64
	PersonID int64
	// constants.RoleAdmin or RoleFollower.
	Role string
	// Somebody on another server (roadmap row 123, phase 2): never an
	// admin, and not keeping the chat alone.
	Remote bool
	// constants.StateAccepted, StateRequest, StateAsking, StateDeclined,
	// StateLeft or StateRemoved.
	State string
	// Whether they took their own messages out of what is kept when the
	// chat becomes a group.
	KeptOut bool
	// The newest message they read: theirs alone.
	LastReadID int64
	JoinedAt   time.Time
}

// Follower is the given person's place in it, or nil.
func (c *Chat) Follower(personID int64) *Follower {
	for _, m := range c.Followers {
		if m.PersonID == personID {
			return m
		}
	}
	return nil
}

// Remote says whether somebody on another server is in it, or asked to
// be: each message written in it is sent to them.
func (c *Chat) Remote() bool {
	for _, m := range c.Followers {
		if m.Remote && constants.Present(m.State) {
			return true
		}
	}
	return false
}

// IsAdmin says whether the given person is one of its admins, in it.
func (c *Chat) IsAdmin(personID int64) bool {
	f := c.Follower(personID)
	return f != nil && f.Role == constants.RoleAdmin && f.State == constants.StateAccepted
}

// GroupStage is where the chat stands in becoming a group, at a time:
// "" when nobody asked, or the go-ahead lapsed; GroupWaiting through the
// day any follower may stop it; GroupReady while its admins may go on.
func (c *Chat) GroupStage(now time.Time) string {
	if c.GroupAskedBy == 0 || c.GroupAskedAt.IsZero() {
		return ""
	}
	ready := c.GroupAskedAt.Add(constants.GroupNotice)
	switch {
	case now.Before(ready):
		return constants.GroupWaiting
	case now.Before(ready.Add(constants.GroupLapse)):
		return constants.GroupReady
	}
	return ""
}

// Present is how many are in it, or asked to be, or asking: those its
// limit counts.
func (c *Chat) Present() int {
	n := 0
	for _, f := range c.Followers {
		if constants.Present(f.State) {
			n++
		}
	}
	return n
}

// PersonIDs is everybody in it, whatever their state.
func (c *Chat) PersonIDs() []int64 {
	ids := make([]int64, 0, len(c.Followers))
	for _, m := range c.Followers {
		ids = append(ids, m.PersonID)
	}
	return ids
}

// Message is one message, as stored: its body sealed.
type Message struct {
	ID       int64
	ChatID   int64
	AuthorID int64
	// What seals Body: constants.SealChat.
	Seal      string
	Body      []byte
	CreatedAt time.Time
	// When it vanishes, by its chat's timer when it was added; zero for
	// never.
	VanishAt time.Time
	// Lasting, when adding it, keeps it whatever the chat's timer: a
	// notice, which tells of the chat and not of anybody's words.
	Lasting bool
}

// Body is what a message says, sealed as one: its words, and the post it
// shares, if any.
type Body struct {
	Text string      `json:"text"`
	Post *SharedPost `json:"post,omitempty"`
	// A notice the chat shows, written by the service in the name of
	// whoever did it, in place of words: constants.Notice….
	Notice string `json:"notice,omitempty"`
	// With NoticeGroupAsked, whether the messages are kept.
	Keep bool `json:"keep,omitempty"`
	// With NoticeVanish, the chat's timer now, in seconds; 0 for off.
	VanishAfter int64 `json:"vanish_after,omitempty"`
	// The message this one answers, in the same chat: quoted above it,
	// as each reader may still read it.
	ReplyTo int64 `json:"reply_to,omitempty"`
	// Its photos, in order, each with what it shows in words.
	Photos []PhotoRef `json:"photos,omitempty"`
	// Its voice note, by its id in message_voice_notes: a message that has
	// one has nothing else (anahita-web row 256).
	VoiceNote int64 `json:"voice_note,omitempty"`
}

// PhotoRef is a photo a message holds, by its id in message_photos, and
// its description, sealed with the message.
type PhotoRef struct {
	ID          int64  `json:"id"`
	Description string `json:"description,omitempty"`
}

// Photo is a photo added to a chat: sealed in every size under
// constants.PhotoFolder, and named by its message once that is sent.
type Photo struct {
	ID     int64
	ChatID int64
	// 0 until its message is sent.
	MessageID int64
	AddedBy   int64
	// Its files' name, before the size: {Name}_{size}.sealed.
	Name string
	// What it is once opened: image/jpeg or image/png.
	Mimetype string
	Width    int
	Height   int
	// What other servers fetch it by, made the first time its message
	// goes to them; "" until then.
	Token     string
	CreatedAt time.Time
}

// VoiceNote is a voice note added to a chat: one M4A, sealed under
// constants.VoiceNoteFolder, and named by its message once that is sent.
type VoiceNote struct {
	ID     int64
	ChatID int64
	// 0 until its message is sent.
	MessageID int64
	AddedBy   int64
	// Its file's name: {Name}.sealed.
	Name string
	// Its length, in milliseconds.
	DurationMS int
	// Its waveform, constants.VoiceNotePeaks numbers from 0 to 255.
	Peaks []int
	// What other servers fetch it by, made the first time its message
	// goes to them; "" until then.
	Token     string
	CreatedAt time.Time
}

// Reaction is the one emoji somebody reacted to a message with, sealed in
// Body with the chat's key.
type Reaction struct {
	MessageID int64
	PersonID  int64
	ChatID    int64
	Body      []byte
	CreatedAt time.Time
}

// SharedPost is a post shared in a message: read by each reader with their
// own permissions, never copied (plans/done/direct-messages.md, Part 3).
type SharedPost struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}
