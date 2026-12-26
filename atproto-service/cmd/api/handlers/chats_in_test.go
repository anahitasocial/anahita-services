package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"anahita-libs/servicecalls"
	"atproto/bsky"
	"atproto/data/repositories"
)

// Holden and Drummer are on Bluesky; Ana, here, connected her account.
const (
	holdenDID  = "did:plc:hhhhhhhhhhhhhhhhhhhhhhhh"
	drummerDID = "did:plc:dddddddddddddddddddddddd"
	naomiID    = 8
	naomiDID   = "did:plc:nnnnnnnnnnnnnnnnnnnnnnnn"
)

// fakeChatReader is Bluesky's chat, as the accounts here read it.
type fakeChatReader struct {
	access func() string
	// The log, in order, and where it is now when asked with no cursor.
	log    []bsky.LogEntry
	convos []bsky.Convo
	// Each chat's messages, the newest first, as Bluesky gives them.
	messages map[string][]bsky.ChatMessage
	members  map[string][]bsky.ChatMember
	// The app password does not allow messages.
	noMessages bool
	asked      int
	// What was written: each message sent, and each thing done, as
	// "accept convo", "read convo m2".
	sent []bsky.ChatMessage
	done []string
	// Why Bluesky refuses what is sent, by its name; "" takes it.
	refuse string
	// Those who take no messages from the account.
	closed map[string]bool
}

func (f *fakeChatReader) check(token string) error {
	f.asked++
	if f.noMessages {
		return bsky.ErrNoMessages
	}
	if token != f.access() {
		return bsky.ErrExpired
	}
	return nil
}

func (f *fakeChatReader) ChatLog(_ context.Context, _, token, cursor string) ([]bsky.LogEntry, string, error) {
	if err := f.check(token); err != nil {
		return nil, "", err
	}
	if cursor == "" {
		return nil, fmt.Sprintf("rev%03d", len(f.log)), nil
	}
	var after []bsky.LogEntry
	for _, entry := range f.log {
		if entry.Rev > cursor {
			after = append(after, entry)
		}
	}
	next := cursor
	if len(after) > 0 {
		next = after[len(after)-1].Rev
	}
	return after, next, nil
}

func (f *fakeChatReader) Convos(_ context.Context, _, token, cursor string, _ int) ([]bsky.Convo, string, error) {
	if err := f.check(token); err != nil {
		return nil, "", err
	}
	return f.convos, "", nil
}

func (f *fakeChatReader) Convo(_ context.Context, _, token, convoID string) (*bsky.Convo, error) {
	if err := f.check(token); err != nil {
		return nil, err
	}
	for i := range f.convos {
		if f.convos[i].ID == convoID {
			return &f.convos[i], nil
		}
	}
	return nil, &bsky.Refused{Status: 400, Name: bsky.ChatInvalidConvo}
}

func (f *fakeChatReader) ConvoMembers(_ context.Context, _, token, convoID, _ string) ([]bsky.ChatMember, string, error) {
	if err := f.check(token); err != nil {
		return nil, "", err
	}
	return f.members[convoID], "", nil
}

func (f *fakeChatReader) ChatMessages(_ context.Context, _, token, convoID, _ string, limit int) ([]bsky.ChatMessage, string, error) {
	if err := f.check(token); err != nil {
		return nil, "", err
	}
	messages := f.messages[convoID]
	if len(messages) > limit {
		messages = messages[:limit]
	}
	return messages, "", nil
}

func (f *fakeChatReader) SendChat(_ context.Context, _, token, convoID, text, replyTo string) (*bsky.ChatMessage, error) {
	if err := f.check(token); err != nil {
		return nil, err
	}
	if f.refuse != "" {
		return nil, &bsky.Refused{Status: 400, Name: f.refuse}
	}
	m := bsky.ChatMessage{Type: bsky.ChatMessageView, ID: fmt.Sprintf("sent%d", len(f.sent)+1), Text: text}
	if replyTo != "" {
		m.ReplyTo = &struct {
			Type string `json:"$type"`
			ID   string `json:"id"`
		}{ID: replyTo}
	}
	f.sent = append(f.sent, m)
	f.done = append(f.done, "send "+convoID)
	return &m, nil
}

func (f *fakeChatReader) did(token string, what ...string) error {
	if err := f.check(token); err != nil {
		return err
	}
	f.done = append(f.done, strings.TrimSpace(strings.Join(what, " ")))
	return nil
}

func (f *fakeChatReader) ConvoAvailable(_ context.Context, _, token, did string) (bool, *bsky.Convo, error) {
	if err := f.check(token); err != nil {
		return false, nil, err
	}
	if f.closed[did] {
		return false, nil, nil
	}
	for i := range f.convos {
		if !f.convos[i].IsGroup() && len(f.convos[i].Members) == 2 &&
			(f.convos[i].Members[0].DID == did || f.convos[i].Members[1].DID == did) {
			return true, &f.convos[i], nil
		}
	}
	return true, nil, nil
}

func (f *fakeChatReader) ConvoFor(_ context.Context, _, token, did string) (*bsky.Convo, error) {
	if err := f.check(token); err != nil {
		return nil, err
	}
	convo := bsky.Convo{ID: "convo-" + did[len(did)-4:], Status: "accepted",
		Members: []bsky.ChatMember{member(anaDID, "ana.example.org", "Ana"), member(did, "", "")}}
	f.convos = append(f.convos, convo)
	f.done = append(f.done, "begin "+convo.ID)
	return &convo, nil
}

func (f *fakeChatReader) DeleteChatForSelf(_ context.Context, _, token, convoID, messageID string) error {
	return f.did(token, "remove", convoID, messageID)
}
func (f *fakeChatReader) AcceptConvo(_ context.Context, _, token, convoID string) error {
	return f.did(token, "accept", convoID)
}
func (f *fakeChatReader) LeaveConvo(_ context.Context, _, token, convoID string) error {
	return f.did(token, "leave", convoID)
}
func (f *fakeChatReader) ReadConvo(_ context.Context, _, token, convoID, messageID string) error {
	return f.did(token, "read", convoID, messageID)
}
func (f *fakeChatReader) AddReaction(_ context.Context, _, token, convoID, messageID, emoji string) error {
	return f.did(token, "react", convoID, messageID, emoji)
}
func (f *fakeChatReader) RemoveReaction(_ context.Context, _, token, convoID, messageID, emoji string) error {
	return f.did(token, "unreact", convoID, messageID, emoji)
}

// fakeMessageCalls is message-service.
type fakeMessageCalls struct {
	added    []servicecalls.BlueskyMessage
	states   []servicecalls.BlueskyChatState
	removals []servicecalls.BlueskyRemoval
	// Reactions added, and taken back.
	reacted   []servicecalls.RemoteReaction
	unreacted []servicecalls.RemoteReaction
	chats     map[int64]bool
	// Authors whose messages are refused, as by the reader's choice.
	refuse map[int64]bool
}

func (f *fakeMessageCalls) AddBlueskyMessage(_ context.Context, host string, m servicecalls.BlueskyMessage) (servicecalls.ReceivedMessage, error) {
	if host != "message-service" {
		return servicecalls.ReceivedMessage{}, fmt.Errorf("asked %q", host)
	}
	if f.refuse[m.AuthorID] {
		return servicecalls.ReceivedMessage{}, servicecalls.ErrRefused
	}
	if m.ChatID > 0 && !f.chats[m.ChatID] {
		return servicecalls.ReceivedMessage{}, servicecalls.ErrNotFound
	}
	f.added = append(f.added, m)
	chatID := m.ChatID
	if chatID == 0 {
		chatID = int64(100 + len(f.chats))
		f.chats[chatID] = true
	}
	return servicecalls.ReceivedMessage{ID: int64(1000 + len(f.added)), ChatID: chatID}, nil
}

func (f *fakeMessageCalls) EditBlueskyChatState(_ context.Context, _ string, state servicecalls.BlueskyChatState) error {
	f.states = append(f.states, state)
	return nil
}

func (f *fakeMessageCalls) AddRemoteReaction(_ context.Context, _ string, r servicecalls.RemoteReaction) error {
	f.reacted = append(f.reacted, r)
	return nil
}

func (f *fakeMessageCalls) DeleteRemoteReaction(_ context.Context, _ string, r servicecalls.RemoteReaction) error {
	f.unreacted = append(f.unreacted, r)
	return nil
}

func (f *fakeMessageCalls) AddBlueskyRemoval(_ context.Context, _ string, removal servicecalls.BlueskyRemoval) error {
	f.removals = append(f.removals, removal)
	return nil
}

// fakeChats keeps what the chats table would.
type fakeChats struct {
	chats    map[string]int64
	messages map[string]int64
	logs     map[int64]*repositories.ChatLog
	next     map[int64]time.Time
}

func newFakeChats() *fakeChats {
	return &fakeChats{chats: map[string]int64{}, messages: map[string]int64{},
		logs: map[int64]*repositories.ChatLog{}, next: map[int64]time.Time{}}
}

func (f *fakeChats) ChatOf(convoID string) (int64, error) { return f.chats[convoID], nil }
func (f *fakeChats) ConvoOf(chatID int64) (string, error) {
	for convo, id := range f.chats {
		if id == chatID {
			return convo, nil
		}
	}
	return "", nil
}
func (f *fakeChats) AddChat(chatID int64, convoID string) error {
	if _, ok := f.chats[convoID]; !ok {
		f.chats[convoID] = chatID
	}
	return nil
}
func (f *fakeChats) DeleteChat(convoID string) error { delete(f.chats, convoID); return nil }
func (f *fakeChats) Claim(convoID, bskyID string) (bool, error) {
	if _, ok := f.messages[convoID+"/"+bskyID]; ok {
		return false, nil
	}
	f.messages[convoID+"/"+bskyID] = 0
	return true, nil
}
func (f *fakeChats) Unclaim(convoID, bskyID string) error {
	if f.messages[convoID+"/"+bskyID] == 0 {
		delete(f.messages, convoID+"/"+bskyID)
	}
	return nil
}
func (f *fakeChats) EditClaim(convoID, bskyID string, messageID int64) error {
	f.messages[convoID+"/"+bskyID] = messageID
	return nil
}
func (f *fakeChats) MessageOf(convoID, bskyID string) (int64, error) {
	return f.messages[convoID+"/"+bskyID], nil
}
func (f *fakeChats) BlueskyIDOf(messageID int64) (string, error) {
	if messageID <= 0 {
		return "", nil
	}
	for key, id := range f.messages {
		if id == messageID {
			return key[strings.Index(key, "/")+1:], nil
		}
	}
	return "", nil
}
func (f *fakeChats) Log(personID int64) (*repositories.ChatLog, error) {
	if f.logs[personID] == nil {
		f.logs[personID] = &repositories.ChatLog{PersonID: personID}
	}
	c := *f.logs[personID]
	return &c, nil
}
func (f *fakeChats) Lease(personID int64, now, next time.Time) (bool, error) {
	if f.next[personID].After(now) {
		return false, nil
	}
	f.next[personID] = next
	return true, nil
}
func (f *fakeChats) EditLog(personID int64, cursor string, imported bool) error {
	f.logs[personID].Cursor, f.logs[personID].Imported = cursor, imported
	return nil
}
func (f *fakeChats) EditLooked(personID int64, at time.Time) error {
	f.logs[personID].LookedAt = &at
	if f.next[personID].After(at) {
		f.next[personID] = at
	}
	return nil
}
func (f *fakeChats) DeleteLog(personID int64) error { delete(f.logs, personID); return nil }

type chatting struct {
	*writing
	reader *fakeChatReader
	calls  *fakeMessageCalls
	chats  *fakeChats
	clock  time.Time
}

func member(did, handle, name string) bsky.ChatMember {
	return bsky.ChatMember{DID: did, Handle: handle, DisplayName: name}
}

func written(id, from, text, sentAt string) bsky.ChatMessage {
	m := bsky.ChatMessage{Type: bsky.ChatMessageView, ID: id, Text: text, SentAt: sentAt}
	m.Sender.DID = from
	return m
}

// chattingWorld is Ana here, her Bluesky account connected with messages
// allowed, in a chat of two with Holden on Bluesky.
func chattingWorld(t *testing.T) *chatting {
	w, _ := writingWorld(t)
	w.connect()
	w.accounts.kept[anaID].Messages = true
	c := &chatting{writing: w, calls: &fakeMessageCalls{chats: map[int64]bool{}, refuse: map[int64]bool{}},
		chats: newFakeChats(), clock: time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)}
	c.reader = &fakeChatReader{access: func() string { return w.writer.access }, messages: map[string][]bsky.ChatMessage{},
		members: map[string][]bsky.ChatMember{}}
	c.reader.convos = []bsky.Convo{{ID: "convo-holden", Status: "accepted",
		Members: []bsky.ChatMember{member(anaDID, "ana.example.org", "Ana"), member(holdenDID, "holden.example.org", "James Holden")}}}
	c.reader.messages["convo-holden"] = []bsky.ChatMessage{
		written("m2", anaDID, "Ready when you are.", "2026-12-20T09:05:00Z"),
		written("m1", holdenDID, "Is the Rocinante ready?", "2026-12-20T09:00:00Z"),
	}
	w.h.Chats, w.h.Chat, w.h.MessageCalls, w.h.MessagesHost = c.chats, c.reader, c.calls, "message-service"
	w.h.Now = func() time.Time { return c.clock }
	return c
}

func (c *chatting) round() {
	c.t.Helper()
	c.h.CheckChats()
}

// THE RULE THIS GUARDS: an account connected with messages allowed has
// its chats brought in the first time with their recent past, the oldest
// first, as read already and as written then; whoever is in one on
// Bluesky is somebody of another server here, the reader herself; and the
// chat is kept as Bluesky's, so that what follows goes into it. Where the
// log was then is where it is read from next.
func TestAChatsRecentPastComesInOnce(t *testing.T) {
	c := chattingWorld(t)
	c.round()

	if len(c.calls.added) != 2 {
		t.Fatalf("%d messages sent, want 2", len(c.calls.added))
	}
	first, second := c.calls.added[0], c.calls.added[1]
	holden := c.keptByDID(holdenDID)
	if first.Text != "Is the Rocinante ready?" || first.AuthorID != holden || !first.History || first.ChatID != 0 ||
		first.Group || first.Requested || first.Reader != anaID {
		t.Errorf("the first: %+v", first)
	}
	if !first.SentAt.Equal(time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("written at %v", first.SentAt)
	}
	if fmt.Sprint(first.People) != fmt.Sprint([]int64{anaID, holden}) {
		t.Errorf("its people: %v", first.People)
	}
	if second.AuthorID != anaID || second.ChatID != 100 {
		t.Errorf("the second, Ana's own, into the chat: %+v", second)
	}
	if c.chats.chats["convo-holden"] != 100 || c.chats.messages["convo-holden/m2"] != 1002 {
		t.Errorf("kept: %v %v", c.chats.chats, c.chats.messages)
	}
	if log := c.chats.logs[anaID]; !log.Imported || log.Cursor != "rev000" {
		t.Errorf("the log: %+v", log)
	}

	// Due again only after a while: nothing is read before.
	asked := c.reader.asked
	c.round()
	if c.reader.asked != asked {
		t.Error("read again before it was due")
	}
	// Ten minutes on, nothing new, nothing sent twice.
	c.clock = c.clock.Add(11 * time.Minute)
	c.round()
	if len(c.calls.added) != 2 {
		t.Errorf("%d sent after nothing new", len(c.calls.added))
	}
}

// THE RULE THIS GUARDS: what changes on Bluesky, in whichever app, comes
// in from the account's log: a new message into its chat, answering the
// one it answers, its links whole and a post it shares by its address; a
// delete, which is for the account alone, as a removal from the reader's
// view; an accept and a leave as the reader's place in the chat; a
// reaction, anybody's, added or taken back. The log
// is read from where it was left, and each thing once.
func TestWhatChangesOnBlueskyComesInFromTheLog(t *testing.T) {
	c := chattingWorld(t)
	c.round()

	reply := written("m3", holdenDID, "Look at example.com/flight-p...", "2026-12-26T11:00:00Z")
	reply.Facets = []bsky.Facet{linkFacet(8, 31, "https://example.com/flight-plan")}
	reply.ReplyTo = &struct {
		Type string `json:"$type"`
		ID   string `json:"id"`
	}{ID: "m2"}
	shared := written("m4", holdenDID, "", "2026-12-26T11:01:00Z")
	if err := json.Unmarshal([]byte(`{"$type":"app.bsky.embed.record#view","record":{"uri":"at://`+holdenDID+`/app.bsky.feed.post/3kpost"}}`), &shared.Embed); err != nil {
		t.Fatal(err)
	}
	c.reader.log = []bsky.LogEntry{
		{Type: bsky.LogCreateMessage, Rev: "rev001", ConvoID: "convo-holden", Message: &reply},
		{Type: bsky.LogCreateMessage, Rev: "rev002", ConvoID: "convo-holden", Message: &shared},
		{Type: bsky.LogDeleteMessage, Rev: "rev003", ConvoID: "convo-holden", Message: &bsky.ChatMessage{ID: "m1"}},
		{Type: bsky.LogLeaveConvo, Rev: "rev004", ConvoID: "convo-holden"},
		{Type: bsky.LogMemberJoin, Rev: "rev005", ConvoID: "convo-holden"},
		{Type: bsky.LogAddReaction, Rev: "rev006", ConvoID: "convo-holden", Message: &bsky.ChatMessage{ID: "m2"},
			Reaction: holdenReacts("🚀")},
		{Type: bsky.LogRemoveReaction, Rev: "rev007", ConvoID: "convo-holden", Message: &bsky.ChatMessage{ID: "m2"},
			Reaction: holdenReacts("🚀")},
	}
	c.clock = c.clock.Add(11 * time.Minute)
	c.round()

	if len(c.calls.added) != 4 {
		t.Fatalf("%d sent, want 4", len(c.calls.added))
	}
	answer, post := c.calls.added[2], c.calls.added[3]
	if answer.Text != "Look at https://example.com/flight-plan" || answer.ChatID != 100 || answer.ReplyTo != 1002 || answer.History {
		t.Errorf("the answer: %+v", answer)
	}
	if post.Text != "https://bsky.app/profile/"+holdenDID+"/post/3kpost" {
		t.Errorf("the shared post: %q", post.Text)
	}
	if len(c.calls.removals) != 1 || c.calls.removals[0] != (servicecalls.BlueskyRemoval{MessageID: 1001, PersonID: anaID}) {
		t.Errorf("removals: %+v", c.calls.removals)
	}
	if len(c.calls.states) != 1 || c.calls.states[0] != (servicecalls.BlueskyChatState{ChatID: 100, PersonID: anaID, State: "left"}) {
		t.Errorf("states: %+v", c.calls.states)
	}
	holden := c.calls.added[2].AuthorID
	if len(c.calls.reacted) != 1 || c.calls.reacted[0] != (servicecalls.RemoteReaction{MessageID: 1002, PersonID: holden, Emoji: "🚀"}) {
		t.Errorf("reactions: %+v", c.calls.reacted)
	}
	if len(c.calls.unreacted) != 1 || c.calls.unreacted[0] != (servicecalls.RemoteReaction{MessageID: 1002, PersonID: holden, Emoji: "🚀"}) {
		t.Errorf("taken back: %+v", c.calls.unreacted)
	}
	if c.chats.logs[anaID].Cursor != "rev007" {
		t.Errorf("the log left at %q", c.chats.logs[anaID].Cursor)
	}

	// Read again: nothing twice.
	c.clock = c.clock.Add(11 * time.Minute)
	c.round()
	if len(c.calls.added) != 4 || len(c.calls.removals) != 1 {
		t.Errorf("sent again: %d, %d", len(c.calls.added), len(c.calls.removals))
	}
}

// holdenReacts is Holden's reaction, as Bluesky's log tells it.
func holdenReacts(emoji string) *bsky.ChatReaction {
	r := &bsky.ChatReaction{Value: emoji}
	r.Sender.DID = holdenDID
	return r
}

func linkFacet(start, end int, uri string) bsky.Facet {
	var f bsky.Facet
	f.Index.ByteStart, f.Index.ByteEnd = start, end
	f.Features = append(f.Features, struct {
		Type string `json:"$type"`
		URI  string `json:"uri"`
		DID  string `json:"did"`
		Tag  string `json:"tag"`
	}{Type: "app.bsky.richtext.facet#link", URI: uri})
	return f
}

// THE RULE THIS GUARDS: a group on Bluesky comes in with all its people,
// read page by page, its name, and as a request while the account has not
// accepted it; and a chat whose chat here is gone, everybody here having
// left it, begins again with its next message.
func TestAGroupComesWhole(t *testing.T) {
	c := chattingWorld(t)
	group := bsky.Convo{ID: "convo-crew", Status: "request",
		Members: []bsky.ChatMember{member(anaDID, "ana.example.org", "Ana")}}
	group.Kind = &struct {
		Type string `json:"$type"`
		Name string `json:"name"`
	}{Type: "chat.bsky.convo.defs#groupConvo", Name: "Rocinante crew"}
	c.reader.convos = []bsky.Convo{group}
	c.reader.members["convo-crew"] = []bsky.ChatMember{member(anaDID, "ana.example.org", "Ana"),
		member(holdenDID, "holden.example.org", "James Holden"), member(drummerDID, "drummer.example.org", "Camina Drummer")}
	c.reader.messages["convo-crew"] = []bsky.ChatMessage{written("g1", drummerDID, "All hands", "2026-12-20T09:00:00Z")}
	c.round()

	if len(c.calls.added) != 1 {
		t.Fatalf("%d sent", len(c.calls.added))
	}
	got := c.calls.added[0]
	if !got.Group || got.Name != "Rocinante crew" || !got.Requested || len(got.People) != 3 {
		t.Errorf("the group: %+v", got)
	}

	// Everybody here left it: its chat is gone, and the next message
	// begins a new one.
	delete(c.calls.chats, c.chats.chats["convo-crew"])
	next := written("g2", holdenDID, "Back aboard", "2026-12-26T11:00:00Z")
	c.reader.log = []bsky.LogEntry{{Type: bsky.LogCreateMessage, Rev: "rev001", ConvoID: "convo-crew", Message: &next}}
	c.clock = c.clock.Add(11 * time.Minute)
	c.round()
	if len(c.calls.added) != 2 || c.calls.added[1].ChatID != 0 || len(c.calls.added[1].People) != 3 {
		t.Fatalf("begun again: %+v", c.calls.added)
	}
	if again := c.chats.chats["convo-crew"]; again == 0 || !c.calls.chats[again] {
		t.Errorf("kept as %d, which message-service does not have", again)
	}
}

// THE RULE THIS GUARDS: two people here in one chat on Bluesky do not
// bring its messages twice; a message the reader takes nothing of is not
// asked again; and an app password that no longer allows messages stops
// the reading, and is kept so.
func TestNothingTwiceAndNothingWithoutLeave(t *testing.T) {
	c := chattingWorld(t)
	c.accounts.kept[naomiID] = &repositories.Account{PersonID: naomiID, DID: naomiDID, PDS: anaPDS,
		Refresh: "enc(refresh)", Messages: true}
	// Her own short token: the stand-in for Bluesky has only one pair.
	c.h.remember(naomiID, c.writer.access)
	c.reader.convos[0].Members = append(c.reader.convos[0].Members, member(naomiDID, "naomi.example.org", "Naomi"))
	c.round()
	if len(c.calls.added) != 2 {
		t.Errorf("%d sent for two readers of one chat, want 2", len(c.calls.added))
	}

	c.calls.refuse[c.keptByDID(holdenDID)] = true
	later := written("m9", holdenDID, "Hello?", "2026-12-26T11:00:00Z")
	c.reader.log = []bsky.LogEntry{{Type: bsky.LogCreateMessage, Rev: "rev001", ConvoID: "convo-holden", Message: &later}}
	c.clock = c.clock.Add(11 * time.Minute)
	c.round()
	if _, claimed := c.chats.messages["convo-holden/m9"]; !claimed {
		t.Error("a message not taken is asked again")
	}

	c.reader.noMessages = true
	c.clock = c.clock.Add(11 * time.Minute)
	c.round()
	if c.accounts.kept[anaID].Messages {
		t.Error("the account still allows messages")
	}
}

// THE RULE THIS GUARDS: somebody with Messages open here has their chats
// read at once and every few seconds; otherwise every ten minutes.
func TestLookingReadsSooner(t *testing.T) {
	c := chattingWorld(t)
	c.round()
	if !c.chats.next[anaID].Equal(c.clock.Add(chatsSeldom)) {
		t.Errorf("next at %v", c.chats.next[anaID])
	}
	if err := c.chats.EditLooked(anaID, c.clock); err != nil {
		t.Fatal(err)
	}
	c.clock = c.clock.Add(time.Second)
	asked := c.reader.asked
	c.round()
	if c.reader.asked == asked || !c.chats.next[anaID].Equal(c.clock.Add(chatsOften)) {
		t.Errorf("looking: asked %d → %d, next %v", asked, c.reader.asked, c.chats.next[anaID])
	}
}

// THE RULE THIS GUARDS: a link Bluesky's app shows cut short is kept
// whole, and one shown whole is left as it is.
func TestLinksAreKeptWhole(t *testing.T) {
	text := "See example.com/a-long-pa... and https://example.org/b"
	got := wholeLinks(text, []bsky.Facet{
		linkFacet(4, 28, "https://example.com/a-long-path"),
		linkFacet(33, 54, "https://example.org/b"),
	})
	if got != "See https://example.com/a-long-path and https://example.org/b" {
		t.Errorf("got %q", got)
	}
	if got := wholeLinks("plain", nil); got != "plain" {
		t.Errorf("got %q", got)
	}
	if !strings.Contains(chatText(&bsky.ChatMessage{Type: bsky.ChatMessageView, ID: "x", Text: " hi "}), "hi") {
		t.Error("words lost")
	}
}

// keptByDID is the node somebody on Bluesky is kept as here, or 0.
func (c *chatting) keptByDID(did string) int64 {
	if known := c.actors.kept[did]; known != nil {
		return known.NodeID
	}
	return 0
}
