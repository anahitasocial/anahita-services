package crypt

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func server(t *testing.T, key string) Crypt {
	t.Helper()
	c, err := NewLocalCrypt(key)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// A key made and sealed is opened again under the same server key, and
// what one opening seals, another opens.
func TestDataKeyRoundTrip(t *testing.T) {
	s := server(t, strings.Repeat("a", 32))
	sealedKey, key, err := NewDataKey(s)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := key.Seal([]byte("hello"), []byte("conversation:1"))
	if err != nil {
		t.Fatal(err)
	}
	again, err := OpenDataKey(s, sealedKey)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := again.Open(sealed, []byte("conversation:1"))
	if err != nil || string(opened) != "hello" {
		t.Fatalf("opened %q, %v", opened, err)
	}
}

// Sealing the same value twice gives two different results: a nonce each.
func TestDataKeySealsWithANonceEach(t *testing.T) {
	_, key, _ := NewDataKey(server(t, strings.Repeat("a", 32)))
	one, _ := key.Seal([]byte("same"), nil)
	two, _ := key.Seal([]byte("same"), nil)
	if bytes.Equal(one, two) {
		t.Fatal("sealed twice alike")
	}
}

// What is refused: other associated data, another key, a changed or
// shortened value, and a key sealed under another server key.
func TestDataKeyRefuses(t *testing.T) {
	s := server(t, strings.Repeat("a", 32))
	sealedKey, key, _ := NewDataKey(s)
	_, other, _ := NewDataKey(s)
	sealed, _ := key.Seal([]byte("hello"), []byte("author:1"))

	if _, err := key.Open(sealed, []byte("author:2")); !errors.Is(err, ErrSealed) {
		t.Errorf("other associated data: %v", err)
	}
	if _, err := other.Open(sealed, []byte("author:1")); !errors.Is(err, ErrSealed) {
		t.Errorf("another key: %v", err)
	}
	changed := append([]byte{}, sealed...)
	changed[len(changed)-1] ^= 1
	if _, err := key.Open(changed, []byte("author:1")); !errors.Is(err, ErrSealed) {
		t.Errorf("changed: %v", err)
	}
	if _, err := key.Open(sealed[:4], []byte("author:1")); !errors.Is(err, ErrSealed) {
		t.Errorf("shortened: %v", err)
	}
	if _, err := OpenDataKey(server(t, strings.Repeat("b", 32)), sealedKey); !errors.Is(err, ErrDataKey) {
		t.Errorf("another server key: %v", err)
	}
}

// A key's version says which key, the same each time, different for
// another, and nothing of the key itself.
func TestVersion(t *testing.T) {
	a := strings.Repeat("a", 32)
	one, two := Version(server(t, a)), Version(server(t, a))
	other := Version(server(t, strings.Repeat("b", 32)))
	if one == "" || one != two {
		t.Fatalf("versions %q and %q", one, two)
	}
	if one == other {
		t.Fatal("two keys named alike")
	}
	if !strings.HasPrefix(one, "local:") || len(one) != len("local:")+16 || strings.Contains(one, a) {
		t.Fatalf("version %q", one)
	}
	if Version(nil) != "" {
		t.Fatal("no Crypt has no version")
	}
}
