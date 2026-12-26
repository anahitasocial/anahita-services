package bsky

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeChat is an account's server passing chat on: it answers each
// method from `answers`, and keeps what it was asked.
type fakeChat struct {
	t       *testing.T
	server  *httptest.Server
	answers map[string]string
	status  map[string]int
	asked   []*http.Request
	bodies  map[string]string
}

func newFakeChat(t *testing.T) *fakeChat {
	f := &fakeChat{t: t, answers: map[string]string{}, status: map[string]int{}, bodies: map[string]string{}}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.asked = append(f.asked, r)
		method := strings.TrimPrefix(r.URL.Path, "/xrpc/")
		raw, _ := io.ReadAll(r.Body)
		f.bodies[method] = string(raw)
		if r.Header.Get("Atproto-Proxy") != ChatProxy {
			t.Errorf("%s was not passed on to Bluesky's chat: %q", method, r.Header.Get("Atproto-Proxy"))
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("%s was asked without the account's token", method)
		}
		if code := f.status[method]; code != 0 {
			w.WriteHeader(code)
		}
		_, _ = w.Write([]byte(f.answers[method]))
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeChat) client() (*Client, string) {
	return &Client{http: f.server.Client(), userAgent: "test"}, f.server.URL
}

func TestTheLogIsReadThroughTheAccountsServer(t *testing.T) {
	f := newFakeChat(t)
	f.answers["chat.bsky.convo.getLog"] = `{"cursor":"rev-9","logs":[
		{"$type":"chat.bsky.convo.defs#logCreateMessage","rev":"rev-8","convoId":"c1",
		 "message":{"$type":"chat.bsky.convo.defs#messageView","id":"m1","rev":"rev-8","text":"Is the Rocinante ready?",
		            "sender":{"did":"did:plc:holden"},"sentAt":"2026-12-26T09:00:00Z",
		            "replyTo":{"$type":"chat.bsky.convo.defs#messageView","id":"m0"}},
		 "relatedProfiles":[{"did":"did:plc:holden","handle":"holden.bsky.social","displayName":"James Holden"}]},
		{"$type":"chat.bsky.convo.defs#logDeleteMessage","rev":"rev-9","convoId":"c1",
		 "message":{"$type":"chat.bsky.convo.defs#deletedMessageView","id":"m0","sender":{"did":"did:plc:naomi"}}},
		{"$type":"chat.bsky.convo.defs#logMuteConvo","rev":"rev-9","convoId":"c1"}]}`
	c, pds := f.client()

	logs, cursor, err := c.ChatLog(context.Background(), pds, "tok", "rev-7")
	if err != nil {
		t.Fatal(err)
	}
	if cursor != "rev-9" || len(logs) != 3 {
		t.Fatalf("cursor %q, %d entries", cursor, len(logs))
	}
	if got := f.asked[0].URL.Query().Get("cursor"); got != "rev-7" {
		t.Errorf("asked from %q", got)
	}
	first := logs[0]
	if first.Type != LogCreateMessage || !first.Message.Written() || first.Message.Sender.DID != "did:plc:holden" ||
		first.Message.ReplyTo == nil || first.Message.ReplyTo.ID != "m0" || first.RelatedProfiles[0].Handle != "holden.bsky.social" {
		t.Errorf("the new message was read as %+v", first)
	}
	if logs[1].Type != LogDeleteMessage || logs[1].Message.Written() {
		t.Errorf("a deleted message is not a written one: %+v", logs[1].Message)
	}
}

func TestAnEmptyLogKeepsTheCursorItWasAskedFrom(t *testing.T) {
	f := newFakeChat(t)
	f.answers["chat.bsky.convo.getLog"] = `{"logs":[]}`
	c, pds := f.client()
	_, cursor, err := c.ChatLog(context.Background(), pds, "tok", "rev-3")
	if err != nil || cursor != "rev-3" {
		t.Errorf("cursor %q, %v", cursor, err)
	}
}

func TestAGroupIsToldFromAChatOfTwo(t *testing.T) {
	f := newFakeChat(t)
	f.answers["chat.bsky.convo.listConvos"] = `{"cursor":"next","convos":[
		{"id":"c1","rev":"1","status":"accepted","members":[{"did":"did:plc:naomi"},{"did":"did:plc:amos"}],
		 "kind":{"$type":"chat.bsky.convo.defs#directConvo"}},
		{"id":"c2","rev":"2","status":"request","members":[{"did":"did:plc:naomi"}],
		 "kind":{"$type":"chat.bsky.convo.defs#groupConvo","name":"Rocinante crew"}}]}`
	c, pds := f.client()
	convos, next, err := c.Convos(context.Background(), pds, "tok", "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if next != "next" || len(convos) != 2 {
		t.Fatalf("%d chats, next %q", len(convos), next)
	}
	if convos[0].IsGroup() || convos[0].Name() != "" || convos[0].Requested() {
		t.Errorf("a chat of two read as %+v", convos[0])
	}
	if !convos[1].IsGroup() || convos[1].Name() != "Rocinante crew" || !convos[1].Requested() {
		t.Errorf("a group asked into read as %+v", convos[1])
	}
}

func TestAMessageGoesAsTypedWithItsLinksMarked(t *testing.T) {
	f := newFakeChat(t)
	f.answers["chat.bsky.convo.sendMessage"] = `{"$type":"chat.bsky.convo.defs#messageView","id":"m9","rev":"r","text":"x","sender":{"did":"did:plc:naomi"}}`
	c, pds := f.client()
	sent, err := c.SendChat(context.Background(), pds, "tok", "c1", "See https://anahita.io/docs. *Not bold*", "m8")
	if err != nil {
		t.Fatal(err)
	}
	if sent.ID != "m9" {
		t.Errorf("sent as %q", sent.ID)
	}
	var body struct {
		ConvoID string `json:"convoId"`
		Message struct {
			Text    string            `json:"text"`
			ReplyTo map[string]string `json:"replyTo"`
			Facets  []OutFacet        `json:"facets"`
		} `json:"message"`
	}
	if err := json.Unmarshal([]byte(f.bodies["chat.bsky.convo.sendMessage"]), &body); err != nil {
		t.Fatal(err)
	}
	if body.ConvoID != "c1" || body.Message.Text != "See https://anahita.io/docs. *Not bold*" || body.Message.ReplyTo["messageId"] != "m8" {
		t.Errorf("sent %+v", body)
	}
	if len(body.Message.Facets) != 1 || body.Message.Facets[0].Features[0]["uri"] != "https://anahita.io/docs" {
		t.Fatalf("facets %+v", body.Message.Facets)
	}
	at := body.Message.Facets[0].Index
	if body.Message.Text[at.ByteStart:at.ByteEnd] != "https://anahita.io/docs" {
		t.Errorf("the link marks %q", body.Message.Text[at.ByteStart:at.ByteEnd])
	}
}

func TestAPasswordWithoutMessagesIsNotABrokenAccount(t *testing.T) {
	f := newFakeChat(t)
	f.status["chat.bsky.convo.getLog"] = http.StatusBadRequest
	f.answers["chat.bsky.convo.getLog"] = `{"error":"InvalidToken","message":"Bad token method"}`
	c, pds := f.client()
	_, _, err := c.ChatLog(context.Background(), pds, "tok", "")
	if !errors.Is(err, ErrNoMessages) || errors.Is(err, ErrDenied) {
		t.Errorf("answered %v", err)
	}
}

func TestBlueskysReasonForRefusingAChatIsKept(t *testing.T) {
	f := newFakeChat(t)
	f.status["chat.bsky.convo.getConvoForMembers"] = http.StatusBadRequest
	f.answers["chat.bsky.convo.getConvoForMembers"] = `{"error":"NotFollowedBySender","message":"recipient requires incoming messages to come from someone they follow"}`
	c, pds := f.client()
	_, err := c.ConvoFor(context.Background(), pds, "tok", "did:plc:drummer")
	if !RefusedAs(err, ChatNotFollowedBySender) || !errors.Is(err, ErrUnreadable) {
		t.Errorf("answered %v", err)
	}
	if got := f.asked[0].URL.Query()["members"]; len(got) != 1 || got[0] != "did:plc:drummer" {
		t.Errorf("asked for %v", got)
	}
}

func TestOnlyAddressesAreMarkedAsLinks(t *testing.T) {
	cases := map[string][]string{
		"no link here":                           nil,
		"(see https://social.example/@bobbie).":  {"https://social.example/@bobbie"},
		"two: http://a.example and https://b.ex": {"http://a.example", "https://b.ex"},
		"just https://":                          nil,
		"Café https://café.example/x!":           {"https://café.example/x"},
	}
	for text, want := range cases {
		facets := LinkFacets(text)
		if len(facets) != len(want) {
			t.Errorf("%q: %d links, want %d", text, len(facets), len(want))
			continue
		}
		for i, facet := range facets {
			if got := text[facet.Index.ByteStart:facet.Index.ByteEnd]; got != want[i] || facet.Features[0]["uri"] != want[i] {
				t.Errorf("%q: link %d is %q", text, i, got)
			}
		}
	}
}
