package archive

import (
	"archive/zip"
	"encoding/json"
	"strings"
	"time"

	"anahita-libs/data/entities"
	"anahita-libs/servicecalls"
)

// MessageSource is where a person's conversations are read from:
// message-service (anahita-web row 123). Nil where the server has no
// messages.
type MessageSource interface {
	// Conversations is a page of the conversations they are in; none
	// when the server has no messages.
	Conversations(personID int64, offset uint64) ([]servicecalls.Conversation, error)
	// ConversationMessages is a page of a conversation's messages, oldest
	// first, after an id: their own, and somebody else's only where that
	// person lets theirs go in other people's downloads, withheld
	// otherwise.
	ConversationMessages(personID, conversationID, afterID int64) ([]servicecalls.ExcerptMessage, error)
	// Nodes reads people and posts as the person may see them.
	Nodes(personID int64, ids []int64) (map[int64]*entities.AnahitaNode, error)
}

// Conversation is one conversation, as it is in data/conversations.json.
type Conversation struct {
	ID        int64     `json:"id"`
	Network   string    `json:"network"`
	People    []*Ref    `json:"people"`
	CreatedAt time.Time `json:"created_at"`
	// Its messages, for the page, and the runs of those left out.
	Lines []*MessageLine `json:"-"`
}

// Message is one message, as it is in data/messages.ndjson.
type Message struct {
	ConversationID int64  `json:"conversation_id"`
	ID             int64  `json:"id"`
	Author         *Ref   `json:"author"`
	Text           string `json:"text,omitempty"`
	// The post it shared, when the person may see it; SharedHidden when
	// they may not, or it is gone.
	Post         *Ref `json:"post,omitempty"`
	SharedHidden bool `json:"shared_post_not_seen,omitempty"`
	// Its author keeps their messages out of other people's downloads:
	// only that it was there, who wrote it and when.
	Withheld  bool      `json:"withheld,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// MessageLine is a message on the page, or a run of one person's messages
// left out, said once: "Not included: 3 messages from Dax".
type MessageLine struct {
	Message  *Message
	Withheld int
	Author   *Ref
}

// writeMessages writes the conversations and their messages, a page at a
// time, and keeps them for the page.
func (b *Builder) writeMessages(z *zip.Writer, personID int64, page *pageData, summary *Summary) error {
	if b.Messages == nil {
		return nil
	}
	var all []servicecalls.Conversation
	for offset := uint64(0); ; offset += PageSize {
		if b.stopped() {
			return ErrStopped
		}
		list, err := b.Messages.Conversations(personID, offset)
		if err != nil {
			return err
		}
		all = append(all, list...)
		if len(list) < PageSize {
			break
		}
	}
	if len(all) == 0 {
		return nil
	}

	// Everybody in them, as the person may see them.
	refs := map[int64]*Ref{}
	var ids []int64
	for _, c := range all {
		ids = append(ids, c.People...)
	}
	if err := b.readRefs(personID, append(ids, personID), refs); err != nil {
		return err
	}

	out, err := z.Create("data/messages.ndjson")
	if err != nil {
		return err
	}
	for _, c := range all {
		conversation := &Conversation{ID: c.ID, Network: c.Network, CreatedAt: c.CreatedAt.UTC()}
		for _, id := range c.People {
			conversation.People = append(conversation.People, refOrBare(refs, id))
		}
		after := int64(0)
		for {
			if b.stopped() {
				return ErrStopped
			}
			list, err := b.Messages.ConversationMessages(personID, c.ID, after)
			if err != nil {
				return err
			}
			posts := map[int64]*Ref{}
			var shared []int64
			for _, m := range list {
				if m.PostID > 0 {
					shared = append(shared, m.PostID)
				}
			}
			if err := b.readRefs(personID, shared, posts); err != nil {
				return err
			}
			for _, m := range list {
				after = m.ID
				message := &Message{
					ConversationID: c.ID,
					ID:             m.ID,
					Author:         refOrBare(refs, m.AuthorID),
					Text:           m.Text,
					Withheld:       m.Withheld,
					CreatedAt:      m.CreatedAt.UTC(),
				}
				if m.PostID > 0 {
					message.Post = posts[m.PostID]
					message.SharedHidden = message.Post == nil
				}
				line, err := json.Marshal(message)
				if err != nil {
					return err
				}
				if _, err := out.Write(append(line, '\n')); err != nil {
					return err
				}
				conversation.add(message)
				summary.Messages++
			}
			if len(list) < PageSize {
				break
			}
		}
		page.Conversations = append(page.Conversations, conversation)
	}
	return writeJSON(z, "data/conversations.json", page.Conversations)
}

// add puts a message on the page: a message left out joins the run before
// it, when that run is the same person's.
func (c *Conversation) add(m *Message) {
	if !m.Withheld {
		c.Lines = append(c.Lines, &MessageLine{Message: m})
		return
	}
	if n := len(c.Lines); n > 0 {
		last := c.Lines[n-1]
		if last.Withheld > 0 && last.Author.ID == m.Author.ID {
			last.Withheld++
			return
		}
	}
	c.Lines = append(c.Lines, &MessageLine{Withheld: 1, Author: m.Author})
}

// readRefs reads these people or posts as the person may see them, into
// refs; one they may not see is left out.
func (b *Builder) readRefs(personID int64, ids []int64, refs map[int64]*Ref) error {
	var wanted []int64
	seen := map[int64]bool{}
	for _, id := range ids {
		if id > 0 && !seen[id] && refs[id] == nil {
			seen[id] = true
			wanted = append(wanted, id)
		}
	}
	if len(wanted) == 0 {
		return nil
	}
	nodes, err := b.Messages.Nodes(personID, wanted)
	if err != nil {
		return err
	}
	for id, node := range nodes {
		if ref := b.refOf(node); ref != nil {
			refs[id] = ref
		}
	}
	return nil
}

// refOrBare is somebody as read, or by their id alone when they could not
// be: an account gone, or one the person may not see.
func refOrBare(refs map[int64]*Ref, id int64) *Ref {
	if ref := refs[id]; ref != nil {
		return ref
	}
	return &Ref{ID: id, Kind: "person"}
}

// Names is a conversation's people, by name, for its heading.
func (c *Conversation) Names() string {
	names := make([]string, 0, len(c.People))
	for _, p := range c.People {
		switch {
		case p.Name != "":
			names = append(names, p.Name)
		case p.Alias != "":
			names = append(names, "@"+p.Alias)
		default:
			names = append(names, "Somebody no longer here")
		}
	}
	if len(names) == 0 {
		return "Nobody else"
	}
	return strings.Join(names, ", ")
}
