// Package servicecalls is the installation's services calling each other
// over HTTP, where there is no gRPC: import-export-worker asking
// activitypub-service and atproto-service to find a person or a post on
// another server and keep it (roadmap row 124), moderation-service
// asking them to send a report on to that server (row 177), and
// activitypub-service telling moderation-service of a report another
// server sent here (row 177), the services that take posts asking
// atproto-service how long a profile's posts may be (anahita-web row 224),
// auth-service handing moderation-service an appeal made at sign-in
// to an account that cannot be used (anahita-web row 158), and
// moderation-service asking message-service for the messages somebody
// reports (anahita-web row 123), and import-export-worker asking it for a
// person's chats, for their download; and, for messages with the
// fediverse, activitypub-service and message-service asking each other
// (row 123, phase 2): whether people here take part in the fediverse, a
// message to send, and a message from elsewhere to add or take back; and
// message-service asking translation-service for a message's words in
// another language, and their language (row 254).
//
// On a port of its own, Port, which the gateway never routes, so nothing
// from outside reaches it; and with TLS on, as everywhere but development,
// only a caller holding a certificate from the installation's authority is
// answered (anahita-libs/grpctls). Nobody signed in is involved: whoever
// calls has decided already that the person may.
package servicecalls

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"anahita-libs/grpctls"
)

// Port is where the calls are answered.
const Port = "8443"

// The two calls.
const (
	// PeoplePath finds a person by address: alice@mastodon.social, or a
	// Bluesky handle.
	PeoplePath = "/internal/people"
	// PostsPath finds a post by its ActivityPub id or its at:// address.
	PostsPath = "/internal/posts"
	// ReportsPath sends a report on, to the server of the reported post or
	// profile (roadmap row 177): activitypub-service sends a Flag in the
	// installation's name, atproto-service a report from the reporter's
	// Bluesky account.
	ReportsPath = "/internal/reports"
	// AbuseReportsPath is moderation-service's: a report from another
	// server, about something here, added as anybody's is (row 177).
	AbuseReportsPath = "/internal/abuse-reports"
	// AppealsPath is moderation-service's too: an appeal of a decision
	// about a person who cannot sign in, disabled or deleted by an
	// administrator, made on the sign-in page (anahita-web row 158).
	AppealsPath = "/internal/appeals"
	// PostLimitsPath is how long a profile's posts may be, and how large
	// their videos' caption files, where a network it posts to takes less
	// than the installation does: atproto-service says 300 letters and
	// 20,000 bytes for a profile with a Bluesky account connected
	// (anahita-web rows 224 and 231).
	PostLimitsPath = "/internal/post-limits"
	// MessagesPath is message-service's: the messages a person reports, and
	// the few before them, opened, as that person reads them (anahita-web
	// row 123).
	MessagesPath = "/internal/messages"
	// ChatsPath is message-service's too: a page of the
	// chats a person is in, for their download.
	ChatsPath = "/internal/chats"
	// ChatMessagesPath is a page of one of them's messages, oldest
	// first, opened, with those of anybody who keeps theirs out of other
	// people's downloads withheld.
	ChatMessagesPath = "/internal/chat-messages"
	// ChatPhotoPath is one photo of a message in one of them, opened, at
	// its largest size, for the download, by the same rules as the
	// messages (anahita-web row 250).
	ChatPhotoPath = "/internal/chat-photo"
	// ChatVoiceNotePath is the voice note of a message in one of them,
	// opened, for the download, by the same rules (anahita-web row 256).
	ChatVoiceNotePath = "/internal/chat-voice-note"
	// MessagePhotoPath is message-service's too: a photo of a message sent
	// to other servers, opened, at its largest size, by the token in its
	// address there, while its message is (anahita-web row 250).
	MessagePhotoPath = "/internal/message-photo"
	// MessageVoiceNotePath is message-service's too: the voice note of a
	// message sent to other servers, opened, by the token in its address
	// there, while its message is (anahita-web row 256).
	MessageVoiceNotePath = "/internal/message-voice-note"
	// FederatingPath is activitypub-service's: which of some people here
	// have turned on the fediverse, and so may be in a chat with somebody
	// on another server (anahita-web row 123, phase 2).
	FederatingPath = "/internal/federating"
	// SealedPeoplePath is activitypub-service's too: which of some people
	// on other servers are on a server that says, in its NodeInfo, that it
	// keeps messages encrypted, as Anahita does.
	SealedPeoplePath = "/internal/sealed-people"
	// OutgoingMessagesPath is message-service's: a message to send to the
	// people of its chat on other servers, opened, with who it goes to.
	OutgoingMessagesPath = "/internal/outgoing-messages"
	// RemoteMessagesPath is message-service's too: a message from somebody
	// on another server, added (POST) in its chat, found or begun; or
	// taken back by its author (DELETE).
	RemoteMessagesPath = "/internal/remote-messages"
	// OutgoingReactionsPath is message-service's too: a person's reaction
	// to a message, opened, "" when they have none, with who in its chat
	// it goes to.
	OutgoingReactionsPath = "/internal/outgoing-reactions"
	// RemoteReactionsPath is message-service's too: a reaction from
	// somebody on another server or on Bluesky, added (POST) in place of
	// theirs, or taken back (DELETE).
	RemoteReactionsPath = "/internal/remote-reactions"
	// BlueskyMessagesPath is message-service's: a message from a chat on
	// Bluesky, as one person here's account read it, added in its chat,
	// or in a new one (anahita-web row 123, phase 5).
	BlueskyMessagesPath = "/internal/bluesky-messages"
	// BlueskyChatStatesPath is message-service's too: a person here who
	// accepted a chat on Bluesky, or left it there.
	BlueskyChatStatesPath = "/internal/bluesky-chat-states"
	// BlueskyRemovalsPath is message-service's too: a message a person here
	// deleted on Bluesky, which Bluesky deletes for them alone, taken out
	// of their own view here.
	BlueskyRemovalsPath = "/internal/bluesky-removals"
	// BlueskyLookingPath is atproto-service's: a person here has Messages
	// open, and their chats on Bluesky are read at once, and often while
	// they do (`person_id`).
	BlueskyLookingPath = "/internal/bluesky-looking"
	// BlueskySendsPath is atproto-service's too: a message written here in
	// a chat on Bluesky, sent there at once as its author's account.
	BlueskySendsPath = "/internal/bluesky-sends"
	// BlueskyChatActionsPath is atproto-service's too: what a person here
	// did in a chat on Bluesky that Bluesky keeps for them as well: accept
	// it, leave it, read it, remove a message from their own view.
	BlueskyChatActionsPath = "/internal/bluesky-chat-actions"
	// TranslationsPath is translation-service's: a message's words
	// translated by a provider the installation runs itself, never one
	// elsewhere, for a message is private (anahita-web row 254). Nothing
	// of it is kept.
	TranslationsPath = "/internal/translations"
	// LanguagesPath is translation-service's too: the language of some
	// messages' words, among those a provider the installation runs
	// itself translates from, where it can be told for sure.
	LanguagesPath = "/internal/languages"
	// BlueskyConvosPath is atproto-service's too: whether a person here
	// may write to somebody on Bluesky, as their account, and the chat of
	// two between them there, begun when asked to.
	BlueskyConvosPath = "/internal/bluesky-convos"
)

// BlueskyMessage is a message from a chat on Bluesky, as the account of
// one person here, the reader, read it: who wrote it, somebody here or on
// Bluesky; its words; the message it answers; and when it was written.
// A chat not known yet (no ChatID) is begun with the people given,
// everybody in it known, the reader and the author among them. Requested
// is a chat the reader has not accepted on Bluesky; History, a message
// brought in with a chat's past, read already.
type BlueskyMessage struct {
	ChatID    int64     `json:"chat_id,omitempty"`
	Reader    int64     `json:"reader"`
	People    []int64   `json:"people,omitempty"`
	AuthorID  int64     `json:"author_id"`
	Text      string    `json:"text"`
	ReplyTo   int64     `json:"reply_to,omitempty"`
	SentAt    time.Time `json:"sent_at"`
	Group     bool      `json:"group,omitempty"`
	Name      string    `json:"name,omitempty"`
	Requested bool      `json:"requested,omitempty"`
	History   bool      `json:"history,omitempty"`
}

// BlueskyChatState is a person here who accepted a chat on Bluesky
// ("accepted") or left it there ("left").
type BlueskyChatState struct {
	ChatID   int64  `json:"chat_id"`
	PersonID int64  `json:"person_id"`
	State    string `json:"state"`
}

// BlueskyRemoval is a message a person here deleted on Bluesky.
type BlueskyRemoval struct {
	MessageID int64 `json:"message_id"`
	PersonID  int64 `json:"person_id"`
}

// BlueskySend is a message written here in a chat on Bluesky: its words,
// the post it shares, its author, and the message it answers.
//
// ConvoID is the chat on Bluesky for a chat here that is not kept as one
// yet: begun here with its first message, and kept as that chat once the
// message is there.
type BlueskySend struct {
	MessageID int64  `json:"message_id"`
	ChatID    int64  `json:"chat_id"`
	ConvoID   string `json:"convo_id,omitempty"`
	AuthorID  int64  `json:"author_id"`
	Text      string `json:"text"`
	PostID    int64  `json:"post_id,omitempty"`
	ReplyTo   int64  `json:"reply_to,omitempty"`
}

// Why a message written here was not sent to Bluesky (BlueskySent).
const (
	// The author has no Bluesky account connected here that allows
	// direct messages.
	BlueskyNoAccount = "no_account"
	// Bluesky refuses: a block, the others' choice of who may message
	// them, or a chat that is locked.
	BlueskyRefused = "refused"
	// Longer than Bluesky takes.
	BlueskyTooLong = "too_long"
)

// BlueskyConvoAsked asks, for a person here, about a chat of two on
// Bluesky with somebody there (WithID, kept here as anybody on Bluesky
// is): whether they may write to them, and, with Begin, the chat between
// them, begun there if there is none.
type BlueskyConvoAsked struct {
	PersonID int64 `json:"person_id"`
	WithID   int64 `json:"with_id"`
	Begin    bool  `json:"begin,omitempty"`
}

// BlueskyConvo is the answer: why not (BlueskyNoAccount, BlueskyRefused),
// or, with Begin, the chat on Bluesky, and the chat here it is kept as, 0
// for none yet.
type BlueskyConvo struct {
	Refused string `json:"refused,omitempty"`
	ConvoID string `json:"convo_id,omitempty"`
	ChatID  int64  `json:"chat_id,omitempty"`
}

// BlueskySent is the answer: nothing when it was sent, or why not.
type BlueskySent struct {
	Refused string `json:"refused,omitempty"`
}

// BlueskyChatAction is what a person here did in a chat on Bluesky:
// "accept", "leave", "read" (up to MessageID), "remove" (MessageID, from
// their own view) or "react" (to MessageID: Emoji, "" for none, in place
// of Previous, "" when they had none).
type BlueskyChatAction struct {
	ChatID    int64  `json:"chat_id"`
	PersonID  int64  `json:"person_id"`
	Action    string `json:"action"`
	MessageID int64  `json:"message_id,omitempty"`
	Emoji     string `json:"emoji,omitempty"`
	Previous  string `json:"previous,omitempty"`
}

// The actions of BlueskyChatAction.
const (
	BlueskyAccept = "accept"
	BlueskyLeave  = "leave"
	BlueskyRead   = "read"
	BlueskyRemove = "remove"
	BlueskyReact  = "react"
)

// OutgoingReaction is a person's reaction to a message, to send to the
// others in its chat elsewhere: its emoji, "" when they have none now,
// and those others, here and elsewhere.
type OutgoingReaction struct {
	MessageID int64   `json:"message_id"`
	ChatID    int64   `json:"chat_id"`
	PersonID  int64   `json:"person_id"`
	Emoji     string  `json:"emoji"`
	People    []int64 `json:"people"`
}

// RemoteReaction is a reaction from somebody on another server or on
// Bluesky to a message here: who, to what, and the emoji. Added, what is
// not one emoji is taken as ❤️, as a Mastodon favourite is; taken back
// with an Emoji, it is taken back only while it is still that one.
type RemoteReaction struct {
	MessageID int64  `json:"message_id"`
	PersonID  int64  `json:"person_id"`
	Emoji     string `json:"emoji,omitempty"`
}

// OutgoingMessage is a message to send: its words, the post it shares, who
// wrote it, the others in its chat, here and elsewhere, the message it
// answers, the chat's message before it, by which it is threaded, and its
// photos.
type OutgoingMessage struct {
	ID       int64           `json:"id"`
	ChatID   int64           `json:"chat_id"`
	AuthorID int64           `json:"author_id"`
	Text     string          `json:"text"`
	PostID   int64           `json:"post_id,omitempty"`
	People   []int64         `json:"people"`
	ReplyTo  int64           `json:"reply_to,omitempty"`
	Previous int64           `json:"previous,omitempty"`
	Photos   []OutgoingPhoto `json:"photos,omitempty"`
	// Its voice note, if it is one (anahita-web row 256).
	VoiceNote *OutgoingVoiceNote `json:"voice_note,omitempty"`
	CreatedAt time.Time          `json:"created_at"`
}

// OutgoingVoiceNote is the voice note of a message to send: the token other
// servers fetch it by (MessageVoiceNotePath), and its length in seconds.
type OutgoingVoiceNote struct {
	Token    string  `json:"token"`
	Duration float64 `json:"duration"`
}

// OutgoingPhoto is a photo of a message to send: the token other servers
// fetch it by (MessagePhotoPath), what it is, its size in pixels, and its
// description.
type OutgoingPhoto struct {
	Token       string `json:"token"`
	Mimetype    string `json:"mimetype"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Description string `json:"description,omitempty"`
}

// RemoteMessage is a message from somebody on another server: its author,
// the people it names besides them, here and elsewhere, its words, and
// what activitypub-service found of where it goes: the chat, by the
// message it answers or the conversation it names, or none, for
// message-service to find by its people or begin. Limited is a message
// from a server the installation limits: a chat it begins is a request,
// whatever anybody's choice.
type RemoteMessage struct {
	AuthorID int64         `json:"author_id"`
	People   []int64       `json:"people"`
	ChatID   int64         `json:"chat_id,omitempty"`
	ReplyTo  int64         `json:"reply_to,omitempty"`
	Text     string        `json:"text"`
	Limited  bool          `json:"limited,omitempty"`
	Photos   []RemotePhoto `json:"photos,omitempty"`
	// The sound that came with it, fetched by activitypub-service, for
	// message-service to make into a voice note (anahita-web row 256).
	VoiceNote *RemoteVoiceNote `json:"voice_note,omitempty"`
}

// RemoteVoiceNote is a sound that came with a message from another server:
// its bytes, as its server sent them, up to VoiceNoteMaxBytes.
type RemoteVoiceNote struct {
	Content []byte `json:"content"`
	// The line the message's words end with when it cannot be made into a
	// voice note, too long or no sound: the 📎 line, with the note's
	// address, as for anything else not kept.
	Unmade string `json:"unmade,omitempty"`
}

// VoiceNoteMaxBytes is the largest sound fetched with a message from
// another server: a voice note's largest recording.
const VoiceNoteMaxBytes = 10 << 20

// RemotePhoto is a picture that came with a message from another server,
// fetched and checked by activitypub-service, no larger than a photo's
// largest size: its bytes, and what its author said it shows.
type RemotePhoto struct {
	Content     []byte `json:"content"`
	Description string `json:"description,omitempty"`
}

// RemoteMessageMaxBytes is the most a RemoteMessage may be: four photos
// at their largest and a sound, written out as JSON writes bytes.
const RemoteMessageMaxBytes = 64 << 20

// ReceivedMessage is the answer: the message added, and its chat.
type ReceivedMessage struct {
	ID     int64 `json:"id"`
	ChatID int64 `json:"chat_id"`
}

// Federating is the answer: those of the people asked about who have
// turned on the fediverse; and to SealedPeoplePath, those on a server
// that keeps messages encrypted.
type Federating struct {
	People []int64 `json:"people"`
}

// Chat is one chat a person is in: its network, the
// others in it, and when it began.
type Chat struct {
	ID        int64     `json:"id"`
	Network   string    `json:"network"`
	People    []int64   `json:"people"`
	CreatedAt time.Time `json:"created_at"`
}

// MessagesAsked is what is asked for: who reports, in which chat,
// and the messages they picked.
type MessagesAsked struct {
	ReporterID int64   `json:"reporter_id"`
	ChatID     int64   `json:"chat_id"`
	MessageIDs []int64 `json:"message_ids"`
}

// Excerpt is the answer: whose messages were picked, and those messages
// with the few before them, oldest first.
type Excerpt struct {
	AuthorID int64            `json:"author_id"`
	Messages []ExcerptMessage `json:"messages"`
}

// ExcerptMessage is one message, as another service is given it: its
// words and the post it shared; in a report, whether the reporter picked
// it; in a download, whether its author kept it out (Withheld, with no
// words and no post).
type ExcerptMessage struct {
	ID        int64     `json:"id"`
	AuthorID  int64     `json:"author_id"`
	Text      string    `json:"text,omitempty"`
	PostID    int64     `json:"post_id,omitempty"`
	Picked    bool      `json:"picked,omitempty"`
	Withheld  bool      `json:"withheld,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	// Its photos (anahita-web row 250). In a report, those of a message
	// the reporter picked are copied, each in its medium size, sealed, to
	// Path; the others' are counted, with no Path.
	Photos []ExcerptPhoto `json:"photos,omitempty"`
	// Its voice note (anahita-web row 256). In a report, that of a
	// message the reporter picked is copied, sealed, to its Path, as a
	// photo is.
	VoiceNote *ExcerptVoiceNote `json:"voice_note,omitempty"`
}

// ExcerptVoiceNote is the voice note of a message given to another
// service.
type ExcerptVoiceNote struct {
	// Its id in message-service: in a download, what ChatVoiceNote reads
	// it by.
	ID int64 `json:"id,omitempty"`
	// How long it plays, in whole seconds, and its waveform, as a
	// message's.
	Duration int   `json:"duration"`
	Peaks    []int `json:"peaks,omitempty"`
	// Where its copy is, sealed with Key under ReportedPhotosPrefix, as
	// ExcerptPhoto's; "" when it was not copied.
	Path string `json:"path,omitempty"`
	Key  string `json:"key,omitempty"`
}

// ReportedPhotosPrefix is where the copies of the photos in a report are
// kept, sealed, one folder for each report: kept as long as the report,
// whatever becomes of the message and its chat.
const ReportedPhotosPrefix = "assets/v1/moderation-service/reported/"

// ExcerptPhoto is a photo of a message given to another service.
type ExcerptPhoto struct {
	// Its id in message-service: in a download, what ChatPhoto reads it
	// by.
	ID int64 `json:"id,omitempty"`
	// Where its copy is, sealed with Key under ReportedPhotosPrefix; ""
	// when it was not copied.
	Path string `json:"path,omitempty"`
	// The key it is sealed with, itself sealed under the server's key
	// (crypt.NewDataKey), which message-service and moderation-service
	// both hold.
	Key         string `json:"key,omitempty"`
	Mimetype    string `json:"mimetype,omitempty"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	Description string `json:"description,omitempty"`
}

// ReportedPhotoBound is what a reported photo's copy is bound to as it is
// sealed: where it is kept, so that no copy can be moved to another
// report.
func ReportedPhotoBound(path string) []byte {
	return []byte("anahita reported photo\x00" + path)
}

// PostLimit is the answer: the most characters a profile's post may have,
// and the most bytes a caption file of its videos may, each 0 where
// nothing here limits it beyond the installation's own.
type PostLimit struct {
	MaxLength       int   `json:"max_length"`
	CaptionMaxBytes int64 `json:"caption_max_bytes,omitempty"`
}

// ServerReport is a report another server sent: what it is about here, the
// server, and its words.
type ServerReport struct {
	TargetID int64  `json:"target_id"`
	Server   string `json:"server"`
	Content  string `json:"content"`
}

// Appeal is an appeal made at sign-in: the decision, by its id in the
// moderation log, the person appealing, whose password or code was just
// checked, and their words.
type Appeal struct {
	LogID    int64  `json:"log_id"`
	PersonID int64  `json:"person_id"`
	Text     string `json:"text"`
}

// Report is what is sent on: the post or profile reported, the words, and
// for Bluesky, who reported it and Bluesky's name for the reason.
type Report struct {
	TargetID int64  `json:"target_id"`
	Content  string `json:"content"`
	// Bluesky's alone: a report there is the reporter's own.
	ReporterID    int64  `json:"reporter_id,omitempty"`
	AtprotoReason string `json:"atproto_reason,omitempty"`
}

// Sent is the answer to a report sent on: where it went, a server's name,
// or bsky.app.
type Sent struct {
	To string `json:"to"`
}

// Found is the answer: what was found, as kept here.
type Found struct {
	ID int64 `json:"id"`
}

// Refusal is the answer when nothing was found, with why.
type Refusal struct {
	Error string `json:"error"`
}

// What a call can come to, besides an id.
var (
	// ErrNotFound: nobody, or nothing that can be kept, at that address.
	ErrNotFound = errors.New("not found")
	// ErrRefused: on a server, or an account, the installation refuses.
	ErrRefused = errors.New("refused")
	// ErrNotFederating: the installation does not take part in that network.
	ErrNotFederating = errors.New("not federating")
	// ErrFailed: the other server could not be reached or understood.
	ErrFailed = errors.New("failed")
	// ErrTooMany: the caller, or whoever it speaks for, asked too often.
	ErrTooMany = errors.New("too many")
	// ErrAppealed: the decision has been appealed already, once being all.
	ErrAppealed = errors.New("appealed already")
	// ErrClosed: the time to appeal the decision is over.
	ErrClosed = errors.New("appeal closed")
	// ErrMixed: the messages picked are not all one other person's.
	ErrMixed = errors.New("not one author")
)

// TextToTranslate is a message's words, and the language wanted.
type TextToTranslate struct {
	Text string `json:"text"`
	// The language it is in, where it is known; detected otherwise.
	From string `json:"from,omitempty"`
	// The language wanted, as a language tag.
	To string `json:"to"`
}

// TranslatedText is a message's words in the language asked for.
type TranslatedText struct {
	Text string `json:"text"`
	// The language it was in.
	From string `json:"from"`
	// What translated it: `bergamot`.
	Provider string `json:"provider"`
}

// TextsToTell are messages' words, whose languages are asked for.
type TextsToTell struct {
	Texts []string `json:"texts"`
}

// ToldLanguages are their languages, in the same order: "" where one
// cannot be told.
type ToldLanguages struct {
	Languages []string `json:"languages"`
}

// TranslationRefused is a translation that cannot be made: Code is
// `language_unknown`, `same_language` or `pair_unsupported`, as the
// installation's own route says it.
type TranslationRefused struct {
	Code string
}

func (e *TranslationRefused) Error() string { return "translation refused: " + e.Code }

// MostToTell is the most texts told in one call.
const MostToTell = 100

// Serve answers handler on Port, and returns only if it cannot.
func Serve(handler http.Handler) error {
	config, err := grpctls.InternalServerConfig()
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              ":" + Port,
		Handler:           handler,
		TLSConfig:         config,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("servicecalls: answering on :%s, TLS %v", Port, config != nil)
	if config != nil {
		return server.ListenAndServeTLS("", "")
	}
	return server.ListenAndServe()
}

// Answer writes a call's answer: the id, or the refusal with its status.
func Answer(w http.ResponseWriter, status int, id int64, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if status == http.StatusOK {
		_ = json.NewEncoder(w).Encode(Found{ID: id})
		return
	}
	_ = json.NewEncoder(w).Encode(Refusal{Error: reason})
}

// Client calls the services.
type Client struct {
	http   *http.Client
	scheme string
	// Port, but in this package's tests.
	port string
}

// NewClient is a client presenting this service's certificate, or plain
// HTTP in development.
func NewClient(timeout time.Duration) (*Client, error) {
	config, err := grpctls.InternalClientConfig()
	if err != nil {
		return nil, err
	}
	client := &Client{http: &http.Client{Timeout: timeout}, scheme: "http", port: Port}
	if config != nil {
		client.scheme = "https"
		client.http.Transport = &http.Transport{TLSClientConfig: config.Clone()}
	}
	return client, nil
}

// Person asks the service at host (activitypub-service, atproto-service) to
// find somebody by address and keep them; their node's id here.
func (c *Client) Person(ctx context.Context, host, address string) (int64, error) {
	return c.call(ctx, host, PeoplePath, url.Values{"address": {address}})
}

// Post asks it to find a post by its address and keep it.
func (c *Client) Post(ctx context.Context, host, uri string) (int64, error) {
	return c.call(ctx, host, PostsPath, url.Values{"uri": {uri}})
}

func (c *Client) call(ctx context.Context, host, path string, query url.Values) (int64, error) {
	address := fmt.Sprintf("%s://%s:%s%s?%s", c.scheme, host, c.port, path, query.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		var found Found
		if err := json.NewDecoder(res.Body).Decode(&found); err != nil || found.ID == 0 {
			return 0, fmt.Errorf("%w: an answer with no id", ErrFailed)
		}
		return found.ID, nil
	case http.StatusNotFound:
		return 0, ErrNotFound
	case http.StatusForbidden:
		return 0, ErrRefused
	case http.StatusConflict:
		return 0, ErrNotFederating
	default:
		return 0, fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}

// SendReport asks the service at host to send a report on, and answers
// where it went.
func (c *Client) SendReport(ctx context.Context, host string, report Report) (string, error) {
	body, err := json.Marshal(report)
	if err != nil {
		return "", err
	}
	address := fmt.Sprintf("%s://%s:%s%s", c.scheme, host, c.port, ReportsPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		var sent Sent
		if err := json.NewDecoder(res.Body).Decode(&sent); err != nil || sent.To == "" {
			return "", fmt.Errorf("%w: an answer with no destination", ErrFailed)
		}
		return sent.To, nil
	case http.StatusNotFound:
		return "", ErrNotFound
	case http.StatusForbidden:
		return "", ErrRefused
	case http.StatusConflict:
		return "", ErrNotFederating
	default:
		return "", fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}

// PostLimit asks the service at host how long a profile's posts may be,
// and how large their caption files: 0 where it does not limit them.
func (c *Client) PostLimit(ctx context.Context, host string, profileID int64) (PostLimit, error) {
	query := url.Values{"profile_id": {fmt.Sprint(profileID)}}
	address := fmt.Sprintf("%s://%s:%s%s?%s", c.scheme, host, c.port, PostLimitsPath, query.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return PostLimit{}, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return PostLimit{}, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return PostLimit{}, fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
	var limit PostLimit
	if err := json.NewDecoder(res.Body).Decode(&limit); err != nil || limit.MaxLength < 0 || limit.CaptionMaxBytes < 0 {
		return PostLimit{}, fmt.Errorf("%w: an answer with no limit", ErrFailed)
	}
	return limit, nil
}

// AnswerPostLimit writes how long a profile's posts may be, and how large
// their caption files: 0 for no limit of the service's own.
func AnswerPostLimit(w http.ResponseWriter, limit PostLimit) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(limit)
}

// AnswerSent writes where a report went.
func AnswerSent(w http.ResponseWriter, to string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(Sent{To: to})
}

// AddServerReport asks moderation-service, at host, to add a report from
// another server; the case it joined.
func (c *Client) AddServerReport(ctx context.Context, host string, report ServerReport) (int64, error) {
	body, err := json.Marshal(report)
	if err != nil {
		return 0, err
	}
	address := fmt.Sprintf("%s://%s:%s%s", c.scheme, host, c.port, AbuseReportsPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		var found Found
		if err := json.NewDecoder(res.Body).Decode(&found); err != nil || found.ID == 0 {
			return 0, fmt.Errorf("%w: an answer with no id", ErrFailed)
		}
		return found.ID, nil
	case http.StatusNotFound:
		return 0, ErrNotFound
	case http.StatusTooManyRequests:
		return 0, ErrTooMany
	default:
		return 0, fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}

// AddAppeal asks moderation-service, at host, to file an appeal made at
// sign-in; the appeal's id.
func (c *Client) AddAppeal(ctx context.Context, host string, appeal Appeal) (int64, error) {
	body, err := json.Marshal(appeal)
	if err != nil {
		return 0, err
	}
	address := fmt.Sprintf("%s://%s:%s%s", c.scheme, host, c.port, AppealsPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		var found Found
		if err := json.NewDecoder(res.Body).Decode(&found); err != nil || found.ID == 0 {
			return 0, fmt.Errorf("%w: an answer with no id", ErrFailed)
		}
		return found.ID, nil
	case http.StatusNotFound:
		return 0, ErrNotFound
	case http.StatusConflict:
		return 0, ErrAppealed
	case http.StatusGone:
		return 0, ErrClosed
	default:
		return 0, fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}

// AnswerExcerpt writes the messages asked for.
func AnswerExcerpt(w http.ResponseWriter, excerpt Excerpt) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(excerpt)
}

// Messages asks message-service, at host, for the messages a person
// reports: ErrNotFound when they are not that person's to report, in a
// chat they are in, and ErrMixed when they are not all one other
// person's.
func (c *Client) Messages(ctx context.Context, host string, asked MessagesAsked) (Excerpt, error) {
	body, err := json.Marshal(asked)
	if err != nil {
		return Excerpt{}, err
	}
	address := fmt.Sprintf("%s://%s:%s%s", c.scheme, host, c.port, MessagesPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return Excerpt{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return Excerpt{}, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		var excerpt Excerpt
		if err := json.NewDecoder(res.Body).Decode(&excerpt); err != nil || excerpt.AuthorID == 0 {
			return Excerpt{}, fmt.Errorf("%w: an answer with no author", ErrFailed)
		}
		return excerpt, nil
	case http.StatusNotFound:
		return Excerpt{}, ErrNotFound
	case http.StatusBadRequest:
		return Excerpt{}, ErrMixed
	default:
		return Excerpt{}, fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}

// AnswerJSON writes what was asked for.
func AnswerJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(value)
}

// Chats asks message-service, at host, for a page of the
// chats a person is in.
func (c *Client) Chats(ctx context.Context, host string, personID int64, offset, limit uint64) ([]Chat, error) {
	query := url.Values{
		"person_id": {fmt.Sprint(personID)},
		"offset":    {fmt.Sprint(offset)},
		"limit":     {fmt.Sprint(limit)},
	}
	list := []Chat{}
	return list, c.get(ctx, host, ChatsPath, query, &list)
}

// ChatMessages asks message-service, at host, for a page of a
// chat's messages, oldest first, after afterID, as the person may
// have them in their download.
func (c *Client) ChatMessages(ctx context.Context, host string, personID, chatID, afterID int64, limit uint64) ([]ExcerptMessage, error) {
	query := url.Values{
		"person_id": {fmt.Sprint(personID)},
		"chat_id":   {fmt.Sprint(chatID)},
		"after":     {fmt.Sprint(afterID)},
		"limit":     {fmt.Sprint(limit)},
	}
	list := []ExcerptMessage{}
	return list, c.get(ctx, host, ChatMessagesPath, query, &list)
}

// ChatPhoto asks message-service, at host, for a photo of a message in a
// chat a person is in, for their download: the photo, opened, and what it
// is. ErrNotFound when it is not theirs to have.
func (c *Client) ChatPhoto(ctx context.Context, host string, personID, chatID, photoID int64) ([]byte, string, error) {
	query := url.Values{
		"person_id": {fmt.Sprint(personID)},
		"chat_id":   {fmt.Sprint(chatID)},
		"photo_id":  {fmt.Sprint(photoID)},
	}
	return c.photo(ctx, host, ChatPhotoPath, query)
}

// ChatVoiceNote asks message-service, at host, for the voice note of a
// message in a chat a person is in, for their download, by the rules
// ChatPhoto keeps. ErrNotFound when it is not theirs to have.
func (c *Client) ChatVoiceNote(ctx context.Context, host string, personID, chatID, voiceNoteID int64) ([]byte, string, error) {
	query := url.Values{
		"person_id":     {fmt.Sprint(personID)},
		"chat_id":       {fmt.Sprint(chatID)},
		"voice_note_id": {fmt.Sprint(voiceNoteID)},
	}
	return c.photo(ctx, host, ChatVoiceNotePath, query)
}

// MessagePhoto asks message-service, at host, for the photo of a message
// sent to other servers that this token names, opened, at its largest
// size, with what it is: ErrNotFound when there is none, or its message
// is gone.
func (c *Client) MessagePhoto(ctx context.Context, host, token string) ([]byte, string, error) {
	return c.photo(ctx, host, MessagePhotoPath, url.Values{"token": {token}})
}

// MessageVoiceNote asks message-service, at host, for the voice note of a
// message sent to other servers that this token names, opened, with what
// it is: ErrNotFound when there is none, or its message is gone.
func (c *Client) MessageVoiceNote(ctx context.Context, host, token string) ([]byte, string, error) {
	return c.photo(ctx, host, MessageVoiceNotePath, url.Values{"token": {token}})
}

// photo reads a photo, or a voice note, message-service answers with.
func (c *Client) photo(ctx context.Context, host, path string, query url.Values) ([]byte, string, error) {
	address := fmt.Sprintf("%s://%s:%s%s?%s", c.scheme, host, c.port, path, query.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, "", err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, "", ErrNotFound
	default:
		return nil, "", fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
	// A photo's largest size, and a voice note, are under 4 MB, as the
	// file service keeps them.
	content, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrFailed, err)
	}
	return content, res.Header.Get("Content-Type"), nil
}

// get asks for something and reads the answer into into.
func (c *Client) get(ctx context.Context, host, path string, query url.Values, into any) error {
	address := fmt.Sprintf("%s://%s:%s%s?%s", c.scheme, host, c.port, path, query.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		if err := json.NewDecoder(res.Body).Decode(into); err != nil {
			return fmt.Errorf("%w: %v", ErrFailed, err)
		}
		return nil
	case http.StatusNotFound:
		return ErrNotFound
	default:
		return fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}

// SealedPeople asks activitypub-service, at host, which of these people
// on other servers are on a server that keeps messages encrypted. The
// answer is a Federating, the same list of ids.
func (c *Client) SealedPeople(ctx context.Context, host string, people []int64) ([]int64, error) {
	ids := make([]string, len(people))
	for i, id := range people {
		ids[i] = fmt.Sprint(id)
	}
	var answer Federating
	if err := c.get(ctx, host, SealedPeoplePath, url.Values{"people": {strings.Join(ids, ",")}}, &answer); err != nil {
		return nil, err
	}
	return answer.People, nil
}

// Federating asks activitypub-service, at host, which of these people
// have turned on the fediverse.
func (c *Client) Federating(ctx context.Context, host string, people []int64) ([]int64, error) {
	ids := make([]string, len(people))
	for i, id := range people {
		ids[i] = fmt.Sprint(id)
	}
	var answer Federating
	if err := c.get(ctx, host, FederatingPath, url.Values{"people": {strings.Join(ids, ",")}}, &answer); err != nil {
		return nil, err
	}
	return answer.People, nil
}

// OutgoingMessage asks message-service, at host, for a message to send.
func (c *Client) OutgoingMessage(ctx context.Context, host string, messageID int64) (OutgoingMessage, error) {
	var message OutgoingMessage
	err := c.get(ctx, host, OutgoingMessagesPath, url.Values{"message": {fmt.Sprint(messageID)}}, &message)
	return message, err
}

// AddRemoteMessage asks message-service, at host, to add a message from
// another server: ErrRefused when nobody here named takes it, ErrNotFound
// when the chat named is not one its author is in.
func (c *Client) AddRemoteMessage(ctx context.Context, host string, message RemoteMessage) (ReceivedMessage, error) {
	var received ReceivedMessage
	err := c.send(ctx, http.MethodPost, host, RemoteMessagesPath, nil, message, &received)
	return received, err
}

// DeleteRemoteMessage asks message-service, at host, to delete a message
// its author on another server took back.
func (c *Client) DeleteRemoteMessage(ctx context.Context, host string, messageID, authorID int64) error {
	query := url.Values{"id": {fmt.Sprint(messageID)}, "author_id": {fmt.Sprint(authorID)}}
	return c.send(ctx, http.MethodDelete, host, RemoteMessagesPath, query, nil, nil)
}

// OutgoingReaction asks message-service, at host, for a person's reaction
// to a message in a chat with people elsewhere: ErrNotFound when there is
// no such message, or its chat has nobody elsewhere.
func (c *Client) OutgoingReaction(ctx context.Context, host string, messageID, personID int64) (OutgoingReaction, error) {
	var reaction OutgoingReaction
	query := url.Values{"message": {fmt.Sprint(messageID)}, "person": {fmt.Sprint(personID)}}
	err := c.get(ctx, host, OutgoingReactionsPath, query, &reaction)
	return reaction, err
}

// AddRemoteReaction asks message-service, at host, to keep a reaction from
// somebody elsewhere: ErrNotFound when they are not in the message's chat.
func (c *Client) AddRemoteReaction(ctx context.Context, host string, reaction RemoteReaction) error {
	return c.send(ctx, http.MethodPost, host, RemoteReactionsPath, nil, reaction, nil)
}

// DeleteRemoteReaction asks message-service, at host, to take back a
// reaction from somebody elsewhere.
func (c *Client) DeleteRemoteReaction(ctx context.Context, host string, reaction RemoteReaction) error {
	query := url.Values{"message": {fmt.Sprint(reaction.MessageID)}, "person": {fmt.Sprint(reaction.PersonID)}}
	if reaction.Emoji != "" {
		query.Set("emoji", reaction.Emoji)
	}
	return c.send(ctx, http.MethodDelete, host, RemoteReactionsPath, query, nil, nil)
}

// AddBlueskyMessage asks message-service, at host, to add a message from
// a chat on Bluesky: ErrRefused when the reader takes no messages from its
// author here, by their own choice or a block.
func (c *Client) AddBlueskyMessage(ctx context.Context, host string, message BlueskyMessage) (ReceivedMessage, error) {
	var received ReceivedMessage
	err := c.send(ctx, http.MethodPost, host, BlueskyMessagesPath, nil, message, &received)
	return received, err
}

// EditBlueskyChatState asks message-service, at host, to say that a person
// here accepted a chat on Bluesky, or left it.
func (c *Client) EditBlueskyChatState(ctx context.Context, host string, state BlueskyChatState) error {
	return c.send(ctx, http.MethodPost, host, BlueskyChatStatesPath, nil, state, nil)
}

// AddBlueskyRemoval asks message-service, at host, to take a message a
// person here deleted on Bluesky out of their view.
func (c *Client) AddBlueskyRemoval(ctx context.Context, host string, removal BlueskyRemoval) error {
	return c.send(ctx, http.MethodPost, host, BlueskyRemovalsPath, nil, removal, nil)
}

// EditBlueskyLooking tells atproto-service, at host, that a person here
// has Messages open.
func (c *Client) EditBlueskyLooking(ctx context.Context, host string, personID int64) error {
	query := url.Values{"person_id": {fmt.Sprint(personID)}}
	return c.send(ctx, http.MethodPost, host, BlueskyLookingPath, query, nil, nil)
}

// AddBlueskySend asks atproto-service, at host, to send a message written
// here to its chat on Bluesky, and says whether it was, or why not.
func (c *Client) AddBlueskySend(ctx context.Context, host string, message BlueskySend) (BlueskySent, error) {
	var sent BlueskySent
	err := c.send(ctx, http.MethodPost, host, BlueskySendsPath, nil, message, &sent)
	return sent, err
}

// ReadBlueskyConvo asks atproto-service, at host, whether a person here
// may write to somebody on Bluesky, and with Begin for the chat between
// them there.
func (c *Client) ReadBlueskyConvo(ctx context.Context, host string, asked BlueskyConvoAsked) (BlueskyConvo, error) {
	var convo BlueskyConvo
	err := c.send(ctx, http.MethodPost, host, BlueskyConvosPath, nil, asked, &convo)
	return convo, err
}

// AddBlueskyChatAction tells atproto-service, at host, what a person here
// did in a chat on Bluesky, for Bluesky to keep too.
func (c *Client) AddBlueskyChatAction(ctx context.Context, host string, action BlueskyChatAction) error {
	return c.send(ctx, http.MethodPost, host, BlueskyChatActionsPath, nil, action, nil)
}

// send makes a call with a method, a query and a JSON body, either of
// them nil, and reads a 200's answer into into, when there is one.
func (c *Client) send(ctx context.Context, method, host, path string, query url.Values, body, into any) error {
	address := fmt.Sprintf("%s://%s:%s%s", c.scheme, host, c.port, path)
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		if into == nil {
			return nil
		}
		if err := json.NewDecoder(res.Body).Decode(into); err != nil {
			return fmt.Errorf("%w: %v", ErrFailed, err)
		}
		return nil
	case http.StatusNoContent:
		return nil
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusForbidden:
		return ErrRefused
	case http.StatusTooManyRequests:
		return ErrTooMany
	default:
		return fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}

// Translate asks translation-service, at host, to translate a message's
// words with a provider the installation runs itself. A refusal is a
// *TranslationRefused.
func (c *Client) Translate(ctx context.Context, host string, asked TextToTranslate) (TranslatedText, error) {
	encoded, err := json.Marshal(asked)
	if err != nil {
		return TranslatedText{}, err
	}
	address := fmt.Sprintf("%s://%s:%s%s", c.scheme, host, c.port, TranslationsPath)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(encoded))
	if err != nil {
		return TranslatedText{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return TranslatedText{}, fmt.Errorf("%w: %v", ErrFailed, err)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		var translated TranslatedText
		if err := json.NewDecoder(res.Body).Decode(&translated); err != nil {
			return TranslatedText{}, fmt.Errorf("%w: %v", ErrFailed, err)
		}
		return translated, nil
	case http.StatusUnprocessableEntity:
		var refusal Refusal
		_ = json.NewDecoder(res.Body).Decode(&refusal)
		return TranslatedText{}, &TranslationRefused{Code: refusal.Error}
	case http.StatusNotFound:
		return TranslatedText{}, ErrNotFound
	default:
		return TranslatedText{}, fmt.Errorf("%w: %s", ErrFailed, res.Status)
	}
}

// Languages asks translation-service, at host, the language of each of
// some messages' words, at most MostToTell: "" where it cannot be told.
func (c *Client) Languages(ctx context.Context, host string, texts []string) ([]string, error) {
	var told ToldLanguages
	if err := c.send(ctx, http.MethodPost, host, LanguagesPath, nil, TextsToTell{Texts: texts}, &told); err != nil {
		return nil, err
	}
	if len(told.Languages) != len(texts) {
		return nil, fmt.Errorf("%w: %d languages for %d texts", ErrFailed, len(told.Languages), len(texts))
	}
	return told.Languages, nil
}
