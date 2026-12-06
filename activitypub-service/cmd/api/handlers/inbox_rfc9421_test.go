package handlers

import (
	"bytes"
	"crypto"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"activitypub/httpsig"
	"activitypub/keys"

	"anahita-libs/data/entities"

	"github.com/labstack/echo/v4"
)

// signedAs posts to the inbox signed with RFC 9421 (roadmap row 196).
func (w *inboxWorld) signedAs(body, keyID string, key crypto.Signer, change func(*http.Request)) *httptest.ResponseRecorder {
	out, _ := http.NewRequest(http.MethodPost, "https://api.example.org/inbox", strings.NewReader(body))
	if err := httpsig.SignMessage(out, []byte(body), keyID, key, time.Now()); err != nil {
		panic(err)
	}
	in := httptest.NewRequest(http.MethodPost, "/inbox", bytes.NewReader([]byte(body)))
	in.Host = "api.example.org"
	in.Header = out.Header.Clone()
	if change != nil {
		change(in)
	}
	rec := httptest.NewRecorder()
	_ = w.h.Inbox(echo.New().NewContext(in, rec))
	answers.Handler(w.h.Inbox, rec)
	return rec
}

// THE RULE THIS GUARDS: a request signed with RFC 9421 is believed as one
// signed with draft-cavage is, with her RSA key or with the ML-DSA-44 key
// she publishes as a Multikey, and refused as it would be.
func TestAFollowSignedWithRFC9421IsAccepted(t *testing.T) {
	private, _ := keys.ParsePrivate(remoteKey.PrivatePEM)

	for name, signer := range map[string]struct {
		keyID string
		key   crypto.Signer
	}{
		"RSA":       {aliceID + "#main-key", private},
		"ML-DSA-44": {aliceID + "#ml-dsa-44-key", remoteMLDSA},
	} {
		w := newInboxWorld()
		if rec := w.signedAs(follow(), signer.keyID, signer.key, nil); rec.Code != http.StatusAccepted {
			t.Fatalf("%s: %d", name, rec.Code)
		}
		if len(w.edges.log) != 1 {
			t.Errorf("%s: edges %v", name, w.edges.log)
		}
		// Once she is kept, her RSA key is the kept one; her ML-DSA-44 key
		// is read afresh.
		w.relations.relation = &entities.ActorRelation{IsLeading: true}
		if rec := w.signedAs(follow(), signer.keyID, signer.key, nil); rec.Code != http.StatusAccepted {
			t.Errorf("%s, again: %d", name, rec.Code)
		}
	}

	refused := map[string]func(w *inboxWorld) *httptest.ResponseRecorder{
		"a key she does not have": func(w *inboxWorld) *httptest.ResponseRecorder {
			return w.signedAs(follow(), aliceID+"#ed25519-key", remoteMLDSA, nil)
		},
		"her key, another body": func(w *inboxWorld) *httptest.ResponseRecorder {
			return w.signedAs(follow(), aliceID+"#ml-dsa-44-key", remoteMLDSA, func(r *http.Request) {
				r.Body = httptest.NewRequest("POST", "/", strings.NewReader(undo())).Body
			})
		},
		"sent to another server": func(w *inboxWorld) *httptest.ResponseRecorder {
			return w.signedAs(follow(), aliceID+"#ml-dsa-44-key", remoteMLDSA, func(r *http.Request) { r.Host = "other.example" })
		},
	}
	for name, send := range refused {
		w := newInboxWorld()
		if rec := send(w); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, rec.Code)
		}
		if len(w.edges.log) != 0 {
			t.Errorf("%s: followed anyway", name)
		}
	}
}
