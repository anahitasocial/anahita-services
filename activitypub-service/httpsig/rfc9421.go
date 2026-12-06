package httpsig

// HTTP Message Signatures, RFC 9421: the standard that takes draft-cavage's
// place (roadmap row 196 of anahita-web). A request that has a
// Signature-Input header is read this way; one that has only Signature, as
// draft-cavage. Both are read; neither is dropped.
//
// What is asked of a signature is what Mastodon asks: created and keyid;
// @method and @target-uri covered; content-digest covered when there is a
// body, and matching it. The algorithm is the key's, from what its owner
// publishes; an alg parameter, when there is one, must agree with it.

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The algorithms, as RFC 9421's registry names them; ML-DSA-44 as Mastodon
// and the drafts name it.
const (
	AlgRSA     = "rsa-v1_5-sha256"
	AlgRSAPSS  = "rsa-pss-sha512"
	AlgECDSA   = "ecdsa-p256-sha256"
	AlgEd25519 = "ed25519"
	AlgMLDSA44 = "ml-dsa-44"
)

// HasMessageSignature says a request is signed as RFC 9421 signs.
func HasMessageSignature(req *http.Request) bool {
	return req.Header.Get("Signature-Input") != ""
}

// MessageSignature is one signature of a request, as RFC 9421 writes it.
type MessageSignature struct {
	Label      string
	Components []string
	KeyID      string
	Alg        string
	Created    time.Time
	Expires    time.Time
	Value      []byte
	params     []param
}

type param struct {
	name  string
	value any // string, int64, bool, or token
}

type token string

// ParseMessage reads a request's Signature-Input and Signature. Of several
// signatures, the first that names a key is the one read.
func ParseMessage(req *http.Request) (*MessageSignature, error) {
	inputs, err := parseDictionary(strings.Join(req.Header.Values("Signature-Input"), ", "))
	if err != nil {
		return nil, fmt.Errorf("%w: Signature-Input: %v", ErrMalformed, err)
	}
	values, err := parseDictionary(strings.Join(req.Header.Values("Signature"), ", "))
	if err != nil {
		return nil, fmt.Errorf("%w: Signature: %v", ErrMalformed, err)
	}

	for _, input := range inputs {
		if input.list == nil {
			continue
		}
		sig := &MessageSignature{Label: input.name, params: input.params}
		for _, item := range input.list {
			if len(item.params) > 0 {
				return nil, fmt.Errorf("%w: component %q has parameters, which are not read", ErrMalformed, item.text)
			}
			sig.Components = append(sig.Components, strings.ToLower(item.text))
		}
		for _, p := range input.params {
			switch p.name {
			case "keyid":
				sig.KeyID, _ = p.value.(string)
			case "alg":
				sig.Alg, _ = p.value.(string)
			case "created":
				if n, ok := p.value.(int64); ok {
					sig.Created = time.Unix(n, 0)
				}
			case "expires":
				if n, ok := p.value.(int64); ok {
					sig.Expires = time.Unix(n, 0)
				}
			}
		}
		if sig.KeyID == "" {
			continue
		}
		for _, v := range values {
			if v.name == input.name && v.bytes != nil {
				sig.Value = v.bytes
			}
		}
		if sig.Value == nil {
			return nil, fmt.Errorf("%w: no Signature for %q", ErrMalformed, input.name)
		}
		if sig.Created.IsZero() {
			return nil, fmt.Errorf("%w: created is required", ErrMalformed)
		}
		return sig, nil
	}
	return nil, ErrNoSignature
}

// VerifyMessage checks a signature against the request, its body and the
// key its keyid names. scheme is how the request reached this server, for
// @target-uri: "https" behind the gateway.
func VerifyMessage(req *http.Request, body []byte, sig *MessageSignature, key crypto.PublicKey, scheme string, now time.Time) error {
	if !covers(sig, "@method") || !covers(sig, "@target-uri") {
		return fmt.Errorf("%w: @method and @target-uri must be signed", ErrNotCovered)
	}
	if len(body) > 0 && !covers(sig, "content-digest") {
		return fmt.Errorf("%w: a body's Content-Digest must be signed", ErrNotCovered)
	}
	if skew := now.Sub(sig.Created); skew > MaxSkew || skew < -MaxSkew {
		return ErrDate
	}
	if !sig.Expires.IsZero() && now.After(sig.Expires.Add(time.Minute)) {
		return ErrDate
	}
	if covers(sig, "content-digest") {
		if err := checkContentDigest(req.Header.Get("Content-Digest"), body); err != nil {
			return err
		}
	}

	base, err := SignatureBase(req, sig, scheme)
	if err != nil {
		return err
	}
	return verifyWith(key, sig.Alg, []byte(base), sig.Value)
}

func covers(sig *MessageSignature, component string) bool {
	for _, c := range sig.Components {
		if c == component {
			return true
		}
	}
	return false
}

// verifyWith checks a signature with a key of any kind that is read.
func verifyWith(key crypto.PublicKey, alg string, base, value []byte) error {
	agrees := func(names ...string) error {
		if alg == "" {
			return nil
		}
		for _, n := range names {
			if alg == n {
				return nil
			}
		}
		return fmt.Errorf("%w: alg %q does not go with the key", ErrBadSignature, alg)
	}

	switch k := key.(type) {
	case *rsa.PublicKey:
		if err := agrees(AlgRSA, AlgRSAPSS); err != nil {
			return err
		}
		if alg == AlgRSAPSS {
			sum := sha512.Sum512(base)
			if rsa.VerifyPSS(k, crypto.SHA512, sum[:], value, nil) != nil {
				return ErrBadSignature
			}
			return nil
		}
		sum := sha256.Sum256(base)
		if rsa.VerifyPKCS1v15(k, crypto.SHA256, sum[:], value) != nil {
			return ErrBadSignature
		}
		return nil
	case *ecdsa.PublicKey:
		if err := agrees(AlgECDSA); err != nil {
			return err
		}
		if len(value) != 64 {
			return ErrBadSignature
		}
		sum := sha256.Sum256(base)
		r, s := new(big.Int).SetBytes(value[:32]), new(big.Int).SetBytes(value[32:])
		if !ecdsa.Verify(k, sum[:], r, s) {
			return ErrBadSignature
		}
		return nil
	case ed25519.PublicKey:
		if err := agrees(AlgEd25519); err != nil {
			return err
		}
		if !ed25519.Verify(k, base, value) {
			return ErrBadSignature
		}
		return nil
	case *mldsa.PublicKey:
		if err := agrees(AlgMLDSA44, "mldsa44"); err != nil {
			return err
		}
		if mldsa.Verify(k, base, value, nil) != nil {
			return ErrBadSignature
		}
		return nil
	}
	return fmt.Errorf("%w: a kind of key that is not read", ErrBadSignature)
}

// checkContentDigest compares Content-Digest (RFC 9530) with the body: a
// SHA-256 or SHA-512 that matches; one that does not match is refused.
func checkContentDigest(header string, body []byte) error {
	digests, err := parseDictionary(header)
	if err != nil || len(digests) == 0 {
		return fmt.Errorf("%w: Content-Digest cannot be read", ErrDigest)
	}
	matched := false
	for _, d := range digests {
		var sum []byte
		switch d.name {
		case "sha-256":
			s := sha256.Sum256(body)
			sum = s[:]
		case "sha-512":
			s := sha512.Sum512(body)
			sum = s[:]
		default:
			continue
		}
		if d.bytes == nil || subtle.ConstantTimeCompare(d.bytes, sum) != 1 {
			return ErrDigest
		}
		matched = true
	}
	if !matched {
		return fmt.Errorf("%w: neither SHA-256 nor SHA-512", ErrDigest)
	}
	return nil
}

// ContentDigest is the Content-Digest header for a body.
func ContentDigest(body []byte) string {
	sum := sha256.Sum256(body)
	return "sha-256=:" + base64.StdEncoding.EncodeToString(sum[:]) + ":"
}

// SignatureBase is what is signed (RFC 9421, section 2.5).
func SignatureBase(req *http.Request, sig *MessageSignature, scheme string) (string, error) {
	var b strings.Builder
	for _, c := range sig.Components {
		value, err := componentValue(req, c, scheme)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "%q: %s\n", c, value)
	}
	fmt.Fprintf(&b, "\"@signature-params\": %s", serializeParams(sig.Components, sig.params))
	return b.String(), nil
}

func componentValue(req *http.Request, name, scheme string) (string, error) {
	authority := strings.ToLower(req.Host)
	if authority == "" && req.URL != nil {
		authority = strings.ToLower(req.URL.Host)
	}
	if h, port, ok := strings.Cut(authority, ":"); ok && ((scheme == "https" && port == "443") || (scheme == "http" && port == "80")) {
		authority = h
	}
	path := req.URL.EscapedPath()
	if path == "" {
		path = "/"
	}
	target := path
	if req.URL.RawQuery != "" {
		target += "?" + req.URL.RawQuery
	}

	switch name {
	case "@method":
		return strings.ToUpper(req.Method), nil
	case "@target-uri":
		return strings.ToLower(scheme) + "://" + authority + target, nil
	case "@authority":
		return authority, nil
	case "@scheme":
		return strings.ToLower(scheme), nil
	case "@path":
		return path, nil
	case "@query":
		return "?" + req.URL.RawQuery, nil
	case "@request-target":
		return target, nil
	case "host":
		return authority, nil
	}
	if strings.HasPrefix(name, "@") {
		return "", fmt.Errorf("%w: component %q is not read", ErrMalformed, name)
	}
	values := req.Header.Values(name)
	if len(values) == 0 {
		return "", fmt.Errorf("%w: %s is signed but missing", ErrMalformed, name)
	}
	for i := range values {
		values[i] = strings.TrimSpace(values[i])
	}
	return strings.Join(values, ", "), nil
}

func serializeParams(components []string, params []param) string {
	var b strings.Builder
	b.WriteByte('(')
	for i, c := range components {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(strconv.Quote(c))
	}
	b.WriteByte(')')
	for _, p := range params {
		b.WriteByte(';')
		b.WriteString(p.name)
		switch v := p.value.(type) {
		case string:
			b.WriteByte('=')
			b.WriteString(quoteSF(v))
		case int64:
			b.WriteByte('=')
			b.WriteString(strconv.FormatInt(v, 10))
		case token:
			b.WriteByte('=')
			b.WriteString(string(v))
		case bool:
			if !v {
				b.WriteString("=?0")
			}
		}
	}
	return b.String()
}

func quoteSF(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// SignMessage signs a request as RFC 9421 does, with Mastodon's
// components: @method, @target-uri, and content-digest when there is a
// body. The algorithm is the key's.
func SignMessage(req *http.Request, body []byte, keyID string, key crypto.Signer, now time.Time) error {
	if req.URL == nil || req.URL.Host == "" {
		return errors.New("a request with nowhere to go cannot be signed")
	}
	req.Host = req.URL.Host
	components := []string{"@method", "@target-uri"}
	if len(body) > 0 {
		req.Header.Set("Content-Digest", ContentDigest(body))
		components = append(components, "content-digest")
	}
	sig := &MessageSignature{
		Label:      "sig1",
		Components: components,
		KeyID:      keyID,
		Created:    now,
		params: []param{
			{"created", now.Unix()},
			{"keyid", keyID},
		},
	}
	base, err := SignatureBase(req, sig, req.URL.Scheme)
	if err != nil {
		return err
	}

	var value []byte
	switch key.Public().(type) {
	case *rsa.PublicKey:
		sum := sha256.Sum256([]byte(base))
		value, err = key.Sign(rand.Reader, sum[:], crypto.SHA256)
	case ed25519.PublicKey, *mldsa.PublicKey:
		value, err = key.Sign(rand.Reader, []byte(base), crypto.Hash(0))
	default:
		return errors.New("a kind of key that does not sign here")
	}
	if err != nil {
		return err
	}

	req.Header.Set("Signature-Input", "sig1="+serializeParams(components, sig.params))
	req.Header.Set("Signature", "sig1=:"+base64.StdEncoding.EncodeToString(value)+":")
	return nil
}
