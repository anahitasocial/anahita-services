package ap

import (
	"encoding/json"
	"strings"
)

// Messages with the fediverse (anahita-web roadmap row 123, phase 2): a
// message is a Note addressed to people alone, as Mastodon sends a private
// mention and Pixelfed a direct message. Nobody is named in front of its
// words: the Mention tags beside them have each server deliver it.

// messageContext is what the words in a message mean: ActivityStreams,
// and the conversation it is in, by the name Mastodon reads it by.
var messageContext = []any{
	contextActivityStreams,
	map[string]any{
		"ostatus":      "http://ostatus.org#",
		"conversation": "ostatus:conversation",
	},
}

// Message is a message sent from here: to its chat's other people, and
// to nobody else.
type Message struct {
	ID           string   `json:"id"`
	Type         string   `json:"type"`
	AttributedTo string   `json:"attributedTo"`
	Content      string   `json:"content"`
	Published    string   `json:"published"`
	To           []string `json:"to"`
	Cc           []string `json:"cc"`
	Tag          []Tag    `json:"tag"`
	// The message it answers, or its chat's message before it: threaded
	// so, an answer is not taken for a message nobody asked for.
	InReplyTo string `json:"inReplyTo,omitempty"`
	// The chat it is in, under both names servers read it by.
	Conversation string `json:"conversation,omitempty"`
	Context      string `json:"context,omitempty"`
	// Its photos (anahita-web roadmap row 250).
	Attachment []MessageImage `json:"attachment,omitempty"`
}

// MessageImage is a photo of a message, as Mastodon reads a picture: what
// it is, where to fetch it, its description as its name, and its size.
type MessageImage struct {
	Type      string `json:"type"`
	MediaType string `json:"mediaType"`
	URL       string `json:"url"`
	Name      string `json:"name,omitempty"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
}

// Addressee is somebody a message goes to: the address they are known by
// between servers, and their handle, alice@social.example.
type Addressee struct {
	Href   string
	Handle string
}

// NewMessage is a message from author, to these people, with its words
// already HTML.
func NewMessage(id, author, content, published string, to []Addressee) *Message {
	m := &Message{
		ID: id, Type: "Note", AttributedTo: author, Content: content, Published: published,
		To: []string{}, Cc: []string{}, Tag: []Tag{},
	}
	for _, person := range to {
		m.To = append(m.To, person.Href)
		m.Tag = append(m.Tag, Tag{Type: "Mention", Href: person.Href, Name: "@" + person.Handle})
	}
	return m
}

// NewMessageCreate says a message was written.
func NewMessageCreate(id string, m *Message) *Posted {
	return &Posted{
		Context: messageContext, ID: id, Type: "Create",
		Actor: m.AttributedTo, Published: m.Published, To: m.To, Cc: m.Cc, Object: m,
	}
}

// NewMessageDelete says a message was taken back, to those it went to.
func NewMessageDelete(id, actor, messageID string, to []string) *Posted {
	return &Posted{
		Context: contextActivityStreams, ID: id, Type: "Delete",
		Actor: actor, To: to, Object: Tombstone{ID: messageID, Type: "Tombstone"},
	}
}

// IsDirect says whether a received note is for people alone: nobody may
// read it but those it names. Not addressed to everybody, nor to anybody's
// followers, which a server names by its followers collection, at an
// address that ends in /followers on every server tested.
func (n *ReceivedNote) IsDirect() bool {
	if n.IsPublic() || len(n.Audience) > 0 && idOf(n.Audience) != "" {
		return false
	}
	people := 0
	for _, raw := range []json.RawMessage{n.To, n.Cc} {
		for _, address := range strings2(raw) {
			if address == "" {
				continue
			}
			if strings.HasSuffix(address, "/followers") {
				return false
			}
			people++
		}
	}
	return people > 0
}

// Thread is the conversation a received note says it is in, by either
// name; "" when none.
func (n *ReceivedNote) Thread() string {
	if conversation := idOf(n.Conversation); conversation != "" {
		return conversation
	}
	return idOf(n.Context)
}

// Mentioned is the address of everybody a received note names in its tags.
func (n *ReceivedNote) Mentioned() []string {
	var tags []struct {
		Type string `json:"type"`
		Href string `json:"href"`
	}
	if len(n.Tag) == 0 {
		return nil
	}
	if n.Tag[0] == '{' {
		var one struct {
			Type string `json:"type"`
			Href string `json:"href"`
		}
		if json.Unmarshal(n.Tag, &one) == nil {
			tags = append(tags, one)
		}
	} else if json.Unmarshal(n.Tag, &tags) != nil {
		return nil
	}
	var hrefs []string
	for _, tag := range tags {
		if tag.Type == "Mention" && tag.Href != "" {
			hrefs = append(hrefs, tag.Href)
		}
	}
	return hrefs
}

// HasAttachments says whether something came with it besides words.
func (n *ReceivedNote) HasAttachments() bool {
	return len(n.attachments()) > 0
}

// AttachmentCount is how many things came with it besides words.
func (n *ReceivedNote) AttachmentCount() int {
	return len(n.attachments())
}

// Reactions to messages (anahita-web roadmap row 123). A reaction is a
// Like of the message, with its emoji as its content, as Misskey sends
// one: Misskey and its kin show the emoji, Mastodon and most others a
// favourite. It goes to the chat's other people alone. Nothing of it is a
// like here: message-service keeps it, in no graph.

// reactionContext names Misskey's own word for the emoji, beside
// ActivityStreams.
var reactionContext = []any{
	contextActivityStreams,
	map[string]any{
		"misskey":           "https://misskey-hub.net/ns#",
		"_misskey_reaction": "misskey:_misskey_reaction",
	},
}

// Reacted is a reaction to a message, as it is sent.
type Reacted struct {
	Context         any      `json:"@context,omitempty"`
	ID              string   `json:"id"`
	Type            string   `json:"type"`
	Actor           string   `json:"actor"`
	Object          string   `json:"object"`
	Content         string   `json:"content,omitempty"`
	MisskeyReaction string   `json:"_misskey_reaction,omitempty"`
	To              []string `json:"to"`
}

// NewMessageReaction is somebody's reaction to a message, with an emoji,
// to these people.
func NewMessageReaction(id, actor, message, emoji string, to []string) *Reacted {
	return &Reacted{
		Context: reactionContext, ID: id, Type: "Like", Actor: actor, Object: message,
		Content: emoji, MisskeyReaction: emoji, To: to,
	}
}

// ReactionUndone takes a reaction back, quoting it.
type ReactionUndone struct {
	Context any      `json:"@context"`
	ID      string   `json:"id"`
	Type    string   `json:"type"`
	Actor   string   `json:"actor"`
	Object  *Reacted `json:"object"`
	To      []string `json:"to"`
}

// NewMessageReactionUndo takes back the reaction with this id.
func NewMessageReactionUndo(id, actor, reactionID, message string, to []string) *ReactionUndone {
	return &ReactionUndone{
		Context: reactionContext, ID: id, Type: "Undo", Actor: actor, To: to,
		Object: &Reacted{ID: reactionID, Type: "Like", Actor: actor, Object: message, To: to},
	}
}

// ReactionEmoji is the emoji a received Like or EmojiReact carries: its
// content, or Misskey's own word for it; "" for a plain Like.
func ReactionEmoji(raw []byte) string {
	var reaction struct {
		Content         json.RawMessage `json:"content"`
		MisskeyReaction string          `json:"_misskey_reaction"`
	}
	if json.Unmarshal(raw, &reaction) != nil {
		return ""
	}
	var content string
	if json.Unmarshal(reaction.Content, &content) == nil && strings.TrimSpace(content) != "" {
		return strings.TrimSpace(content)
	}
	return strings.TrimSpace(reaction.MisskeyReaction)
}
