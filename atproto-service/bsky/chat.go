package bsky

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Bluesky's chat, as an account somebody here connected (roadmap row 123,
// phase 5).
//
// Bluesky's chat is not in the AT Protocol: it is a service Bluesky runs,
// reached through the account's own server, which passes each request on
// to it when told to (ChatProxy) and only for a token that allows direct
// messages (AllowsMessages). Bluesky tells other apps nothing as it
// happens: what changed is read from each account's log (ChatLog).

// ChatProxy is where an account's server passes its chat requests on to:
// Bluesky's chat service, by its lasting name and the part of it meant.
const ChatProxy = "did:web:api.bsky.chat#bsky_chat"

// ChatMaxGraphemes is the most a message on Bluesky may say.
const ChatMaxGraphemes = 1000

var (
	// ErrNoMessages is the account's server refusing chat for a token
	// whose app password was not made to allow direct messages.
	ErrNoMessages = errors.New("the app password does not allow direct messages")
)

// Refused is a request an account's server, or the service behind it,
// answered with an error of its own: its name ("BlockedActor",
// "InvalidConvo") says why. It is ErrUnreadable to errors.Is, as every
// answer that could not be used is.
type Refused struct {
	Status  int
	Name    string
	Message string
}

func (r *Refused) Error() string {
	return fmt.Sprintf("%s: status %d %s: %s", ErrUnreadable, r.Status, r.Name, r.Message)
}

func (r *Refused) Unwrap() error { return ErrUnreadable }

// RefusedAs says whether err is a refusal by that name.
func RefusedAs(err error, name string) bool {
	var refused *Refused
	return errors.As(err, &refused) && refused.Name == name
}

// Why Bluesky refuses a chat with somebody: each is said to the person
// here, as the app says it.
const (
	// One of them blocks the other.
	ChatBlockedActor   = "BlockedActor"
	ChatBlockedSubject = "BlockedSubject"
	// They take no messages, or only from people they follow.
	ChatMessagesDisabled    = "MessagesDisabled"
	ChatNotFollowedBySender = "NotFollowedBySender"
	// There is no such account, or it is suspended.
	ChatRecipientNotFound = "RecipientNotFound"
	ChatAccountSuspended  = "AccountSuspended"
	// The chat is locked: nothing more may be written in it.
	ChatConvoLocked = "ConvoLocked"
	// No such chat, or the account is not in it.
	ChatInvalidConvo = "InvalidConvo"
)

// ChatMember is somebody in a chat, as the chat service shows them.
type ChatMember struct {
	DID         string `json:"did"`
	Handle      string `json:"handle"`
	DisplayName string `json:"displayName"`
	Avatar      string `json:"avatar"`
}

// The kinds of message a chat holds.
const (
	ChatMessageView        = "chat.bsky.convo.defs#messageView"
	ChatDeletedMessageView = "chat.bsky.convo.defs#deletedMessageView"
	ChatSystemMessageView  = "chat.bsky.convo.defs#systemMessageView"
)

// ChatMessage is one message in a chat: written by somebody, deleted for
// the account that reads it, or one the service wrote itself, as
// somebody joining a group.
type ChatMessage struct {
	Type   string `json:"$type"`
	ID     string `json:"id"`
	Rev    string `json:"rev"`
	Text   string `json:"text"`
	Sender struct {
		DID string `json:"did"`
	} `json:"sender"`
	SentAt string  `json:"sentAt"`
	Facets []Facet `json:"facets"`
	// A post it shares: app.bsky.embed.record#view.
	Embed *struct {
		Type   string `json:"$type"`
		Record struct {
			URI string `json:"uri"`
		} `json:"record"`
	} `json:"embed"`
	// The message it answers, as it was: one level only.
	ReplyTo *struct {
		Type string `json:"$type"`
		ID   string `json:"id"`
	} `json:"replyTo"`
}

// Written says whether it is a message somebody wrote, and is still there.
func (m *ChatMessage) Written() bool {
	return m != nil && m.Type == ChatMessageView && m.ID != ""
}

// SharedPost is the post a message shares, by its address on the
// network, or "".
func (m *ChatMessage) SharedPost() string {
	if m == nil || m.Embed == nil || !strings.HasPrefix(m.Embed.Type, "app.bsky.embed.record") {
		return ""
	}
	return m.Embed.Record.URI
}

// Convo is a chat, as the account reading it is in it.
type Convo struct {
	ID string `json:"id"`
	// Changes each time anything in it does.
	Rev string `json:"rev"`
	// Both people of a chat of two; of a group, only some of them
	// (ConvoMembers has them all).
	Members []ChatMember `json:"members"`
	// "request", a chat the account has not accepted; or "accepted".
	Status string `json:"status"`
	Muted  bool   `json:"muted"`
	// A chat of two or a group, and the group's name.
	Kind *struct {
		Type string `json:"$type"`
		Name string `json:"name"`
	} `json:"kind"`
	LastMessage *ChatMessage `json:"lastMessage"`
}

// IsGroup says whether it is a group rather than a chat of two.
func (c *Convo) IsGroup() bool {
	return c.Kind != nil && strings.HasSuffix(c.Kind.Type, "#groupConvo")
}

// Name is a group's name, or "".
func (c *Convo) Name() string {
	if !c.IsGroup() {
		return ""
	}
	return c.Kind.Name
}

// Requested says whether the account has not accepted it yet.
func (c *Convo) Requested() bool {
	return c.Status == "request"
}

// The kinds of entry in an account's log of what changed in its chats.
const (
	LogBeginConvo    = "chat.bsky.convo.defs#logBeginConvo"
	LogAcceptConvo   = "chat.bsky.convo.defs#logAcceptConvo"
	LogLeaveConvo    = "chat.bsky.convo.defs#logLeaveConvo"
	LogCreateMessage = "chat.bsky.convo.defs#logCreateMessage"
	LogDeleteMessage = "chat.bsky.convo.defs#logDeleteMessage"
	LogAddMember     = "chat.bsky.convo.defs#logAddMember"
	LogRemoveMember  = "chat.bsky.convo.defs#logRemoveMember"
	LogMemberJoin    = "chat.bsky.convo.defs#logMemberJoin"
	LogMemberLeave   = "chat.bsky.convo.defs#logMemberLeave"
	LogEditGroup     = "chat.bsky.convo.defs#logEditGroup"
	// A reaction to a message, added or taken back, anybody's.
	LogAddReaction    = "chat.bsky.convo.defs#logAddReaction"
	LogRemoveReaction = "chat.bsky.convo.defs#logRemoveReaction"
)

// LogEntry is one thing that changed in one of the account's chats. Those
// of kinds not read here are passed over.
type LogEntry struct {
	Type    string       `json:"$type"`
	Rev     string       `json:"rev"`
	ConvoID string       `json:"convoId"`
	Message *ChatMessage `json:"message"`
	// A reaction added or taken back: its emoji, and who.
	Reaction *ChatReaction `json:"reaction"`
	// Who a message names: its sender among them.
	RelatedProfiles []ChatMember `json:"relatedProfiles"`
}

// ChatReaction is somebody's reaction to a message: one emoji. Bluesky
// keeps several of one person's on a message; Anahita one.
type ChatReaction struct {
	Value  string `json:"value"`
	Sender struct {
		DID string `json:"did"`
	} `json:"sender"`
}

// chat asks the account's server, which passes it on to Bluesky's chat.
func (c *Client) chat(ctx context.Context, method, pds, accessJWT, nsid string, query url.Values, body, into any) error {
	address := pds + "/xrpc/" + nsid
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	var sent []byte
	contentType := ""
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		sent, contentType = raw, "application/json"
	}
	return c.sendWith(ctx, c.http, method, address, accessJWT, contentType, sent, into,
		map[string]string{"Atproto-Proxy": ChatProxy})
}

// ChatLog is what changed in the account's chats after `cursor`, and the
// cursor to ask from next. With no cursor, it is nothing, and the cursor
// of now: what changes from then on is read from it.
func (c *Client) ChatLog(ctx context.Context, pds, accessJWT, cursor string) ([]LogEntry, string, error) {
	query := url.Values{}
	if cursor != "" {
		query.Set("cursor", cursor)
	}
	var answer struct {
		Cursor string     `json:"cursor"`
		Logs   []LogEntry `json:"logs"`
	}
	if err := c.chat(ctx, http.MethodGet, pds, accessJWT, "chat.bsky.convo.getLog", query, nil, &answer); err != nil {
		return nil, "", err
	}
	if answer.Cursor == "" {
		answer.Cursor = cursor
	}
	return answer.Logs, answer.Cursor, nil
}

// Convos is a page of the account's chats, requests among them, the one
// with the newest message first, and the cursor of the next page, or "".
func (c *Client) Convos(ctx context.Context, pds, accessJWT, cursor string, limit int) ([]Convo, string, error) {
	query := url.Values{"limit": {fmt.Sprint(limit)}}
	if cursor != "" {
		query.Set("cursor", cursor)
	}
	var answer struct {
		Cursor string  `json:"cursor"`
		Convos []Convo `json:"convos"`
	}
	if err := c.chat(ctx, http.MethodGet, pds, accessJWT, "chat.bsky.convo.listConvos", query, nil, &answer); err != nil {
		return nil, "", err
	}
	return answer.Convos, answer.Cursor, nil
}

// Convo reads one chat the account is in.
func (c *Client) Convo(ctx context.Context, pds, accessJWT, convoID string) (*Convo, error) {
	var answer struct {
		Convo *Convo `json:"convo"`
	}
	err := c.chat(ctx, http.MethodGet, pds, accessJWT, "chat.bsky.convo.getConvo",
		url.Values{"convoId": {convoID}}, nil, &answer)
	if err != nil {
		return nil, err
	}
	if answer.Convo == nil {
		return nil, fmt.Errorf("%w: no chat in the answer", ErrUnreadable)
	}
	return answer.Convo, nil
}

// ConvoMembers is a page of everybody in a chat, and the cursor of the
// next, or "".
func (c *Client) ConvoMembers(ctx context.Context, pds, accessJWT, convoID, cursor string) ([]ChatMember, string, error) {
	query := url.Values{"convoId": {convoID}, "limit": {"100"}}
	if cursor != "" {
		query.Set("cursor", cursor)
	}
	var answer struct {
		Cursor  string       `json:"cursor"`
		Members []ChatMember `json:"members"`
	}
	if err := c.chat(ctx, http.MethodGet, pds, accessJWT, "chat.bsky.convo.getConvoMembers", query, nil, &answer); err != nil {
		return nil, "", err
	}
	return answer.Members, answer.Cursor, nil
}

// ChatMessages is a page of a chat's messages, the newest first, and the
// cursor of the page before, or "".
func (c *Client) ChatMessages(ctx context.Context, pds, accessJWT, convoID, cursor string, limit int) ([]ChatMessage, string, error) {
	query := url.Values{"convoId": {convoID}, "limit": {fmt.Sprint(limit)}}
	if cursor != "" {
		query.Set("cursor", cursor)
	}
	var answer struct {
		Cursor   string        `json:"cursor"`
		Messages []ChatMessage `json:"messages"`
	}
	if err := c.chat(ctx, http.MethodGet, pds, accessJWT, "chat.bsky.convo.getMessages", query, nil, &answer); err != nil {
		return nil, "", err
	}
	return answer.Messages, answer.Cursor, nil
}

// ConvoAvailable says whether the account may begin a chat of two with
// another, by Bluesky's own rules: their choice of who may write to them,
// and blocks. The chat there is already, if any, with it.
func (c *Client) ConvoAvailable(ctx context.Context, pds, accessJWT, did string) (bool, *Convo, error) {
	var answer struct {
		CanChat bool   `json:"canChat"`
		Convo   *Convo `json:"convo"`
	}
	err := c.chat(ctx, http.MethodGet, pds, accessJWT, "chat.bsky.convo.getConvoAvailability",
		url.Values{"members": {did}}, nil, &answer)
	if err != nil {
		return false, nil, err
	}
	return answer.CanChat, answer.Convo, nil
}

// ConvoFor is the account's chat of two with another, begun if there is
// none. A Refused names why it may not be: ChatBlockedActor and the rest.
func (c *Client) ConvoFor(ctx context.Context, pds, accessJWT, did string) (*Convo, error) {
	var answer struct {
		Convo *Convo `json:"convo"`
	}
	err := c.chat(ctx, http.MethodGet, pds, accessJWT, "chat.bsky.convo.getConvoForMembers",
		url.Values{"members": {did}}, nil, &answer)
	if err != nil {
		return nil, err
	}
	if answer.Convo == nil {
		return nil, fmt.Errorf("%w: no chat in the answer", ErrUnreadable)
	}
	return answer.Convo, nil
}

// SendChat writes a message in a chat, in answer to another when
// `replyTo` is given: its words as they are, never read as Markdown, each
// address in them a link. The message as the chat keeps it.
func (c *Client) SendChat(ctx context.Context, pds, accessJWT, convoID, text, replyTo string) (*ChatMessage, error) {
	message := map[string]any{"text": text}
	if facets := LinkFacets(text); len(facets) > 0 {
		message["facets"] = facets
	}
	if replyTo != "" {
		message["replyTo"] = map[string]string{"messageId": replyTo}
	}
	sent := &ChatMessage{}
	err := c.chat(ctx, http.MethodPost, pds, accessJWT, "chat.bsky.convo.sendMessage", nil,
		map[string]any{"convoId": convoID, "message": message}, sent)
	if err != nil {
		return nil, err
	}
	return sent, nil
}

// DeleteChatForSelf takes a message out of the account's own view of a
// chat. The others keep theirs: Bluesky deletes for nobody else.
func (c *Client) DeleteChatForSelf(ctx context.Context, pds, accessJWT, convoID, messageID string) error {
	return c.chat(ctx, http.MethodPost, pds, accessJWT, "chat.bsky.convo.deleteMessageForSelf", nil,
		map[string]string{"convoId": convoID, "messageId": messageID}, nil)
}

// AddReaction puts the account's reaction, one emoji, on a message.
// Bluesky takes the same one twice as once.
func (c *Client) AddReaction(ctx context.Context, pds, accessJWT, convoID, messageID, emoji string) error {
	return c.chat(ctx, http.MethodPost, pds, accessJWT, "chat.bsky.convo.addReaction", nil,
		map[string]string{"convoId": convoID, "messageId": messageID, "value": emoji}, nil)
}

// RemoveReaction takes one of the account's reactions off a message.
func (c *Client) RemoveReaction(ctx context.Context, pds, accessJWT, convoID, messageID, emoji string) error {
	return c.chat(ctx, http.MethodPost, pds, accessJWT, "chat.bsky.convo.removeReaction", nil,
		map[string]string{"convoId": convoID, "messageId": messageID, "value": emoji}, nil)
}

// AcceptConvo moves a chat the account was asked into among its own.
func (c *Client) AcceptConvo(ctx context.Context, pds, accessJWT, convoID string) error {
	return c.chat(ctx, http.MethodPost, pds, accessJWT, "chat.bsky.convo.acceptConvo", nil,
		map[string]string{"convoId": convoID}, nil)
}

// LeaveConvo takes the account out of a chat: out of a group, or, from a
// chat of two, out of its list until either writes again.
func (c *Client) LeaveConvo(ctx context.Context, pds, accessJWT, convoID string) error {
	return c.chat(ctx, http.MethodPost, pds, accessJWT, "chat.bsky.convo.leaveConvo", nil,
		map[string]string{"convoId": convoID}, nil)
}

// ReadConvo marks a chat read by the account, up to a message.
func (c *Client) ReadConvo(ctx context.Context, pds, accessJWT, convoID, messageID string) error {
	body := map[string]string{"convoId": convoID}
	if messageID != "" {
		body["messageId"] = messageID
	}
	return c.chat(ctx, http.MethodPost, pds, accessJWT, "chat.bsky.convo.updateRead", nil, body, nil)
}

// chatLink is an address in a message's words: up to a space, without
// the marks that end a sentence after it.
var chatLink = regexp.MustCompile(`https?://[^\s<>"]+`)

// LinkFacets marks each address in plain words as a link, for Bluesky's
// app to show it as one: words written here are never read as Markdown,
// so an address is the only thing marked.
func LinkFacets(text string) []OutFacet {
	var facets []OutFacet
	for _, at := range chatLink.FindAllStringIndex(text, -1) {
		end := at[1]
		for end > at[0] && strings.ContainsRune(".,;:!?)]}'", rune(text[end-1])) {
			end--
		}
		if end-at[0] <= len("https://") {
			continue
		}
		facet := OutFacet{Features: []map[string]string{{
			"$type": "app.bsky.richtext.facet#link", "uri": text[at[0]:end],
		}}}
		facet.Index.ByteStart, facet.Index.ByteEnd = at[0], end
		facets = append(facets, facet)
	}
	return facets
}
