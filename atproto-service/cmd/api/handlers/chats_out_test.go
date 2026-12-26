package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"anahita-libs/servicecalls"
	"atproto/bsky"
)

// sending is Ana's chat with Holden brought in (chat 100; m1, his, is
// message 1001 here), and a message of hers written here, 2001, in answer
// to his.
func sending(t *testing.T) (*chatting, servicecalls.BlueskySend) {
	c := chattingWorld(t)
	c.round()
	if c.chats.chats["convo-holden"] != 100 {
		t.Fatalf("the chat was not brought in: %v", c.chats.chats)
	}
	return c, servicecalls.BlueskySend{MessageID: 2001, ChatID: 100, AuthorID: anaID,
		Text: "On my way. https://example.org/plan", ReplyTo: 1001}
}

// THE RULE THIS GUARDS: a message written here in a chat on Bluesky goes
// there as its author's own account, in answer to the message it answers;
// and when the account's log tells of it, as it does of everything, it is
// known as the message it was here, and never brought back as a second.
func TestAMessageWrittenHereGoesToBlueskyOnce(t *testing.T) {
	c, message := sending(t)
	refused, err := c.h.sendChat(context.Background(), message)
	if err != nil || refused != "" {
		t.Fatalf("refused %q, %v", refused, err)
	}
	if len(c.reader.sent) != 1 {
		t.Fatalf("%d sent", len(c.reader.sent))
	}
	sent := c.reader.sent[0]
	if sent.Text != message.Text || sent.ReplyTo == nil || sent.ReplyTo.ID != "m1" {
		t.Errorf("sent %+v", sent)
	}
	if c.chats.messages["convo-holden/"+sent.ID] != 2001 {
		t.Errorf("kept: %v", c.chats.messages)
	}

	// The log, read again, tells of it.
	echo := written(sent.ID, anaDID, sent.Text, "2026-12-26T12:00:00Z")
	c.reader.log = append(c.reader.log, bsky.LogEntry{Type: bsky.LogCreateMessage, Rev: "rev001",
		ConvoID: "convo-holden", Message: &echo})
	added := len(c.calls.added)
	c.clock = c.clock.Add(11 * time.Minute)
	c.round()
	if len(c.calls.added) != added {
		t.Errorf("brought back: %+v", c.calls.added[added:])
	}
}

// THE RULE THIS GUARDS: nothing goes, and the author is told why, when
// their account does not allow messages, when Bluesky refuses it (a
// block, the other's choice), or when it is longer than Bluesky takes;
// and nothing is kept as sent.
func TestAMessageBlueskyWillNotTakeIsSaidSo(t *testing.T) {
	c, message := sending(t)
	c.accounts.kept[anaID].Messages = false
	if refused, err := c.h.sendChat(context.Background(), message); err != nil || refused != servicecalls.BlueskyNoAccount {
		t.Errorf("without messages: %q, %v", refused, err)
	}
	c.accounts.kept[anaID].Messages = true

	c.reader.refuse = bsky.ChatMessagesDisabled
	if refused, err := c.h.sendChat(context.Background(), message); err != nil || refused != servicecalls.BlueskyRefused {
		t.Errorf("refused by Bluesky: %q, %v", refused, err)
	}
	c.reader.refuse = ""

	message.Text = strings.Repeat("a", bsky.ChatMaxGraphemes+1)
	if refused, err := c.h.sendChat(context.Background(), message); err != nil || refused != servicecalls.BlueskyTooLong {
		t.Errorf("too long: %q, %v", refused, err)
	}

	// A password that stopped allowing messages is found out by sending.
	message.Text = "Still there?"
	c.reader.noMessages = true
	if refused, err := c.h.sendChat(context.Background(), message); err != nil || refused != servicecalls.BlueskyNoAccount {
		t.Errorf("a password without messages: %q, %v", refused, err)
	}
	if c.accounts.kept[anaID].Messages {
		t.Error("the account still counts as allowing messages")
	}

	if len(c.reader.sent) != 0 {
		t.Errorf("sent: %+v", c.reader.sent)
	}
	for key, id := range c.chats.messages {
		if id == 2001 {
			t.Errorf("kept as sent: %s", key)
		}
	}
}

// THE RULE THIS GUARDS: message-service's call answers 200 with why a
// message was not sent, and 502 when Bluesky could not be reached.
func TestTheSendCallSaysWhy(t *testing.T) {
	c, message := sending(t)
	c.accounts.kept[anaID].Messages = false
	body, _ := json.Marshal(message)
	w := httptest.NewRecorder()
	c.h.internalSend(w, httptest.NewRequest(http.MethodPost, servicecalls.BlueskySendsPath, bytes.NewReader(body)))
	var sent servicecalls.BlueskySent
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &sent) != nil || sent.Refused != servicecalls.BlueskyNoAccount {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
}

// THE RULE THIS GUARDS: accepting, leaving, reading, removing a message
// and reacting to one here are done on Bluesky too, a reaction replaced
// taken back there first, as the person's account, each by
// the message Bluesky knows; a message Bluesky does not have is not
// removed there, and somebody whose account does not allow messages does
// nothing there.
func TestWhatIsDoneHereIsDoneOnBluesky(t *testing.T) {
	c, _ := sending(t)
	ctx := context.Background()
	for _, action := range []servicecalls.BlueskyChatAction{
		{ChatID: 100, PersonID: anaID, Action: servicecalls.BlueskyAccept},
		{ChatID: 100, PersonID: anaID, Action: servicecalls.BlueskyRead, MessageID: 1002},
		{ChatID: 100, PersonID: anaID, Action: servicecalls.BlueskyRemove, MessageID: 1001},
		{ChatID: 100, PersonID: anaID, Action: servicecalls.BlueskyRemove, MessageID: 9999},
		{ChatID: 100, PersonID: anaID, Action: servicecalls.BlueskyReact, MessageID: 1001, Emoji: "👍"},
		{ChatID: 100, PersonID: anaID, Action: servicecalls.BlueskyReact, MessageID: 1001, Emoji: "❤️", Previous: "👍"},
		{ChatID: 100, PersonID: anaID, Action: servicecalls.BlueskyReact, MessageID: 1001, Previous: "❤️"},
		{ChatID: 100, PersonID: anaID, Action: servicecalls.BlueskyReact, MessageID: 9999, Emoji: "👍"},
		{ChatID: 100, PersonID: anaID, Action: servicecalls.BlueskyLeave},
		{ChatID: 404, PersonID: anaID, Action: servicecalls.BlueskyLeave},
	} {
		if err := c.h.chatAction(ctx, action); err != nil {
			t.Errorf("%+v: %v", action, err)
		}
	}
	want := "[accept convo-holden read convo-holden m2 remove convo-holden m1 react convo-holden m1 👍 " +
		"unreact convo-holden m1 👍 react convo-holden m1 ❤️ unreact convo-holden m1 ❤️ leave convo-holden]"
	if got := fmt.Sprint(c.reader.done); got != want {
		t.Errorf("done %s, want %s", got, want)
	}

	c.accounts.kept[anaID].Messages = false
	if err := c.h.chatAction(ctx, servicecalls.BlueskyChatAction{ChatID: 100, PersonID: anaID, Action: servicecalls.BlueskyAccept}); err != nil {
		t.Fatal(err)
	}
	if len(c.reader.done) != 8 {
		t.Errorf("done without messages: %v", c.reader.done)
	}
}

// THE RULE THIS GUARDS: whether somebody on Bluesky may be written to is
// Bluesky's to say, as the account of the person here; a chat with them
// begun here is their chat of two there, the one there is already, kept
// as its chat here, or one begun, which is kept as the chat here that its
// first message is written in once that message is there.
func TestAChatBegunHereIsTheirChatOnBluesky(t *testing.T) {
	c, _ := sending(t)
	ctx := context.Background()
	holden := c.keptByDID(holdenDID)
	drummer, err := c.h.chatPerson(ctx, drummerDID, map[string]bsky.ChatMember{
		drummerDID: member(drummerDID, "drummer.example.org", "Camina Drummer")})
	if err != nil || drummer == 0 {
		t.Fatalf("Drummer kept as %d: %v", drummer, err)
	}

	// Asked only: nothing is begun.
	if convo, err := c.h.convoWith(ctx, servicecalls.BlueskyConvoAsked{PersonID: anaID, WithID: drummer}); err != nil || convo != (servicecalls.BlueskyConvo{}) {
		t.Errorf("may: %+v, %v", convo, err)
	}
	// The chat there is already.
	if convo, err := c.h.convoWith(ctx, servicecalls.BlueskyConvoAsked{PersonID: anaID, WithID: holden, Begin: true}); err != nil ||
		convo.ConvoID != "convo-holden" || convo.ChatID != 100 {
		t.Errorf("with Holden: %+v, %v", convo, err)
	}
	// One begun, and kept once its first message is there.
	convo, err := c.h.convoWith(ctx, servicecalls.BlueskyConvoAsked{PersonID: anaID, WithID: drummer, Begin: true})
	if err != nil || convo.ConvoID == "" || convo.ChatID != 0 {
		t.Fatalf("with Drummer: %+v, %v", convo, err)
	}
	if c.chats.chats[convo.ConvoID] != 0 {
		t.Error("kept before its first message")
	}
	refused, err := c.h.sendChat(ctx, servicecalls.BlueskySend{MessageID: 3001, ChatID: 300, ConvoID: convo.ConvoID,
		AuthorID: anaID, Text: "Free to talk?"})
	if err != nil || refused != "" {
		t.Fatalf("first message: %q, %v", refused, err)
	}
	if c.chats.chats[convo.ConvoID] != 300 {
		t.Errorf("kept as %d", c.chats.chats[convo.ConvoID])
	}

	// Somebody who takes no messages from her; and her own account
	// without messages.
	c.reader.closed = map[string]bool{drummerDID: true}
	if convo, err := c.h.convoWith(ctx, servicecalls.BlueskyConvoAsked{PersonID: anaID, WithID: drummer, Begin: true}); err != nil ||
		convo.Refused != servicecalls.BlueskyRefused {
		t.Errorf("closed: %+v, %v", convo, err)
	}
	c.accounts.kept[anaID].Messages = false
	if convo, err := c.h.convoWith(ctx, servicecalls.BlueskyConvoAsked{PersonID: anaID, WithID: holden}); err != nil ||
		convo.Refused != servicecalls.BlueskyNoAccount {
		t.Errorf("no account: %+v, %v", convo, err)
	}
}
