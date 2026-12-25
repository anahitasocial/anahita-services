// Package seal seals and opens messages: each conversation's key, sealed
// under the server's key, seals that conversation's messages, each bound to
// its conversation and its author, so that nobody's words can be moved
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
// conversations being read. Past it, the oldest kept is dropped; it is
// opened again when it is next needed.
const keep = 2048

// Keyring makes keys for new conversations and opens those of existing
// ones, keeping the opened ones so that a KMS backend is asked once for
// each conversation, not for each message.
type Keyring struct {
	server crypt.Crypt

	mu     sync.Mutex
	opened map[int64]*crypt.DataKey
	order  []int64
}

func NewKeyring(server crypt.Crypt) *Keyring {
	return &Keyring{server: server, opened: map[int64]*crypt.DataKey{}}
}

// New makes a key for a new conversation: sealed, to be stored with the
// version of the server key that sealed it, and ready for use.
func (k *Keyring) New() (sealed, version string, key *crypt.DataKey, err error) {
	sealed, key, err = crypt.NewDataKey(k.server)
	if err != nil {
		return "", "", nil, err
	}
	return sealed, crypt.Version(k.server), key, nil
}

// Remember keeps a new conversation's key, once it has its id.
func (k *Keyring) Remember(conversationID int64, key *crypt.DataKey) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.keep(conversationID, key)
}

// Key is a conversation's key, opened.
func (k *Keyring) Key(c *entities.Conversation) (*crypt.DataKey, error) {
	k.mu.Lock()
	key, ok := k.opened[c.ID]
	k.mu.Unlock()
	if ok {
		return key, nil
	}

	key, err := crypt.OpenDataKey(k.server, c.SealedKey)
	if err != nil {
		return nil, fmt.Errorf("conversation %d: %w", c.ID, err)
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	k.keep(c.ID, key)
	return key, nil
}

// Forget drops a deleted conversation's key.
func (k *Keyring) Forget(conversationID int64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.opened, conversationID)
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

// bound is what a message is bound to: its conversation and its author.
func bound(conversationID, authorID int64) []byte {
	return fmt.Appendf(nil, "anahita message\x00conversation:%d\x00author:%d", conversationID, authorID)
}

// Seal seals what a message says, for its conversation and its author.
func Seal(key *crypt.DataKey, conversationID, authorID int64, body entities.Body) ([]byte, error) {
	plain, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return key.Seal(plain, bound(conversationID, authorID))
}

// Open opens what Seal sealed for the same conversation and author.
func Open(key *crypt.DataKey, m *entities.Message) (entities.Body, error) {
	var body entities.Body
	plain, err := key.Open(m.Body, bound(m.ConversationID, m.AuthorID))
	if err != nil {
		return body, fmt.Errorf("message %d: %w", m.ID, err)
	}
	err = json.Unmarshal(plain, &body)
	return body, err
}
