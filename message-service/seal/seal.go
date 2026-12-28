// Package seal seals and opens messages: each chat's key, sealed
// under the server's key, seals that chat's messages, each bound to
// its chat and its author, so that nobody's words can be moved
// under another's name (anahita-libs/crypt/keys.go; docs/messages.md).
package seal

import (
	"encoding/json"
	"fmt"
	"sync"

	"anahita-libs/crypt"
	"message/data/entities"
)

// keep is how many opened keys are kept in memory: those of the
// chats being read. Past it, the oldest kept is dropped; it is
// opened again when it is next needed.
const keep = 2048

// Keyring makes keys for new chats and opens those of existing
// ones, keeping the opened ones so that a KMS backend is asked once for
// each chat, not for each message.
type Keyring struct {
	server crypt.Crypt

	mu     sync.Mutex
	opened map[int64]*crypt.DataKey
	order  []int64
}

func NewKeyring(server crypt.Crypt) *Keyring {
	return &Keyring{server: server, opened: map[int64]*crypt.DataKey{}}
}

// New makes a key for a new chat: sealed, to be stored with the
// version of the server key that sealed it, and ready for use.
func (k *Keyring) New() (sealed, version string, key *crypt.DataKey, err error) {
	sealed, key, err = crypt.NewDataKey(k.server)
	if err != nil {
		return "", "", nil, err
	}
	return sealed, crypt.Version(k.server), key, nil
}

// Refollower keeps a new chat's key, once it has its id.
func (k *Keyring) Refollower(chatID int64, key *crypt.DataKey) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.keep(chatID, key)
}

// Key is a chat's key, opened.
func (k *Keyring) Key(c *entities.Chat) (*crypt.DataKey, error) {
	k.mu.Lock()
	key, ok := k.opened[c.ID]
	k.mu.Unlock()
	if ok {
		return key, nil
	}

	key, err := crypt.OpenDataKey(k.server, c.SealedKey)
	if err != nil {
		return nil, fmt.Errorf("chat %d: %w", c.ID, err)
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	k.keep(c.ID, key)
	return key, nil
}

// Forget drops a deleted chat's key.
func (k *Keyring) Forget(chatID int64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.opened, chatID)
}

// keep holds a key, dropping the oldest past the limit. Called locked.
func (k *Keyring) keep(id int64, key *crypt.DataKey) {
	if _, ok := k.opened[id]; !ok {
		k.order = append(k.order, id)
	}
	k.opened[id] = key
	for len(k.opened) > keep && len(k.order) > 0 {
		oldest := k.order[0]
		k.order = k.order[1:]
		delete(k.opened, oldest)
	}
	// order can name keys forgotten since; trimmed when it grows past
	// twice what is kept.
	if len(k.order) > 2*keep {
		live := k.order[:0]
		for _, id := range k.order {
			if _, ok := k.opened[id]; ok {
				live = append(live, id)
			}
		}
		k.order = live
	}
}

// bound is what a message is bound to: its chat and its author. It says
// "conversation", the word chats had when the first were sealed: changing
// it would leave those unreadable.
func bound(chatID, authorID int64) []byte {
	return fmt.Appendf(nil, "anahita message\x00conversation:%d\x00author:%d", chatID, authorID)
}

// Seal seals what a message says, for its chat and its author.
func Seal(key *crypt.DataKey, chatID, authorID int64, body entities.Body) ([]byte, error) {
	plain, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return key.Seal(plain, bound(chatID, authorID))
}

// reactionBound is what a reaction is bound to: its chat, its message and
// whoever reacted, so that none can be moved to another.
func reactionBound(chatID, messageID, personID int64) []byte {
	return fmt.Appendf(nil, "anahita reaction\x00chat:%d\x00message:%d\x00person:%d", chatID, messageID, personID)
}

// SealReaction seals the emoji somebody reacted to a message with.
func SealReaction(key *crypt.DataKey, chatID, messageID, personID int64, emoji string) ([]byte, error) {
	return key.Seal([]byte(emoji), reactionBound(chatID, messageID, personID))
}

// OpenReaction opens what SealReaction sealed.
func OpenReaction(key *crypt.DataKey, r *entities.Reaction) (string, error) {
	plain, err := key.Open(r.Body, reactionBound(r.ChatID, r.MessageID, r.PersonID))
	if err != nil {
		return "", fmt.Errorf("reaction to %d by %d: %w", r.MessageID, r.PersonID, err)
	}
	return string(plain), nil
}

// photoBound is what each size of a photo is bound to: its chat, the
// photo and the size, so that none can be moved to another chat, photo or
// size.
func photoBound(chatID, photoID int64, size string) []byte {
	return fmt.Appendf(nil, "anahita photo\x00chat:%d\x00photo:%d\x00size:%s", chatID, photoID, size)
}

// SealPhoto seals one size of a photo in a chat.
func SealPhoto(key *crypt.DataKey, chatID, photoID int64, size string, content []byte) ([]byte, error) {
	return key.Seal(content, photoBound(chatID, photoID, size))
}

// OpenPhoto opens what SealPhoto sealed for the same chat, photo and size.
func OpenPhoto(key *crypt.DataKey, chatID, photoID int64, size string, sealed []byte) ([]byte, error) {
	plain, err := key.Open(sealed, photoBound(chatID, photoID, size))
	if err != nil {
		return nil, fmt.Errorf("photo %d, %s: %w", photoID, size, err)
	}
	return plain, nil
}

// voiceNoteBound is what a voice note is sealed to, so that it cannot be
// moved to another chat or voice note (anahita-web row 256).
func voiceNoteBound(chatID, voiceNoteID int64) []byte {
	return fmt.Appendf(nil, "anahita voice note\x00chat:%d\x00voice note:%d", chatID, voiceNoteID)
}

// SealVoiceNote seals a voice note in a chat.
func SealVoiceNote(key *crypt.DataKey, chatID, voiceNoteID int64, content []byte) ([]byte, error) {
	return key.Seal(content, voiceNoteBound(chatID, voiceNoteID))
}

// OpenVoiceNote opens what SealVoiceNote sealed for the same chat and voice
// note.
func OpenVoiceNote(key *crypt.DataKey, chatID, voiceNoteID int64, sealed []byte) ([]byte, error) {
	plain, err := key.Open(sealed, voiceNoteBound(chatID, voiceNoteID))
	if err != nil {
		return nil, fmt.Errorf("voice note %d: %w", voiceNoteID, err)
	}
	return plain, nil
}

// Open opens what Seal sealed for the same chat and author.
func Open(key *crypt.DataKey, m *entities.Message) (entities.Body, error) {
	var body entities.Body
	plain, err := key.Open(m.Body, bound(m.ChatID, m.AuthorID))
	if err != nil {
		return body, fmt.Errorf("message %d: %w", m.ID, err)
	}
	err = json.Unmarshal(plain, &body)
	return body, err
}
