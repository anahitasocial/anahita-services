package archive

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"anahita-libs/data/entities"
	"anahita-libs/servicecalls"
)

// MessageSource is where a person's chats are read from:
// message-service (anahita-web row 123). Nil where the server has no
// messages.
type MessageSource interface {
	// Chats is a page of the chats they are in; none
	// when the server has no messages.
	Chats(personID int64, offset uint64) ([]servicecalls.Chat, error)
	// ChatMessages is a page of a chat's messages, oldest
	// first, after an id: their own, and somebody else's only where that
	// person lets theirs go in other people's downloads, withheld
	// otherwise.
	ChatMessages(personID, chatID, afterID int64) ([]servicecalls.ExcerptMessage, error)
	// ChatPhoto is a photo of one of those messages, opened, at its
	// largest size, and what it is (anahita-web row 250).
	ChatPhoto(personID, chatID, photoID int64) ([]byte, string, error)
	// ChatVoiceNote is the voice note of one of them, opened, an M4A
	// (anahita-web row 256).
	ChatVoiceNote(personID, chatID, voiceNoteID int64) ([]byte, string, error)
	// Nodes reads people and posts as the person may see them.
	Nodes(personID int64, ids []int64) (map[int64]*entities.AnahitaNode, error)
}

// Chat is one chat, as it is in data/chats.json.
type Chat struct {
	ID        int64     `json:"id"`
	Network   string    `json:"network"`
	People    []*Ref    `json:"people"`
	CreatedAt time.Time `json:"created_at"`
	// Its messages, for the page, and the runs of those left out.
	Lines []*MessageLine `json:"-"`
}

// Message is one message, as it is in data/messages.ndjson.
type Message struct {
	ChatID int64  `json:"chat_id"`
	ID     int64  `json:"id"`
	Author *Ref   `json:"author"`
	Text   string `json:"text,omitempty"`
	// The post it shared, when the person may see it; SharedHidden when
	// they may not, or it is gone.
	Post         *Ref `json:"post,omitempty"`
	SharedHidden bool `json:"shared_post_not_seen,omitempty"`
	// Its photos, in the archive under media/messages/, each with what it
	// shows in words.
	Photos []*MessagePhoto `json:"photos,omitempty"`
	// Its voice note, in the archive under media/messages/.
	VoiceNote *MessageVoiceNote `json:"voice_note,omitempty"`
	// Its author keeps their messages out of other people's downloads:
	// only that it was there, who wrote it and when.
	Withheld  bool      `json:"withheld,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// MessagePhoto is a photo of a message, where it is in the archive.
type MessagePhoto struct {
	Path        string `json:"path"`
	Description string `json:"description,omitempty"`
}

// MessageVoiceNote is the voice note of a message, where it is in the
// archive, and how long it plays, in seconds.
type MessageVoiceNote struct {
	Path     string `json:"path"`
	Duration int    `json:"duration"`
}

// pendingVoiceNote is a voice note to put in the archive, as a
// pendingPhoto is.
type pendingVoiceNote struct {
	chatID, voiceNoteID int64
	message             *Message
}

// pendingPhoto is a photo to put in the archive, once the messages are
// written: a zip is written one entry at a time.
type pendingPhoto struct {
	chatID, photoID int64
	photo           *MessagePhoto
}

// MessageLine is a message on the page, or a run of one person's messages
// left out, said once: "Not included: 3 messages from Dax".
type MessageLine struct {
	Message  *Message
	Withheld int
	Author   *Ref
}

// writeMessages writes the chats and their messages, a page at a
// time, and keeps them for the page.
func (b *Builder) writeMessages(z *zip.Writer, personID int64, page *pageData, summary *Summary) error {
	if b.Messages == nil {
		return nil
	}
	var all []servicecalls.Chat
	for offset := uint64(0); ; offset += PageSize {
		if b.stopped() {
			return ErrStopped
		}
		list, err := b.Messages.Chats(personID, offset)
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

	// Kept, and written once the photos are in: a photo's name in a
	// message is only known once it is read.
	var messages []*Message
	var photos []pendingPhoto
	var sounds []pendingVoiceNote
	for _, c := range all {
		chat := &Chat{ID: c.ID, Network: c.Network, CreatedAt: c.CreatedAt.UTC()}
		for _, id := range c.People {
			chat.People = append(chat.People, refOrBare(refs, id))
		}
		after := int64(0)
		for {
			if b.stopped() {
				return ErrStopped
			}
			list, err := b.Messages.ChatMessages(personID, c.ID, after)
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
					ChatID:    c.ID,
					ID:        m.ID,
					Author:    refOrBare(refs, m.AuthorID),
					Text:      m.Text,
					Withheld:  m.Withheld,
					CreatedAt: m.CreatedAt.UTC(),
				}
				if m.PostID > 0 {
					message.Post = posts[m.PostID]
					message.SharedHidden = message.Post == nil
				}
				for n, p := range m.Photos {
					photo := &MessagePhoto{
						Path:        fmt.Sprintf("media/messages/%d/%d_%d.jpg", c.ID, m.ID, n+1),
						Description: p.Description,
					}
					message.Photos = append(message.Photos, photo)
					photos = append(photos, pendingPhoto{chatID: c.ID, photoID: p.ID, photo: photo})
				}
				if v := m.VoiceNote; v != nil {
					message.VoiceNote = &MessageVoiceNote{
						Path:     fmt.Sprintf("media/messages/%d/%d.m4a", c.ID, m.ID),
						Duration: v.Duration,
					}
					sounds = append(sounds, pendingVoiceNote{chatID: c.ID, voiceNoteID: v.ID, message: message})
				}
				messages = append(messages, message)
				chat.add(message)
				summary.Messages++
			}
			if len(list) < PageSize {
				break
			}
		}
		page.Chats = append(page.Chats, chat)
	}
	if err := b.writeMessagePhotos(z, personID, photos, summary); err != nil {
		return err
	}
	if err := b.writeMessageVoiceNotes(z, personID, sounds, summary); err != nil {
		return err
	}
	out, err := z.Create("data/messages.ndjson")
	if err != nil {
		return err
	}
	for _, message := range messages {
		kept := message.Photos[:0]
		for _, photo := range message.Photos {
			if photo.Path != "" {
				kept = append(kept, photo)
			}
		}
		message.Photos = kept
		line, err := json.Marshal(message)
		if err != nil {
			return err
		}
		if _, err := out.Write(append(line, '\n')); err != nil {
			return err
		}
	}
	return writeJSON(z, "data/chats.json", page.Chats)
}

// writeMessagePhotos puts the photos of the messages in the archive. One
// message-service cannot give is left out, and counted, as a post's
// missing picture is. A PNG keeps its own name, which the page shows it
// by.
func (b *Builder) writeMessagePhotos(z *zip.Writer, personID int64, photos []pendingPhoto, summary *Summary) error {
	for _, p := range photos {
		if b.stopped() {
			return ErrStopped
		}
		content, mimetype, err := b.Messages.ChatPhoto(personID, p.chatID, p.photoID)
		if err != nil {
			summary.Missing++
			p.photo.Path = ""
			continue
		}
		if mimetype == "image/png" {
			p.photo.Path = strings.TrimSuffix(p.photo.Path, ".jpg") + ".png"
		}
		out, err := z.Create(p.photo.Path)
		if err != nil {
			return err
		}
		if _, err := out.Write(content); err != nil {
			return err
		}
		summary.Files++
	}
	return nil
}

// writeMessageVoiceNotes puts the voice notes of the messages in the
// archive; one message-service cannot give is left out, and counted, as a
// photo is.
func (b *Builder) writeMessageVoiceNotes(z *zip.Writer, personID int64, sounds []pendingVoiceNote, summary *Summary) error {
	for _, v := range sounds {
		if b.stopped() {
			return ErrStopped
		}
		content, _, err := b.Messages.ChatVoiceNote(personID, v.chatID, v.voiceNoteID)
		if err != nil {
			summary.Missing++
			v.message.VoiceNote = nil
			continue
		}
		out, err := z.Create(v.message.VoiceNote.Path)
		if err != nil {
			return err
		}
		if _, err := out.Write(content); err != nil {
			return err
		}
		summary.Files++
	}
	return nil
}

// add puts a message on the page: a message left out joins the run before
// it, when that run is the same person's.
func (c *Chat) add(m *Message) {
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

// Names is a chat's people, by name, for its heading.
func (c *Chat) Names() string {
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
