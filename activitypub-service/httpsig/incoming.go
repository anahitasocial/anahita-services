package httpsig

import (
	"crypto"
	"crypto/rsa"
	"net/http"
	"time"
)

// Incoming is a request's signature in either form: RFC 9421, when the
// request has Signature-Input, and draft-cavage otherwise, as before.
type Incoming struct {
	// KeyID is the key it names.
	KeyID   string
	cavage  *Signature
	message *MessageSignature
}

// ParseIncoming reads a request's signature, in whichever form it came.
func ParseIncoming(req *http.Request) (*Incoming, error) {
	if HasMessageSignature(req) {
		sig, err := ParseMessage(req)
		if err != nil {
			return nil, err
		}
		return &Incoming{KeyID: sig.KeyID, message: sig}, nil
	}
	sig, err := Parse(req)
	if err != nil {
		return nil, err
	}
	return &Incoming{KeyID: sig.KeyID, cavage: sig}, nil
}

// Verify checks the signature with a key: any kind for RFC 9421, RSA alone
// for draft-cavage. Requests reach the services over https alone, so that
// is the scheme in RFC 9421's @target-uri.
func (s *Incoming) Verify(req *http.Request, body []byte, key crypto.PublicKey, now time.Time) error {
	if s.message != nil {
		return VerifyMessage(req, body, s.message, key, "https", now)
	}
	rsaKey, ok := key.(*rsa.PublicKey)
	if !ok {
		return ErrAlgorithm
	}
	return Verify(req, body, s.cavage, rsaKey, now)
}

// IsMessageSignature says the request was signed with RFC 9421.
func (s *Incoming) IsMessageSignature() bool { return s.message != nil }
