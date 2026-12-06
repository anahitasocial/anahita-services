package multikey

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"strings"
	"testing"
)

type equaler interface{ Equal(crypto.PublicKey) bool }

func TestEachKindIsWrittenAndReadBack(t *testing.T) {
	r, _ := rsa.GenerateKey(rand.Reader, 2048)
	_, e, _ := ed25519.GenerateKey(rand.Reader)
	p, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	m, _ := mldsa.GenerateKey(mldsa.MLDSA44())

	for name, key := range map[string]crypto.PublicKey{
		"RSA": r.Public(), "Ed25519": e.Public(), "P-256": p.Public(), "ML-DSA-44": m.Public(),
	} {
		value, err := Encode(key)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.HasPrefix(value, "z") {
			t.Errorf("%s: %q is not base58btc", name, value)
		}
		back, err := Decode(value)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !key.(equaler).Equal(back) {
			t.Errorf("%s: read back as another key", name)
		}
	}
}

// FEP-521a's own example, an Ed25519 key, and the same key in base64url.
func TestFEP521asExample(t *testing.T) {
	const value = "z6MkrJVnaZkeFzdQyMZu1cgjg7k1pZZ6pvBQ7XJPt4swbTQ2"
	key, err := Decode(value)
	if err != nil {
		t.Fatal(err)
	}
	ed, ok := key.(ed25519.PublicKey)
	if !ok || len(ed) != ed25519.PublicKeySize {
		t.Fatalf("read as %T", key)
	}
	if again, _ := Encode(ed); again != value {
		t.Errorf("written again as %q", again)
	}
	raw := append([]byte{0xed, 0x01}, ed...)
	if back, err := Decode("u" + base64.RawURLEncoding.EncodeToString(raw)); err != nil || !ed.Equal(back) {
		t.Errorf("base64url: %v", err)
	}
}

func TestWhatIsNotRead(t *testing.T) {
	for _, value := range []string{
		"",
		"z",
		"m" + base64.StdEncoding.EncodeToString([]byte{0xed, 0x01, 1, 2}), // multibase not read
		"z0OIl", // not base58
		"u" + base64.RawURLEncoding.EncodeToString([]byte{0xed, 0x01, 1, 2}), // Ed25519, too short
		"u" + base64.RawURLEncoding.EncodeToString([]byte{0xe7, 0x01, 1, 2}), // secp256k1, not read
		"u" + base64.RawURLEncoding.EncodeToString([]byte{0x90, 0x24, 1, 2}), // ML-DSA-44, too short
	} {
		if _, err := Decode(value); err == nil {
			t.Errorf("read %q", value)
		}
	}
}
