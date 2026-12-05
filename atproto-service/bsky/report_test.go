package bsky

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A report goes to the account's own server, signed in as the account,
// and names the moderation service it is for, as Bluesky's app does.
func TestAReportIsMadeThroughTheAccountsServer(t *testing.T) {
	var asked *http.Request
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"id":1}`))
	}))
	defer server.Close()
	client := &Client{http: server.Client(), userAgent: "test"}

	err := client.CreateReport(context.Background(), server.URL, "access", ModerationService, Report{
		ReasonType: "com.atproto.moderation.defs#reasonSpam",
		Reason:     "Three times today.",
		Subject:    PostSubject(&Ref{URI: "at://did:plc:amos/app.bsky.feed.post/3l3", CID: "bafy"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if asked.URL.Path != "/xrpc/com.atproto.moderation.createReport" ||
		asked.Header.Get("Authorization") != "Bearer access" ||
		asked.Header.Get("atproto-proxy") != ModerationService+"#atproto_labeler" {
		t.Errorf("asked %s %v", asked.URL.Path, asked.Header)
	}
	subject, _ := body["subject"].(map[string]any)
	if body["reasonType"] != "com.atproto.moderation.defs#reasonSpam" || subject["cid"] != "bafy" ||
		subject["$type"] != "com.atproto.repo.strongRef" {
		t.Errorf("sent %v", body)
	}
}
