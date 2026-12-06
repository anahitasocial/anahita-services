package fetch

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"activitypub/httpsig"
)

// A stand-in server that reads RFC 9421 alone, as a server may once
// draft-cavage is retired, and counts which form each request came in.
func rfc9421Only(t *testing.T, cavage, rfc9421 *int) *httptest.Server {
	return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !httpsig.HasMessageSignature(r) {
			*cavage++
			http.Error(w, "draft-cavage is not read here", http.StatusUnauthorized)
			return
		}
		*rfc9421++
		sig, err := httpsig.ParseMessage(r)
		if err == nil {
			err = httpsig.VerifyMessage(r, body, sig, &key.PublicKey, "https", time.Now())
		}
		if err != nil {
			t.Errorf("%s %s: %v", r.Method, r.URL.Path, err)
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/activity+json")
		_, _ = w.Write([]byte(`{"id":"x"}`))
	}))
}

// THE RULE THIS GUARDS (roadmap row 196): draft-cavage first, and RFC 9421
// after a 400 or 401; with ACTIVITYPUB_HTTP_SIGNATURES=rfc9421, RFC 9421
// alone.
func TestASecondKnockWithRFC9421(t *testing.T) {
	var cavage, rfc9421 int
	server := rfc9421Only(t, &cavage, &rfc9421)
	defer server.Close()
	client := newFrom(server.Client(), signer)

	if err := client.Post(context.Background(), server.URL+"/inbox", []byte(`{"type":"Follow"}`), signer); err != nil {
		t.Fatal(err)
	}
	var got struct{ ID string }
	if _, err := client.Object(context.Background(), server.URL+"/users/rose", &got); err != nil || got.ID != "x" {
		t.Fatalf("%+v %v", got, err)
	}
	if cavage != 2 || rfc9421 != 2 {
		t.Errorf("knocked with draft-cavage %d times, RFC 9421 %d", cavage, rfc9421)
	}

	cavage, rfc9421 = 0, 0
	if err := client.SignWith("rfc9421"); err != nil {
		t.Fatal(err)
	}
	if err := client.Post(context.Background(), server.URL+"/inbox", []byte(`{"type":"Follow"}`), signer); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Object(context.Background(), server.URL+"/users/rose", &got); err != nil {
		t.Fatal(err)
	}
	if cavage != 0 || rfc9421 != 2 {
		t.Errorf("RFC 9421 alone: draft-cavage %d, RFC 9421 %d", cavage, rfc9421)
	}

	if err := client.SignWith("hs2019"); err == nil {
		t.Error("took a way of signing that is not one")
	}
}

// A server that answers draft-cavage is asked once.
func TestOneKnockWhereDraftCavageIsRead(t *testing.T) {
	asked := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	client := newFrom(server.Client(), signer)
	if err := client.Post(context.Background(), server.URL+"/inbox", []byte(`{}`), signer); err != nil || asked != 1 {
		t.Errorf("asked %d times (%v)", asked, err)
	}
}
