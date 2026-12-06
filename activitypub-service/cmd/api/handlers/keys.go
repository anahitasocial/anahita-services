package handlers

import (
	"errors"
	"log"

	"activitypub/ap"
	"activitypub/data/repositories"
	"activitypub/keys"
	"activitypub/multikey"
)

// publicKeyOf is the public half of the RSA key a person signs with, made
// the first time it is asked for.
func (h *Handlers) publicKeyOf(nodeID int64) (string, error) {
	return h.keyOf(nodeID, keys.Algorithm)
}

// keyOf is the public half of a node's key of a kind, made the first time
// it is asked for.
//
// Two requests may both find no key and both make one. The table lets one
// in; the other reads that one. So whoever asks first, everybody is told
// the same key, which matters: a server that was told one key will refuse
// what is signed with another.
func (h *Handlers) keyOf(nodeID int64, algorithm string) (string, error) {
	key, err := h.Keys.Active(nodeID, algorithm)
	if err != nil {
		return "", err
	}
	if key != nil {
		return key.PublicKey, nil
	}

	pair, err := keys.GenerateOf(algorithm)
	if err != nil {
		return "", err
	}
	encrypted, err := h.Crypt.Encrypt(pair.PrivatePEM)
	if err != nil {
		return "", err
	}

	err = h.Keys.Add(&repositories.Key{
		NodeID:           nodeID,
		Algorithm:        algorithm,
		PublicKey:        pair.PublicPEM,
		PrivateEncrypted: encrypted,
	})
	if errors.Is(err, repositories.ErrKeyExists) {
		key, err = h.Keys.Active(nodeID, algorithm)
		if err != nil {
			return "", err
		}
		if key == nil {
			return "", repositories.ErrKeyExists
		}
		return key.PublicKey, nil
	}
	if err != nil {
		return "", err
	}

	return pair.PublicPEM, nil
}

// multikeysOf is a node's post-quantum key, ML-DSA-44, as the Multikey its
// description publishes in `assertionMethod` (FEP-521a; roadmap row 196),
// made the first time it is asked for. Nothing when it cannot be had: the
// RSA key is the one everybody reads, and the description goes out without
// it.
func (h *Handlers) multikeysOf(nodeID int64, owner string) []ap.Multikey {
	publicPEM, err := h.keyOf(nodeID, keys.AlgorithmMLDSA44)
	if err != nil {
		log.Println("activitypub ML-DSA-44 key:", err)
		return nil
	}
	public, err := keys.ParsePublicAny(publicPEM)
	if err != nil {
		log.Println("activitypub ML-DSA-44 key:", err)
		return nil
	}
	value, err := multikey.Encode(public)
	if err != nil {
		log.Println("activitypub ML-DSA-44 key:", err)
		return nil
	}
	return []ap.Multikey{{
		ID:                 owner + "#" + keys.AlgorithmMLDSA44 + "-key",
		Type:               "Multikey",
		Controller:         owner,
		PublicKeyMultibase: value,
	}}
}
