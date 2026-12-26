package handlers

import (
	"context"
	"testing"

	"activitypub/data/repositories"

	"anahita-libs/event"
	"anahita-libs/servicecalls"
)

// The fake table keeps reactions' ids too.
type fakeReaction struct {
	uri    string
	sentTo *repositories.SentTo
}

func (f *fakeChatMessages) reactions() map[[2]int64]fakeReaction { return f.reacted }
func (f *fakeChatMessages) AddReaction(messageID, personID int64, uri string, sentTo *repositories.SentTo) error {
	f.reactions()[[2]int64{messageID, personID}] = fakeReaction{uri: uri, sentTo: sentTo}
	return nil
}
func (f *fakeChatMessages) Reaction(messageID, personID int64) (string, *repositories.SentTo, error) {
	r := f.reactions()[[2]int64{messageID, personID}]
	return r.uri, r.sentTo, nil
}
func (f *fakeChatMessages) ReactionByURI(uri string) (int64, int64, error) {
	for key, r := range f.reactions() {
		if r.uri == uri {
			return key[0], key[1], nil
		}
	}
	return 0, 0, nil
}
func (f *fakeChatMessages) DeleteReaction(messageID, personID int64) error {
	delete(f.reactions(), [2]int64{messageID, personID})
	return nil
}

// message-service's reactions: each person's, by message.
func (f *fakeMessageCalls) reactions() map[[2]int64]string { return f.reacted }
func (f *fakeMessageCalls) OutgoingReaction(_ context.Context, _ string, messageID, personID int64) (servicecalls.OutgoingReaction, error) {
	m, ok := f.outgoing[messageID]
	if !ok {
		// A message from elsewhere: Alice's, in chat 40.
		m = servicecalls.OutgoingMessage{ID: messageID, ChatID: 40, AuthorID: 0}
	}
	people := []int64{}
	for _, p := range append(m.People, m.AuthorID) {
		if p != personID && p != 0 {
			people = append(people, p)
		}
	}
	return servicecalls.OutgoingReaction{MessageID: messageID, ChatID: m.ChatID, PersonID: personID,
		Emoji: f.reactions()[[2]int64{messageID, personID}], People: people}, nil
}
func (f *fakeMessageCalls) AddRemoteReaction(_ context.Context, _ string, r servicecalls.RemoteReaction) error {
	emoji := r.Emoji
	if emoji == "" {
		emoji = "❤️"
	}
	f.reactions()[[2]int64{r.MessageID, r.PersonID}] = emoji
	return nil
}
func (f *fakeMessageCalls) DeleteRemoteReaction(_ context.Context, _ string, r servicecalls.RemoteReaction) error {
	delete(f.reactions(), [2]int64{r.MessageID, r.PersonID})
	return nil
}

// THE RULE THIS GUARDS: a reaction to a message from elsewhere goes back
// to its people there alone as a Like of it, the emoji as its content;
// changed, the one before is taken back first; taken back, an Undo goes
// where the Like went. A favourite from Mastodon, a plain Like, is a ❤️
// reaction here, never a like of a post, and its Undo takes it back.
func TestReactionsToMessagesGoBothWays(t *testing.T) {
	w := newMessagesWorld()
	w.fromAlice(aliceWrites("Create", aliceMessage1, toAna, "", "", helloAna))
	alice := w.alice()
	w.calls.outgoing[901] = servicecalls.OutgoingMessage{ID: 901, ChatID: 40, AuthorID: alice, People: []int64{anaID}}
	w.queue.sent = nil

	reacted := &event.EventPayload{Name: event.EventChatReacted, SubjectID: anaID, ObjectID: 40, TargetID: 901}
	w.calls.reactions()[[2]int64{901, anaID}] = "🫘"
	if err := w.h.HandleEvent(reacted); err != nil {
		t.Fatal(err)
	}
	if len(w.queue.sent) != 1 {
		t.Fatalf("sent %d", len(w.queue.sent))
	}
	like := w.queue.sent[0]
	if like.target != "https://mastodon.example/inbox" || like.payload["type"] != "Like" ||
		like.payload["object"] != aliceMessage1 || like.payload["content"] != "🫘" || like.payload["_misskey_reaction"] != "🫘" {
		t.Fatalf("sent %+v", like.payload)
	}
	if to, _ := like.payload["to"].([]any); len(to) != 1 || to[0] != aliceID {
		t.Errorf("to %+v", like.payload["to"])
	}
	first, _ := like.payload["id"].(string)

	// Changed: the first taken back, then the new one.
	w.calls.reactions()[[2]int64{901, anaID}] = "❤️"
	w.queue.sent = nil
	_ = w.h.HandleEvent(reacted)
	if len(w.queue.sent) != 2 || w.queue.sent[0].payload["type"] != "Undo" || w.queue.sent[1].payload["content"] != "❤️" {
		t.Fatalf("sent %+v", w.queue.sent)
	}
	if undone, _ := w.queue.sent[0].payload["object"].(map[string]any); undone["id"] != first {
		t.Errorf("undid %+v", undone)
	}

	// Taken back: an Undo alone.
	delete(w.calls.reactions(), [2]int64{901, anaID})
	w.queue.sent = nil
	_ = w.h.HandleEvent(reacted)
	if len(w.queue.sent) != 1 || w.queue.sent[0].payload["type"] != "Undo" {
		t.Fatalf("sent %+v", w.queue.sent)
	}
	if uri, _, _ := w.messages.Reaction(901, anaID); uri != "" {
		t.Error("still kept")
	}

	// Alice favourites Ana's message: a ❤️ here, and no like.
	w.messages.uris[77], w.messages.chats[77] = "https://example.org/ap/messages/77", 40
	fav := `{"@context":"https://www.w3.org/ns/activitystreams","id":"https://mastodon.example/users/alice#likes/1","type":"Like","actor":"` +
		aliceID + `","object":"https://example.org/ap/messages/77"}`
	if rec := w.fromAlice(fav); rec.Code >= 300 {
		t.Fatalf("%d", rec.Code)
	}
	if got := w.calls.reactions()[[2]int64{77, alice}]; got != "❤️" {
		t.Errorf("kept %q", got)
	}
	undo := `{"@context":"https://www.w3.org/ns/activitystreams","id":"https://mastodon.example/users/alice#likes/1/undo","type":"Undo","actor":"` +
		aliceID + `","object":{"id":"https://mastodon.example/users/alice#likes/1","type":"Like","actor":"` + aliceID +
		`","object":"https://example.org/ap/messages/77"}}`
	if rec := w.fromAlice(undo); rec.Code >= 300 {
		t.Fatalf("%d", rec.Code)
	}
	if _, ok := w.calls.reactions()[[2]int64{77, alice}]; ok {
		t.Error("not taken back")
	}

	// An emoji reaction, as Misskey's kin send one.
	react := `{"@context":"https://www.w3.org/ns/activitystreams","id":"https://mastodon.example/users/alice#reacts/2","type":"EmojiReact","actor":"` +
		aliceID + `","object":"https://example.org/ap/messages/77","content":"🚀"}`
	w.fromAlice(react)
	if got := w.calls.reactions()[[2]int64{77, alice}]; got != "🚀" {
		t.Errorf("kept %q", got)
	}
}
