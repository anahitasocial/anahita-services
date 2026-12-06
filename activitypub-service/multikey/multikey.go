// Package multikey reads and writes the keys a profile publishes as
// Multikeys (FEP-521a, W3C Controlled Identifiers): a public key in
// `publicKeyMultibase`, its kind said by a multicodec prefix, the whole in
// multibase, base58btc ("z…") or base64url ("u…").
//
// The kinds read are the ones other servers publish, Mastodon's among them:
// Ed25519, ML-DSA-44 (post-quantum, FIPS 204), RSA and ECDSA P-256.
package multikey

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
)

// The multicodec codes for public keys
// (github.com/multiformats/multicodec, table.csv).
const (
	codeEd25519  = 0xed
	codeP256     = 0x1200
	codeRSA      = 0x1205
	codeMLDSA44  = 0x1210
	mldsa44Bytes = 1312
)

var ErrUnsupported = errors.New("not a kind of key that is read")

// Decode reads a publicKeyMultibase value.
func Decode(value string) (crypto.PublicKey, error) {
	if len(value) < 2 {
		return nil, errors.New("an empty multibase value")
	}
	var raw []byte
	var err error
	switch value[0] {
	case 'z':
		raw, err = decodeBase58(value[1:])
	case 'u':
		raw, err = base64.RawURLEncoding.DecodeString(value[1:])
	default:
		return nil, fmt.Errorf("multibase %q is not read", value[0])
	}
	if err != nil {
		return nil, err
	}

	code, n := uvarint(raw)
	if n <= 0 {
		return nil, errors.New("no multicodec prefix")
	}
	key := raw[n:]
	switch code {
	case codeEd25519:
		if len(key) != ed25519.PublicKeySize {
			return nil, errors.New("an Ed25519 key of the wrong size")
		}
		return ed25519.PublicKey(key), nil
	case codeMLDSA44:
		if len(key) != mldsa44Bytes {
			return nil, errors.New("an ML-DSA-44 key of the wrong size")
		}
		return mldsa.NewPublicKey(mldsa.MLDSA44(), key)
	case codeRSA:
		return x509.ParsePKCS1PublicKey(key)
	case codeP256:
		x, y := elliptic.UnmarshalCompressed(elliptic.P256(), key)
		if x == nil {
			return nil, errors.New("a P-256 key that cannot be read")
		}
		return &ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}, nil
	}
	return nil, ErrUnsupported
}

// Encode writes a public key as publicKeyMultibase, in base58btc.
func Encode(key crypto.PublicKey) (string, error) {
	var code uint64
	var raw []byte
	switch k := key.(type) {
	case ed25519.PublicKey:
		code, raw = codeEd25519, k
	case *mldsa.PublicKey:
		if k.Parameters() != mldsa.MLDSA44() {
			return "", ErrUnsupported
		}
		code, raw = codeMLDSA44, k.Bytes()
	case *rsa.PublicKey:
		code, raw = codeRSA, x509.MarshalPKCS1PublicKey(k)
	case *ecdsa.PublicKey:
		if k.Curve != elliptic.P256() {
			return "", ErrUnsupported
		}
		code, raw = codeP256, elliptic.MarshalCompressed(elliptic.P256(), k.X, k.Y)
	default:
		return "", ErrUnsupported
	}
	return "z" + encodeBase58(append(putUvarint(code), raw...)), nil
}

func uvarint(b []byte) (uint64, int) {
	var x uint64
	for i, c := range b {
		if i == 9 {
			return 0, -1
		}
		x |= uint64(c&0x7f) << (7 * uint(i))
		if c < 0x80 {
			return x, i + 1
		}
	}
	return 0, 0
}

func putUvarint(x uint64) []byte {
	var out []byte
	for x >= 0x80 {
		out = append(out, byte(x)|0x80)
		x >>= 7
	}
	return append(out, byte(x))
}

const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

func decodeBase58(s string) ([]byte, error) {
	n := new(big.Int)
	radix := big.NewInt(58)
	zeros := 0
	for zeros < len(s) && s[zeros] == '1' {
		zeros++
	}
	for _, c := range []byte(s) {
		i := indexOf(c)
		if i < 0 {
			return nil, fmt.Errorf("%q is not base58", c)
		}
		n.Mul(n, radix)
		n.Add(n, big.NewInt(int64(i)))
	}
	return append(make([]byte, zeros), n.Bytes()...), nil
}

func encodeBase58(b []byte) string {
	n := new(big.Int).SetBytes(b)
	radix := big.NewInt(58)
	mod := new(big.Int)
	var out []byte
	for n.Sign() > 0 {
		n.DivMod(n, radix, mod)
		out = append(out, alphabet[mod.Int64()])
	}
	for _, c := range b {
		if c != 0 {
			break
		}
		out = append(out, '1')
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}

func indexOf(c byte) int {
	for i := 0; i < len(alphabet); i++ {
		if alphabet[i] == c {
			return i
		}
	}
	return -1
}
