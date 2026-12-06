// Package keys makes and reads the key a person here signs with.
//
// Whatever is sent to another server in somebody's name is signed with a
// key of theirs, and the other server checks it against the public half,
// which it reads from the person's description. So the public half is told
// to anybody, and the private half is never out of this service: it is kept
// encrypted, and read only to sign.
package keys

import (
	"crypto"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
)

// Algorithm is the key every profile signs with. RSA with SHA-256 is what
// every server that speaks ActivityPub understands; 2048 bits is what they
// make themselves. AlgorithmMLDSA44 is the post-quantum key beside it
// (FIPS 204; roadmap row 196), published as a Multikey.
const (
	Algorithm        = "rsa-2048"
	AlgorithmMLDSA44 = "ml-dsa-44"
	bits             = 2048
)

// Pair is a key as it is kept: both halves, as PEM.
type Pair struct {
	PublicPEM  string
	PrivatePEM string
}

// Generate makes a new RSA key.
func Generate() (*Pair, error) {
	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		return nil, err
	}
	return pairOf(key, &key.PublicKey)
}

// GenerateOf makes a new key of a kind: Algorithm or AlgorithmMLDSA44.
func GenerateOf(algorithm string) (*Pair, error) {
	switch algorithm {
	case Algorithm:
		return Generate()
	case AlgorithmMLDSA44:
		key, err := mldsa.GenerateKey(mldsa.MLDSA44())
		if err != nil {
			return nil, err
		}
		return pairOf(key, key.Public())
	}
	return nil, errors.New("not a kind of key that is made: " + algorithm)
}

func pairOf(key any, publicKey crypto.PublicKey) (*Pair, error) {
	public, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		return nil, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}

	return &Pair{
		PublicPEM:  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public})),
		PrivatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})),
	}, nil
}

// ParsePrivate reads the private half back, to sign with.
func ParsePrivate(privatePEM string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(privatePEM))
	if block == nil {
		return nil, errors.New("no key in what was kept")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("what was kept is not an RSA key")
	}
	return key, nil
}

// ParsePublic reads a public half: ours, or one another server sent.
func ParsePublic(publicPEM string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(publicPEM))
	if block == nil {
		return nil, errors.New("no key in what was sent")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		// Some servers send the older form.
		if older, olderErr := x509.ParsePKCS1PublicKey(block.Bytes); olderErr == nil {
			return older, nil
		}
		return nil, err
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("what was sent is not an RSA key")
	}
	return key, nil
}

// ParsePublicAny reads a public half of any kind kept here: RSA or
// ML-DSA-44.
func ParsePublicAny(publicPEM string) (crypto.PublicKey, error) {
	block, _ := pem.Decode([]byte(publicPEM))
	if block == nil {
		return nil, errors.New("no key in what was kept")
	}
	return x509.ParsePKIXPublicKey(block.Bytes)
}
