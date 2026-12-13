package services

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
)

// A file anybody may see gets one address for the hour: signed as at the
// hour's start, so that a browser keeps the picture between pages.

type recordingPresigner struct {
	signedAt time.Time
	query    url.Values
}

func (p *recordingPresigner) PresignHTTP(
	_ context.Context, _ aws.Credentials, r *http.Request,
	_ string, _ string, _ string, signingTime time.Time,
	_ ...func(*v4.SignerOptions),
) (string, http.Header, error) {
	p.signedAt = signingTime
	p.query = r.URL.Query()
	return r.URL.String(), nil, nil
}

func signAt(t *testing.T, creds aws.Credentials, at time.Time) *recordingPresigner {
	t.Helper()
	inner := &recordingPresigner{}
	r, _ := http.NewRequest(http.MethodGet, "https://store.example/bucket/a.jpg?X-Amz-Expires=7200", nil)
	_, _, err := windowPresigner{inner: inner, window: publicWindow}.PresignHTTP(
		context.Background(), creds, r, "", "s3", "ca-central-1", at)
	if err != nil {
		t.Fatal(err)
	}
	return inner
}

func TestPublicAddressIsTheSameForTheHour(t *testing.T) {
	keys := aws.Credentials{AccessKeyID: "k", SecretAccessKey: "s"}
	hour := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)

	early := signAt(t, keys, hour.Add(2*time.Minute))
	late := signAt(t, keys, hour.Add(58*time.Minute))

	if !early.signedAt.Equal(hour) || !late.signedAt.Equal(hour) {
		t.Fatalf("signed at %v and %v, want both at %v", early.signedAt, late.signedAt, hour)
	}
	if late.query.Get("X-Amz-Expires") != "7200" {
		t.Fatalf("expires %q, want 7200", late.query.Get("X-Amz-Expires"))
	}

	next := signAt(t, keys, hour.Add(61*time.Minute))
	if !next.signedAt.Equal(hour.Add(time.Hour)) {
		t.Fatalf("the next hour signed at %v", next.signedAt)
	}
}

func TestPublicAddressLastsNoLongerThanItsKeys(t *testing.T) {
	hour := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	now := hour.Add(30 * time.Minute)
	keys := aws.Credentials{AccessKeyID: "k", SecretAccessKey: "s", CanExpire: true, Expires: now.Add(40 * time.Minute)}

	got := signAt(t, keys, now)

	if !got.signedAt.Equal(hour) {
		t.Fatalf("signed at %v, want the hour's start (%v), the same address while the keys last", got.signedAt, hour)
	}
	if got.query.Get("X-Amz-Expires") != "4200" {
		t.Fatalf("expires %q, want 4200: from the hour's start to when the keys run out", got.query.Get("X-Amz-Expires"))
	}
	if again := signAt(t, keys, now.Add(10*time.Minute)); !again.signedAt.Equal(hour) || again.query.Get("X-Amz-Expires") != "4200" {
		t.Fatalf("ten minutes later signed at %v for %s", again.signedAt, again.query.Get("X-Amz-Expires"))
	}

	// Keys that outlast the address change nothing.
	lasting := aws.Credentials{AccessKeyID: "k", SecretAccessKey: "s", CanExpire: true, Expires: now.Add(6 * time.Hour)}
	got = signAt(t, lasting, now)
	if !got.signedAt.Equal(hour) || got.query.Get("X-Amz-Expires") != "7200" {
		t.Fatalf("signed at %v for %s", got.signedAt, got.query.Get("X-Amz-Expires"))
	}
}
