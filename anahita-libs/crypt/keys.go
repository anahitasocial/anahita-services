package crypt

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	b64 "encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

// Keys of their own, each sealed under the server's key (a Crypt): one for
// each direct conversation (anahita-services docs/plans/done/direct-messages.md,
// Part 3). What a key seals is opened with that key alone, so that:
//
//  1. deleting the key, when everybody has left the conversation, leaves
//     what it sealed unreadable for good, in the database and in backups
//     taken after; a backup taken before holds the sealed key too, and is
//     read with the server's key until that backup is gone;
//  2. changing the server's key means sealing each key again, not each
//     thing a key sealed;
//  3. on KMS, the server's key is asked once for each key opened, not for
//     each thing read.
//
// AES-256-GCM, with a nonce of its own for every value sealed, and the
// caller's associated data bound to it: a value moved to where other data
// is expected is refused, not read.

// DataKeySize is the length of a key, in bytes: AES-256.
const DataKeySize = 32

// ErrDataKey is a sealed key that cannot be opened: changed, cut short, or
// sealed under another server key.
var ErrDataKey = errors.New("crypt: the key cannot be opened")

// ErrSealed is a value a DataKey cannot open: changed, cut short, sealed
// with another key, or bound to other associated data.
var ErrSealed = errors.New("crypt: the value cannot be opened")

// DataKey seals and opens values with a key of its own.
type DataKey struct {
	aead cipher.AEAD
}

// NewDataKey makes a key, and returns it sealed under the server's key, to
// be stored, and ready for use.
func NewDataKey(server Crypt) (string, *DataKey, error) {
	raw := make([]byte, DataKeySize)
	if _, err := io.ReadFull(rand.Reader, raw); err != nil {
		return "", nil, fmt.Errorf("crypt: could not make a key: %w", err)
	}
	sealed, err := server.Encrypt(b64.StdEncoding.EncodeToString(raw))
	if err != nil {
		return "", nil, fmt.Errorf("crypt: could not seal a key: %w", err)
	}
	key, err := dataKey(raw)
	if err != nil {
		return "", nil, err
	}
	return sealed, key, nil
}

// OpenDataKey opens a key NewDataKey sealed under the same server key.
func OpenDataKey(server Crypt, sealed string) (*DataKey, error) {
	opened, err := server.Decrypt(sealed)
	if err != nil {
		return nil, ErrDataKey
	}
	raw, err := b64.StdEncoding.DecodeString(opened)
	if err != nil || len(raw) != DataKeySize {
		return nil, ErrDataKey
	}
	return dataKey(raw)
}

func dataKey(raw []byte) (*DataKey, error) {
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, fmt.Errorf("crypt: could not create cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("crypt: could not create GCM: %w", err)
	}
	return &DataKey{aead: aead}, nil
}

// Seal seals a value, bound to the associated data: nonce, then the sealed
// value and its tag.
func (key *DataKey) Seal(value, associated []byte) ([]byte, error) {
	nonce := make([]byte, key.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("crypt: could not generate nonce: %w", err)
	}
	return key.aead.Seal(nonce, nonce, value, associated), nil
}

// Open opens what Seal sealed with this key and the same associated data.
// Anything else is ErrSealed.
func (key *DataKey) Open(sealed, associated []byte) ([]byte, error) {
	size := key.aead.NonceSize()
	if len(sealed) < size+key.aead.Overhead() {
		return nil, ErrSealed
	}
	opened, err := key.aead.Open(nil, sealed[:size], sealed[size:], associated)
	if err != nil {
		return nil, ErrSealed
	}
	return opened, nil
}

// Version names the server's key, so that what it sealed records which
// key that was, and can be sealed again when the key is changed: the first
// 16 hexadecimal digits of a hash of the local key, or the KMS key's id.
// Nothing new to set: the key is its own name. "" for a Crypt that cannot
// say.
func Version(server Crypt) string {
	if versioned, ok := server.(interface{ Version() string }); ok {
		return versioned.Version()
	}
	return ""
}

// localVersion is a local key's name: a hash of the key, with a label of
// its own so that it is like no other hash of it, cut to 16 digits. It
// says which key, and nothing of the key.
func localVersion(key string) string {
	sum := sha256.Sum256([]byte("anahita crypt key version\x00" + key))
	return "local:" + hex.EncodeToString(sum[:8])
}
