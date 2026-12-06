package httpsig

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// RFC 9421, appendix B.2.6: the RFC's own request, Ed25519 key and
// signature.
func TestTheRFCsOwnEd25519Example(t *testing.T) {
	req := httptest.NewRequest("POST", "http://example.com/foo?param=Value&Pet=dog", strings.NewReader(`{"hello": "world"}`))
	req.Host = "example.com"
	req.Header.Set("Date", "Tue, 20 Apr 2021 02:07:55 GMT")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Length", "18")
	req.Header.Set("Signature-Input", `sig-b26=("date" "@method" "@path" "@authority" "content-type" "content-length");created=1618884473;keyid="test-key-ed25519"`)
	req.Header.Set("Signature", `sig-b26=:wqcAqbmYJ2ji2glfAMaRy4gruYYnx2nEFN2HN6jrnDnQCK1u02Gb04v9EDgwUPiu4A0w6vuQv5lIp5WPpBKRCw==:`)

	sig, err := ParseMessage(req)
	if err != nil {
		t.Fatal(err)
	}
	base, err := SignatureBase(req, sig, "https")
	if err != nil {
		t.Fatal(err)
	}
	want := `"date": Tue, 20 Apr 2021 02:07:55 GMT
"@method": POST
"@path": /foo
"@authority": example.com
"content-type": application/json
"content-length": 18
"@signature-params": ("date" "@method" "@path" "@authority" "content-type" "content-length");created=1618884473;keyid="test-key-ed25519"`
	if base != want {
		t.Fatalf("the base:\n%s\nwant:\n%s", base, want)
	}

	block, _ := pem.Decode([]byte("-----BEGIN PUBLIC KEY-----\nMCowBQYDK2VwAyEAJrQLj5P/89iXES9+vFgrIy29clF9CC/oPPsw3c5D0bs=\n-----END PUBLIC KEY-----\n"))
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyWith(key, sig.Alg, []byte(base), sig.Value); err != nil {
		t.Errorf("the RFC's signature: %v", err)
	}
}

func signers(t *testing.T) map[string]crypto.Signer {
	t.Helper()
	r, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	_, e, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	m, err := mldsa.GenerateKey(mldsa.MLDSA44())
	if err != nil {
		t.Fatal(err)
	}
	return map[string]crypto.Signer{"RSA": r, "Ed25519": e, "ML-DSA-44": m}
}

func signed(t *testing.T, key crypto.Signer, body []byte, now time.Time) *http.Request {
	t.Helper()
	req, _ := http.NewRequest("POST", "https://banu.example/inbox", bytes.NewReader(body))
	if err := SignMessage(req, body, "https://mastodon.example/users/holden#main-key", key, now); err != nil {
		t.Fatal(err)
	}
	return req
}

// What arrives is the request as the server reads it: its target a path.
func arrived(sent *http.Request, body []byte) *http.Request {
	req := httptest.NewRequest(sent.Method, sent.URL.RequestURI(), bytes.NewReader(body))
	req.Host = sent.Host
	req.Header = sent.Header.Clone()
	return req
}

func TestEachKindOfKeySignsAndIsChecked(t *testing.T) {
	now := time.Now()
	body := []byte(`{"type":"Follow"}`)
	for name, key := range signers(t) {
		req := arrived(signed(t, key, body, now), body)
		if !HasMessageSignature(req) {
			t.Fatalf("%s: no Signature-Input", name)
		}
		sig, err := ParseMessage(req)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if sig.KeyID != "https://mastodon.example/users/holden#main-key" {
			t.Errorf("%s: keyid %q", name, sig.KeyID)
		}
		if err := VerifyMessage(req, body, sig, key.Public(), "https", now); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestWhatIsRefused(t *testing.T) {
	now := time.Now()
	body := []byte(`{"type":"Follow"}`)
	keys := signers(t)
	key := keys["ML-DSA-44"]

	check := func(name string, req *http.Request, body []byte, with crypto.PublicKey, when time.Time, want error) {
		t.Helper()
		sig, err := ParseMessage(req)
		if err == nil {
			err = VerifyMessage(req, body, sig, with, "https", when)
		}
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
	}

	check("another body", arrived(signed(t, key, body, now), body), []byte(`{"type":"Block"}`), key.Public(), now, ErrDigest)
	check("another key", arrived(signed(t, key, body, now), body), body, keys["Ed25519"].Public(), now, ErrBadSignature)
	check("an hour old", arrived(signed(t, key, body, now.Add(-time.Hour)), body), body, key.Public(), now, ErrDate)

	elsewhere := arrived(signed(t, key, body, now), body)
	elsewhere.Host = "other.example"
	check("sent to another server", elsewhere, body, key.Public(), now, ErrBadSignature)

	weak := arrived(signed(t, key, body, now), body)
	weak.Header.Set("Signature-Input", strings.Replace(weak.Header.Get("Signature-Input"), `"@target-uri" `, "", 1))
	check("@target-uri not signed", weak, body, key.Public(), now, ErrNotCovered)

	lying := arrived(signed(t, key, body, now), body)
	lying.Header.Set("Signature-Input", lying.Header.Get("Signature-Input")+`;alg="ed25519"`)
	check("an alg that is not the key's", lying, body, key.Public(), now, ErrBadSignature)

	params := arrived(signed(t, key, body, now), body)
	params.Header.Set("Signature-Input", strings.Replace(params.Header.Get("Signature-Input"), `"@method"`, `"@method";req`, 1))
	check("a component with parameters", params, body, key.Public(), now, ErrMalformed)

	unsigned := httptest.NewRequest("POST", "/inbox", nil)
	unsigned.Header.Set("Signature-Input", `sig1=("@method");created=1`)
	if _, err := ParseMessage(unsigned); err == nil {
		t.Error("read a signature with no keyid and no value")
	}
}

func TestContentDigest(t *testing.T) {
	body := []byte(`{"hello": "world"}`)
	if err := checkContentDigest(ContentDigest(body), body); err != nil {
		t.Error(err)
	}
	// RFC 9530's own example.
	if err := checkContentDigest("sha-256=:X48E9qOokqqrvdts8nOJRJN3OWDUoyWxBf7kbu9DBPE=:", body); err != nil {
		t.Errorf("RFC 9530: %v", err)
	}
	if err := checkContentDigest("md5=:"+base64.StdEncoding.EncodeToString([]byte("x"))+":", body); err == nil {
		t.Error("accepted MD5 alone")
	}
}
