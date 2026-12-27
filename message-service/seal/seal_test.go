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

// A message sealed for its chat and author opens again, through
// the chat's key opened from its row.
func TestSealAndOpen(t *testing.T) {
	ring := keyring(t)
	sealed, version, key, err := ring.New()
	if err != nil || sealed == "" || !strings.HasPrefix(version, "local:") {
		t.Fatalf("new key %q %q: %v", sealed, version, err)
	}
	body := entities.Body{Text: "Meet at Tycho Station", Post: &entities.SharedPost{ID: 7, Type: "node.medium.text-service.note.v1"}}
	m := &entities.Message{ID: 1, ChatID: 3, AuthorID: 21}
	if m.Body, err = Seal(key, 3, 21, body); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(m.Body), "Tycho") {
		t.Fatal("the body is in the clear")
	}

	opened, err := ring.Key(&entities.Chat{ID: 3, SealedKey: sealed})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(opened, m)
	if err != nil || got.Text != body.Text || got.Post == nil || got.Post.ID != 7 {
		t.Fatalf("opened %+v: %v", got, err)
	}
}

// A body moved under another author, or into another chat, is
// refused.
func TestOpenRefusesAMovedBody(t *testing.T) {
	_, _, key, _ := keyring(t).New()
	sealed, _ := Seal(key, 3, 21, entities.Body{Text: "mine"})

	for name, m := range map[string]*entities.Message{
		"another author": {ChatID: 3, AuthorID: 22, Body: sealed},
		"another chat":   {ChatID: 4, AuthorID: 21, Body: sealed},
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
		if _, err := ring.Key(&entities.Chat{ID: id, SealedKey: sealed}); err != nil {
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
	if _, err := ring.Key(&entities.Chat{ID: keep + 5, SealedKey: "not a key"}); !errors.Is(err, crypt.ErrDataKey) {
		t.Fatalf("a key that cannot be opened: %v", err)
	}
}

// THE RULE THIS GUARDS: a photo's size opens only as itself, in its own
// chat: never as another photo, another size, or in another chat.
func TestPhotoIsBoundToItsChatPhotoAndSize(t *testing.T) {
	ring := keyring(t)
	_, _, key, err := ring.New()
	if err != nil {
		t.Fatal(err)
	}
	picture := []byte("\xff\xd8\xff a photo of Ceres Station")
	sealed, err := SealPhoto(key, 3, 9, "medium", picture)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sealed), "Ceres") {
		t.Fatal("the photo is in the clear")
	}
	plain, err := OpenPhoto(key, 3, 9, "medium", sealed)
	if err != nil || string(plain) != string(picture) {
		t.Fatalf("opened %q: %v", plain, err)
	}
	for _, moved := range []struct {
		chat, photo int64
		size        string
	}{{4, 9, "medium"}, {3, 10, "medium"}, {3, 9, "large"}} {
		if _, err := OpenPhoto(key, moved.chat, moved.photo, moved.size, sealed); err == nil {
			t.Errorf("opened as chat %d, photo %d, %s", moved.chat, moved.photo, moved.size)
		}
	}
}
