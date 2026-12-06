package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"testing"

	"activitypub/multikey"
)

func TestTheirMultikeysAreRead(t *testing.T) {
	_, ed, _ := ed25519.GenerateKey(rand.Reader)
	ml, _ := mldsa.GenerateKey(mldsa.MLDSA44())
	edValue, _ := multikey.Encode(ed.Public())
	mlValue, _ := multikey.Encode(ml.Public())

	described := alice()
	described["assertionMethod"] = []any{
		map[string]any{"id": aliceID + "#ed25519-key", "type": "Multikey", "controller": aliceID, "publicKeyMultibase": edValue},
		// Somebody else's, on another server, and not a Multikey: passed over.
		map[string]any{"id": "https://evil.example/k#1", "type": "Multikey", "controller": aliceID, "publicKeyMultibase": edValue},
		map[string]any{"id": aliceID + "#other", "type": "Multikey", "controller": "https://mastodon.example/users/bob", "publicKeyMultibase": edValue},
		map[string]any{"id": aliceID + "#jwk", "type": "JsonWebKey", "controller": aliceID},
		aliceID + "#by-address",
		map[string]any{"id": aliceID + "#broken", "type": "Multikey", "controller": aliceID, "publicKeyMultibase": "zzz"},
	}
	described["authentication"] = map[string]any{
		"id": aliceID + "#ml-dsa-44-key", "type": "Multikey", "controller": aliceID, "publicKeyMultibase": mlValue,
	}

	f := &fakeFetcher{objects: map[string]map[string]any{aliceID: described}}
	actor, err := Fetch(context.Background(), f, aliceID, ours)
	if err != nil {
		t.Fatal(err)
	}
	if len(actor.Multikeys) != 2 {
		t.Fatalf("read %d Multikeys: %v", len(actor.Multikeys), actor.Multikeys)
	}
	if key, ok := actor.Key(aliceID + "#ed25519-key").(ed25519.PublicKey); !ok || !key.Equal(ed.Public()) {
		t.Error("the Ed25519 key")
	}
	if key, ok := actor.Key(aliceID + "#ml-dsa-44-key").(*mldsa.PublicKey); !ok || !key.Equal(ml.Public()) {
		t.Error("the ML-DSA-44 key")
	}
	if actor.Key(aliceID+"#main-key") == nil {
		t.Error("the RSA key in publicKey")
	}
	if actor.Key(aliceID+"#other") != nil || actor.Key("https://evil.example/k#1") != nil {
		t.Error("a key that is not theirs")
	}
}

// A Multikey at an address of its own says whose it is with `controller`.
func TestAMultikeysOwnerIsItsController(t *testing.T) {
	keyID := "https://mastodon.example/keys/alice-ml-dsa"
	f := &fakeFetcher{objects: map[string]map[string]any{
		keyID: {"id": keyID, "type": "Multikey", "controller": aliceID, "publicKeyMultibase": "z"},
	}}
	owner, err := KeyOwner(context.Background(), f, keyID)
	if err != nil || owner != aliceID {
		t.Errorf("owner %q, %v", owner, err)
	}

	f.objects[keyID]["controller"] = "https://evil.example/users/alice"
	if _, err := KeyOwner(context.Background(), f, keyID); err == nil {
		t.Error("believed a controller on another server")
	}
}
