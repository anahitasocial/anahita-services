package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"activitypub/data/repositories"

	"anahita-libs/event"
	"anahita-libs/servicecalls"
)

// fakeChatMessages is activitypub-service's own table of messages and
// chats, in memory.
type fakeChatMessages struct {
	uris     map[int64]string
	chats    map[int64]int64
	sentTo   map[int64]*repositories.SentTo
	contexts map[int64]string
	// Reactions' ids, by message and person (messages_reactions_test.go).
	reacted map[[2]int64]fakeReaction
}

func newFakeChatMessages() *fakeChatMessages {
	return &fakeChatMessages{uris: map[int64]string{}, chats: map[int64]int64{},
		sentTo: map[int64]*repositories.SentTo{}, contexts: map[int64]string{}, reacted: map[[2]int64]fakeReaction{}}
}

func (f *fakeChatMessages) Add(messageID, chatID int64, uri string, sentTo *repositories.SentTo) error {
	if _, ok := f.uris[messageID]; !ok {
		f.uris[messageID], f.chats[messageID], f.sentTo[messageID] = uri, chatID, sentTo
	}
	return nil
}
func (f *fakeChatMessages) ByURI(uri string) (int64, int64, error) {
	for id, each := range f.uris {
		if each == uri {
			return id, f.chats[id], nil
		}
	}
	return 0, 0, nil
}
func (f *fakeChatMessages) URI(messageID int64) (string, error) { return f.uris[messageID], nil }
func (f *fakeChatMessages) SentTo(messageID int64) (*repositories.SentTo, error) {
	return f.sentTo[messageID], nil
}
func (f *fakeChatMessages) Delete(messageID int64) error {
	delete(f.uris, messageID)
	delete(f.chats, messageID)
	delete(f.sentTo, messageID)
	return nil
}
func (f *fakeChatMessages) AddChat(chatID int64, context string) error {
	if _, ok := f.contexts[chatID]; !ok {
		f.contexts[chatID] = context
	}
	return nil
}
func (f *fakeChatMessages) ChatContext(chatID int64) (string, error) { return f.contexts[chatID], nil }
func (f *fakeChatMessages) ChatByContext(context string) (int64, error) {
	for id, each := range f.contexts {
		if each == context {
			return id, nil
		}
	}
	return 0, nil
}

// fakeMessageCalls is message-service: every message from elsewhere is
// taken, in chat 40, unless the chat it names is one its author is not
// in; and it has the messages written here to send.
type fakeMessageCalls struct {
	outgoing map[int64]servicecalls.OutgoingMessage
	added    []servicecalls.RemoteMessage
	deleted  [][2]int64
	notIn    int64
	// Each person's reaction, by message (messages_reactions_test.go).
	reacted map[[2]int64]string
	// The photos of messages sent from here, by token
	// (messages_photos_test.go).
	photos map[string][]byte
	// The voice notes of messages sent from here, by token.
	voiceNotes map[string][]byte
}

func (f *fakeMessageCalls) OutgoingMessage(_ context.Context, _ string, id int64) (servicecalls.OutgoingMessage, error) {
	m, ok := f.outgoing[id]
	if !ok {
		return m, servicecalls.ErrNotFound
	}
	return m, nil
}
func (f *fakeMessageCalls) AddRemoteMessage(_ context.Context, _ string, m servicecalls.RemoteMessage) (servicecalls.ReceivedMessage, error) {
	if m.ChatID != 0 && m.ChatID == f.notIn {
		return servicecalls.ReceivedMessage{}, servicecalls.ErrNotFound
	}
	f.added = append(f.added, m)
	return servicecalls.ReceivedMessage{ID: int64(900 + len(f.added)), ChatID: 40}, nil
}
func (f *fakeMessageCalls) DeleteRemoteMessage(_ context.Context, _ string, id, author int64) error {
	f.deleted = append(f.deleted, [2]int64{id, author})
	return nil
}
func (f *fakeMessageCalls) MessagePhoto(_ context.Context, _, token string) ([]byte, string, error) {
	photo, ok := f.photos[token]
	if !ok {
		return nil, "", servicecalls.ErrNotFound
	}
	return photo, "image/jpeg", nil
}
func (f *fakeMessageCalls) MessageVoiceNote(_ context.Context, _, token string) ([]byte, string, error) {
	sound, ok := f.voiceNotes[token]
	if !ok {
		return nil, "", servicecalls.ErrNotFound
	}
	return sound, "audio/mp4", nil
}

type messagesWorld struct {
	*inboxWorld
	messages *fakeChatMessages
	calls    *fakeMessageCalls
}

func newMessagesWorld() *messagesWorld {
	w := &messagesWorld{inboxWorld: newInboxWorld(), messages: newFakeChatMessages(),
		calls: &fakeMessageCalls{outgoing: map[int64]servicecalls.OutgoingMessage{}, reacted: map[[2]int64]string{}}}
	w.h.ChatMessages, w.h.MessageCalls, w.h.MessagesHost = w.messages, w.calls, "message-service"
	return w
}

const (
	aliceThread   = "tag:mastodon.example,2026-12-26:objectId=1:objectType=Conversation"
	aliceMessage1 = "https://mastodon.example/users/alice/statuses/1"
)

// aliceWrites is a Create of a note from Alice, to whom and how it says.
func aliceWrites(kind, id, to, cc, inReplyTo, content string) string {
	reply := ""
	if inReplyTo != "" {
		reply = `"inReplyTo":"` + inReplyTo + `",`
	}
	return `{"@context":"https://www.w3.org/ns/activitystreams","id":"` + id + `/activity","type":"` + kind +
		`","actor":"` + aliceID + `","object":{"id":"` + id + `","type":"Note","attributedTo":"` + aliceID +
		`","to":[` + to + `],"cc":[` + cc + `],` + reply + `"conversation":"` + aliceThread +
		`","tag":[{"type":"Mention","href":"` + anaActor + `","name":"@ana@example.org"}],"content":` +
		quoted(content) + `}}`
}

func quoted(s string) string {
	out, _ := json.Marshal(s)
	return string(out)
}

const toAna = `"` + anaActor + `"`

const helloAna = `<p><span class="h-card"><a href="https://example.org/@ana" class="u-url mention">@<span>ana</span></a></span> Hello, Ana.<br>Beans today?</p>`

func (w *messagesWorld) alice() int64 {
	kept, _ := w.actors.ReadByURI(aliceID)
	if kept == nil {
		return 0
	}
	return kept.NodeID
}

// THE RULE THIS GUARDS: a note to people alone is a message, handed to
// message-service as plain text without the names in front of it, never
// kept as a post; and an answer to it is in its chat.
func TestANoteToPeopleAloneIsAMessage(t *testing.T) {
	w := newMessagesWorld()

	if rec := w.fromAlice(aliceWrites("Create", aliceMessage1, toAna, "", "", helloAna)); rec.Code >= 300 {
		t.Fatalf("%d", rec.Code)
	}
	if len(w.calls.added) != 1 {
		t.Fatalf("added %+v", w.calls.added)
	}
	got := w.calls.added[0]
	if got.AuthorID == 0 || got.AuthorID != w.alice() || len(got.People) != 1 || got.People[0] != anaID ||
		got.ChatID != 0 || got.Text != "Hello, Ana.\nBeans today?" || got.Limited {
		t.Errorf("added %+v", got)
	}
	if id, chat, _ := w.messages.ByURI(aliceMessage1); id != 901 || chat != 40 || w.messages.contexts[40] != aliceThread {
		t.Errorf("kept %d in %d, chat known by %q", id, chat, w.messages.contexts[40])
	}
	if w.keptAt(aliceMessage1) != nil {
		t.Error("kept as a post too")
	}

	// Again, as the bus or her server may send it: taken once.
	w.fromAlice(aliceWrites("Create", aliceMessage1, toAna, "", "", helloAna))
	// Changed: stays as it first came.
	w.fromAlice(aliceWrites("Update", aliceMessage1, toAna, "", "", "<p>Changed</p>"))
	if len(w.calls.added) != 1 {
		t.Fatalf("added %d", len(w.calls.added))
	}

	// Her next, answering her first: in its chat, answering it.
	w.fromAlice(aliceWrites("Create", "https://mastodon.example/users/alice/statuses/2", toAna, "", aliceMessage1, "<p>Or peas</p>"))
	if len(w.calls.added) != 2 || w.calls.added[1].ChatID != 40 || w.calls.added[1].ReplyTo != 901 {
		t.Errorf("added %+v", w.calls.added)
	}
}

// A chat its author is no longer in is not where it goes: it goes by its
// people, as a new message.
func TestAMessageInAChatItsAuthorLeftGoesByItsPeople(t *testing.T) {
	w := newMessagesWorld()
	w.fromAlice(aliceWrites("Create", aliceMessage1, toAna, "", "", helloAna))
	w.calls.notIn = 40
	w.fromAlice(aliceWrites("Create", "https://mastodon.example/users/alice/statuses/2", toAna, "", "", "<p>Still there?</p>"))
	if len(w.calls.added) != 2 || w.calls.added[1].ChatID != 0 {
		t.Errorf("added %+v", w.calls.added)
	}
}

// A post for followers, or for everybody, is no message; nor is a note
// that names nobody here, and a limited server's begins as a request.
func TestOnlyANoteToPeopleIsAMessage(t *testing.T) {
	w := newMessagesWorld()
	followers := `"https://mastodon.example/users/alice/followers"`
	w.fromAlice(aliceWrites("Create", "https://mastodon.example/users/alice/statuses/3", toAna, followers, "", "<p>Hi</p>"))
	w.fromAlice(aliceWrites("Create", "https://mastodon.example/users/alice/statuses/4", `"https://www.w3.org/ns/activitystreams#Public"`, toAna, "", "<p>Hi</p>"))
	w.fromAlice(aliceWrites("Create", "https://mastodon.example/users/alice/statuses/5", `"https://other.example/users/bob"`, "", "", "<p>Hi</p>"))
	if len(w.calls.added) != 0 {
		t.Fatalf("added %+v", w.calls.added)
	}

	w.blocks.limited = map[string]string{"mastodon.example": ""}
	w.fromAlice(aliceWrites("Create", aliceMessage1, toAna, "", "", helloAna))
	if len(w.calls.added) != 1 || !w.calls.added[0].Limited {
		t.Errorf("added %+v", w.calls.added)
	}
}

// Her Delete of it takes it out, in her name.
func TestAMessageTakenBackElsewhereIsTakenOut(t *testing.T) {
	w := newMessagesWorld()
	w.fromAlice(aliceWrites("Create", aliceMessage1, toAna, "", "", helloAna))
	rec := w.fromAlice(`{"id":"https://mastodon.example/users/alice/statuses/1#delete","type":"Delete","actor":"` + aliceID +
		`","object":{"id":"` + aliceMessage1 + `","type":"Tombstone"}}`)
	if rec.Code >= 300 {
		t.Fatalf("%d", rec.Code)
	}
	if len(w.calls.deleted) != 1 || w.calls.deleted[0] != [2]int64{901, w.alice()} {
		t.Errorf("deleted %+v", w.calls.deleted)
	}
	if id, _, _ := w.messages.ByURI(aliceMessage1); id != 0 {
		t.Error("still kept")
	}
}

// THE RULE THIS GUARDS: a message written here goes to the people of its
// chat elsewhere alone, as a private mention Mastodon files as direct:
// to them, nobody in cc, a Mention for each, in its thread and its
// conversation; once; and its deletion goes where it went.
func TestAMessageWrittenHereGoesToItsPeopleElsewhereAlone(t *testing.T) {
	w := newMessagesWorld()
	w.fromAlice(aliceWrites("Create", aliceMessage1, toAna, "", "", helloAna))
	w.queue.sent = nil
	w.calls.outgoing[77] = servicecalls.OutgoingMessage{
		ID: 77, ChatID: 40, AuthorID: anaID, People: []int64{w.alice()}, Previous: 901,
		Text: "Peas <b>and</b> beans\nhttps://example.org/notes/1",
	}

	sent := &event.EventPayload{Name: event.EventChatSent, SubjectID: anaID, ObjectID: 40, TargetID: 77}
	if err := w.h.HandleEvent(sent); err != nil {
		t.Fatal(err)
	}
	_ = w.h.HandleEvent(sent)
	if len(w.queue.sent) != 1 {
		t.Fatalf("sent %d", len(w.queue.sent))
	}
	create := w.queue.sent[0]
	if create.target != "https://mastodon.example/inbox" || create.actorID != anaID || create.payload["type"] != "Create" {
		t.Fatalf("sent %+v", create)
	}
	note := create.payload["object"].(map[string]any)
	to, _ := json.Marshal(note["to"])
	cc, _ := json.Marshal(note["cc"])
	tag, _ := json.Marshal(note["tag"])
	if string(to) != `["`+aliceID+`"]` || string(cc) != `[]` ||
		!strings.Contains(string(tag), `{"href":"`+aliceID+`","name":"@alice@mastodon.example","type":"Mention"}`) {
		t.Errorf("to %s cc %s tag %s", to, cc, tag)
	}
	if note["inReplyTo"] != aliceMessage1 || note["conversation"] != aliceThread || note["context"] != aliceThread {
		t.Errorf("thread %v %v %v", note["inReplyTo"], note["conversation"], note["context"])
	}
	if note["content"] != `<p>Peas &lt;b&gt;and&lt;/b&gt; beans<br><a href="https://example.org/notes/1">https://example.org/notes/1</a></p>` {
		t.Errorf("content %v", note["content"])
	}
	id, _ := note["id"].(string)
	if !strings.HasPrefix(id, "https://api.example.org/ap/messages/") || w.messages.uris[77] != id {
		t.Errorf("id %q, kept %q", id, w.messages.uris[77])
	}

	gone := &event.EventPayload{Name: event.EventChatMessageDeleted, SubjectID: anaID, ObjectID: 40, TargetID: 77}
	if err := w.h.HandleEvent(gone); err != nil {
		t.Fatal(err)
	}
	if len(w.queue.sent) != 2 {
		t.Fatalf("sent %d", len(w.queue.sent))
	}
	deletion := w.queue.sent[1]
	object, _ := deletion.payload["object"].(map[string]any)
	if deletion.target != "https://mastodon.example/inbox" || deletion.payload["type"] != "Delete" || object["id"] != id {
		t.Errorf("sent %+v", deletion)
	}
	if w.messages.uris[77] != "" {
		t.Error("still kept")
	}
}

// A chat begun here is known by an address of its own, the same for each
// of its messages.
func TestAChatBegunHereHasItsOwnConversation(t *testing.T) {
	w := newMessagesWorld()
	w.fromAlice(follow())
	w.queue.sent = nil
	for _, id := range []int64{81, 82} {
		w.calls.outgoing[id] = servicecalls.OutgoingMessage{ID: id, ChatID: 50, AuthorID: anaID, People: []int64{w.alice()}, Text: "Hi"}
		_ = w.h.HandleEvent(&event.EventPayload{Name: event.EventChatSent, SubjectID: anaID, ObjectID: 50, TargetID: id})
	}
	if len(w.queue.sent) != 2 {
		t.Fatalf("sent %d", len(w.queue.sent))
	}
	first := w.queue.sent[0].payload["object"].(map[string]any)
	second := w.queue.sent[1].payload["object"].(map[string]any)
	if c, _ := first["conversation"].(string); !strings.HasPrefix(c, "https://api.example.org/ap/chats/") || second["conversation"] != c {
		t.Errorf("conversations %v and %v", first["conversation"], second["conversation"])
	}
	if first["inReplyTo"] != nil {
		t.Errorf("the first answers %v", first["inReplyTo"])
	}
}

// message-service asks which people here have the fediverse on.
func TestWhoHereIsOnTheFediverseForAChat(t *testing.T) {
	w := newMessagesWorld()
	rec := httptest.NewRecorder()
	w.h.InternalRoutes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, servicecalls.FederatingPath+"?people=7,999", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"people":[7]}` {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
	w.accounts.enabled[anaID] = false
	rec = httptest.NewRecorder()
	w.h.InternalRoutes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, servicecalls.FederatingPath+"?people=7", nil))
	if strings.TrimSpace(rec.Body.String()) != `{"people":[]}` {
		t.Errorf("%s", rec.Body.String())
	}
}
