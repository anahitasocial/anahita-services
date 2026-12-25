package seal

import (
	"errors"
	"strings"
	"testing"

	"anahita-libs/crypt"
	"message/data/entities"
)

func keyring(t *testing.T) *Keyring {
	t.Helper()
	server, err := crypt.NewLocalCrypt(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	return NewKeyring(server)
}

// A message sealed for its conversation and author opens again, through
// the conversation's key opened from its row.
func TestSealAndOpen(t *testing.T) {
	ring := keyring(t)
	sealed, version, key, err := ring.New()
	if err != nil || sealed == "" || !strings.HasPrefix(version, "local:") {
		t.Fatalf("new key %q %q: %v", sealed, version, err)
	}
	body := entities.Body{Text: "Meet at Tycho Station", Post: &entities.SharedPost{ID: 7, Type: "node.medium.text-service.note.v1"}}
	m := &entities.Message{ID: 1, ConversationID: 3, AuthorID: 21}
	if m.Body, err = Seal(key, 3, 21, body); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(m.Body), "Tycho") {
		t.Fatal("the body is in the clear")
	}

	opened, err := ring.Key(&entities.Conversation{ID: 3, SealedKey: sealed})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(opened, m)
	if err != nil || got.Text != body.Text || got.Post == nil || got.Post.ID != 7 {
		t.Fatalf("opened %+v: %v", got, err)
	}
}

// A body moved under another author, or into another conversation, is
// refused.
func TestOpenRefusesAMovedBody(t *testing.T) {
	_, _, key, _ := keyring(t).New()
	sealed, _ := Seal(key, 3, 21, entities.Body{Text: "mine"})

	for name, m := range map[string]*entities.Message{
		"another author":       {ConversationID: 3, AuthorID: 22, Body: sealed},
		"another conversation": {ConversationID: 4, AuthorID: 21, Body: sealed},
	} {
		if _, err := Open(key, m); !errors.Is(err, crypt.ErrSealed) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Opened keys are kept, up to the limit, and a forgotten one is opened
// again from its row.
func TestKeyringKeeps(t *testing.T) {
	ring := keyring(t)
	sealed, _, _, _ := ring.New()
	for id := int64(1); id <= keep+5; id++ {
		if _, err := ring.Key(&entities.Conversation{ID: id, SealedKey: sealed}); err != nil {
			t.Fatal(err)
		}
	}
	if len(ring.opened) != keep {
		t.Fatalf("kept %d keys", len(ring.opened))
	}
	if _, ok := ring.opened[1]; ok {
		t.Fatal("the oldest is kept")
	}
	ring.Forget(keep + 5)
	if _, ok := ring.opened[keep+5]; ok {
		t.Fatal("forgotten, and kept")
	}
	if _, err := ring.Key(&entities.Conversation{ID: keep + 5, SealedKey: "not a key"}); !errors.Is(err, crypt.ErrDataKey) {
		t.Fatalf("a key that cannot be opened: %v", err)
	}
}
