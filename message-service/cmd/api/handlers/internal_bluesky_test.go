package handlers

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"anahita-libs/crypt"
	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"
	"anahita-libs/servicecalls"
	"message/constants"
	"message/data/entities"
	"message/data/repositories"
	"message/data/services"
	"message/seal"
)

// Naomi and Amos are here; Holden and Drummer are on Bluesky.
const (
	naomiHere   = 10
	amosHere    = 20
	holdenBsky  = 100
	drummerBsky = 200
)

// bskyChats keeps chats in memory, as much of them as the Bluesky calls
// touch.
type bskyChats struct {
	repositories.ChatsInterface
	chats    map[int64]*entities.Chat
	messages []*entities.Message
	read     map[[2]int64]int64
	removed  map[[2]int64]bool
	emptied  []int64
	// Reactions, by message and person.
	reactions map[[2]int64]*entities.Reaction
}

func newBskyChats() *bskyChats {
	return &bskyChats{chats: map[int64]*entities.Chat{}, read: map[[2]int64]int64{}, removed: map[[2]int64]bool{},
		reactions: map[[2]int64]*entities.Reaction{}}
}

func (s *bskyChats) Add(_ context.Context, c *entities.Chat, first func(int64) (*entities.Message, error)) (int64, int64, error) {
	c.ID = int64(len(s.chats) + 1)
	for _, f := range c.Followers {
		f.ChatID = c.ID
	}
	s.chats[c.ID] = c
	m, err := first(c.ID)
	if err != nil {
		return 0, 0, err
	}
	m.ChatID = c.ID
	id, err := s.AddMessage(context.Background(), m)
	return c.ID, id, err
}

func (s *bskyChats) Read(_ context.Context, id int64) (*entities.Chat, error) {
	c, ok := s.chats[id]
	if !ok {
		return nil, sql.ErrNoRows
	}
	return c, nil
}

func (s *bskyChats) AddMessage(_ context.Context, m *entities.Message) (int64, error) {
	m.ID = int64(len(s.messages) + 1)
	s.messages = append(s.messages, m)
	return m.ID, nil
}

func (s *bskyChats) Message(_ context.Context, id int64) (*entities.Message, error) {
	for _, m := range s.messages {
		if m.ID == id {
			return m, nil
		}
	}
	return nil, sql.ErrNoRows
}

func (s *bskyChats) Put(_ context.Context, chatID, personID int64, state string, remote bool) error {
	c := s.chats[chatID]
	if f := c.Follower(personID); f != nil {
		f.State, f.Remote = state, remote
		return nil
	}
	c.Followers = append(c.Followers, &entities.Follower{ChatID: chatID, PersonID: personID, State: state, Remote: remote})
	return nil
}

func (s *bskyChats) EditState(_ context.Context, chatID, personID int64, state string) error {
	s.chats[chatID].Follower(personID).State = state
	return nil
}

func (s *bskyChats) MarkRead(_ context.Context, chatID, personID, messageID int64) error {
	s.read[[2]int64{chatID, personID}] = messageID
	return nil
}

func (s *bskyChats) UnreadChats(_ context.Context, personID int64) ([]*entities.Chat, error) {
	var list []*entities.Chat
	for _, c := range s.chats {
		f := c.Follower(personID)
		if f != nil && f.State == constants.StateAccepted && c.LastMessageID > s.read[[2]int64{c.ID, personID}] {
			list = append(list, c)
		}
	}
	return list, nil
}

func (s *bskyChats) DeleteIfEmpty(_ context.Context, chatID int64) (bool, error) {
	s.emptied = append(s.emptied, chatID)
	return false, nil
}

func (s *bskyChats) AddRemoval(_ context.Context, personID int64, m *entities.Message) error {
	s.removed[[2]int64{personID, m.ID}] = true
	return nil
}

// bskyChoices is each person's choice of who may message them.
type bskyChoices struct {
	repositories.SettingsInterface
	allow map[int64]string
}

func (c *bskyChoices) Allow(_ context.Context, id int64) (string, error) {
	if allow, ok := c.allow[id]; ok {
		return allow, nil
	}
	return constants.AllowFollowing, nil
}

// bskyPeople says who is here and who is on Bluesky.
type bskyPeople struct {
	libs_services.ActorsGRPCInterface
}

func (bskyPeople) BatchRead(req *libs_services.ActorGRPCBatchReadRequest, _ *an_entities.Viewer) ([]*an_entities.AnahitaNode, error) {
	nodes := []*an_entities.AnahitaNode{}
	for _, id := range req.IDs {
		node := &an_entities.AnahitaNode{ID: id, Type: "node.actor.person-service.person.v1"}
		if id >= holdenBsky {
			node.Type, node.URI = "node.actor.atproto-service.person.v1", "at://did:plc:someone"
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

// bskyGraph is who follows and who blocks whom.
type bskyGraph struct {
	follows map[[2]int64]bool
	blocks  map[[2]int64]bool
}

func (g bskyGraph) Browse([]int64, int64) (map[int64]*an_entities.ActorRelation, error) {
	return nil, nil
}

// Read is a's relation to b: a follows b, a blocks b.
func (g bskyGraph) Read(a, b int64) (*an_entities.ActorRelation, error) {
	return &an_entities.ActorRelation{IsFollowing: g.follows[[2]int64{a, b}], IsBlocking: g.blocks[[2]int64{a, b}]}, nil
}

type bskyTest struct {
	t        *testing.T
	h        *InternalHandler
	chats    *bskyChats
	settings *bskyChoices
	graph    bskyGraph
	keys     *seal.Keyring
}

func newBskyTest(t *testing.T) *bskyTest {
	server, _ := crypt.NewLocalCrypt("0123456789abcdef0123456789abcdef")
	b := &bskyTest{t: t, chats: newBskyChats(), settings: &bskyChoices{allow: map[int64]string{}},
		graph: bskyGraph{follows: map[[2]int64]bool{}, blocks: map[[2]int64]bool{}}, keys: seal.NewKeyring(server)}
	b.h = &InternalHandler{Env: &Env{Chats: b.chats, Settings: b.settings, Keys: b.keys,
		Srv: &services.Services{ActorsGRPC: bskyPeople{}, SocialgraphGRPC: b.graph}}}
	return b
}

func (b *bskyTest) post(path string, body any) *httptest.ResponseRecorder {
	b.t.Helper()
	raw, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	b.h.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw)))
	return rec
}

func (b *bskyTest) add(message servicecalls.BlueskyMessage) (servicecalls.ReceivedMessage, int) {
	b.t.Helper()
	rec := b.post(servicecalls.BlueskyMessagesPath, message)
	var received servicecalls.ReceivedMessage
	_ = json.Unmarshal(rec.Body.Bytes(), &received)
	return received, rec.Code
}

// text opens a message as it was sealed.
func (b *bskyTest) text(id int64) string {
	b.t.Helper()
	m, _ := b.chats.Message(context.Background(), id)
	key, err := b.keys.Key(b.chats.chats[m.ChatID])
	if err != nil {
		b.t.Fatal(err)
	}
	body, err := seal.Open(key, m)
	if err != nil {
		b.t.Fatal(err)
	}
	return body.Text
}

// THE RULE THIS GUARDS: a chat on Bluesky comes here as its own network,
// with its people on Bluesky in it as from elsewhere, and the person here
// whose account read it placed by their own choice: somebody they do not
// follow is a request, as on Anahita, whatever Bluesky let through. Its
// messages keep the time they were written there.
func TestAChatFromBlueskyIsPlacedByTheReadersOwnChoice(t *testing.T) {
	b := newBskyTest(t)
	sent := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	got, code := b.add(servicecalls.BlueskyMessage{
		Reader: naomiHere, People: []int64{naomiHere, holdenBsky}, AuthorID: holdenBsky,
		Text: "Is the Rocinante ready?", SentAt: sent,
	})
	if code != http.StatusOK || got.ChatID == 0 {
		t.Fatalf("answered %d", code)
	}
	c := b.chats.chats[got.ChatID]
	if c.Network != constants.NetworkATProto || !c.Direct || c.Name != "" {
		t.Errorf("the chat is %+v", c)
	}
	if f := c.Follower(naomiHere); f == nil || f.Remote || f.State != constants.StateRequest || f.Role != constants.RoleFollower {
		t.Errorf("Naomi is %+v", f)
	}
	if f := c.Follower(holdenBsky); f == nil || !f.Remote || f.State != constants.StateAccepted {
		t.Errorf("Holden is %+v", f)
	}
	if m, _ := b.chats.Message(context.Background(), got.ID); !m.CreatedAt.Equal(sent) || m.AuthorID != holdenBsky {
		t.Errorf("the message is %+v", m)
	}
	if b.text(got.ID) != "Is the Rocinante ready?" {
		t.Errorf("it says %q", b.text(got.ID))
	}
	if _, ok := b.chats.read[[2]int64{got.ChatID, naomiHere}]; ok {
		t.Error("a new message from Holden was marked read")
	}
}

// THE RULE THIS GUARDS: a chat Bluesky has as a request stays one here,
// even for somebody who lets anyone write to them; and whoever takes
// nothing from the author here, by their choice or a block, is not
// given the message at all.
func TestBlueskysRequestsAndAnahitasRefusalsBothHold(t *testing.T) {
	b := newBskyTest(t)
	b.settings.allow[naomiHere] = constants.AllowAnyone
	got, code := b.add(servicecalls.BlueskyMessage{Reader: naomiHere, People: []int64{holdenBsky}, AuthorID: holdenBsky,
		Text: "Hello", Requested: true})
	if code != http.StatusOK || b.chats.chats[got.ChatID].Follower(naomiHere).State != constants.StateRequest {
		t.Errorf("a request on Bluesky: %d", code)
	}

	b.settings.allow[amosHere] = constants.AllowNobody
	if _, code := b.add(servicecalls.BlueskyMessage{Reader: amosHere, People: []int64{drummerBsky}, AuthorID: drummerBsky,
		Text: "Hello"}); code != http.StatusForbidden {
		t.Errorf("Amos takes no messages: %d", code)
	}
	b.settings.allow[amosHere] = constants.AllowAnyone
	b.graph.blocks[[2]int64{amosHere, drummerBsky}] = true
	if _, code := b.add(servicecalls.BlueskyMessage{Reader: amosHere, People: []int64{drummerBsky}, AuthorID: drummerBsky,
		Text: "Hello"}); code != http.StatusForbidden {
		t.Errorf("Amos blocks Drummer: %d", code)
	}
	if len(b.chats.chats) != 1 {
		t.Errorf("%d chats were made", len(b.chats.chats))
	}
}

// THE RULE THIS GUARDS: what somebody here wrote in Bluesky's app is
// theirs here too, and read already; and a chat's past, brought in when
// its account was connected, is read already, nothing of it new.
func TestWhatTheReaderWroteThereAndAChatsPastAreReadAlready(t *testing.T) {
	b := newBskyTest(t)
	b.graph.follows[[2]int64{naomiHere, holdenBsky}] = true
	first, _ := b.add(servicecalls.BlueskyMessage{Reader: naomiHere, People: []int64{holdenBsky}, AuthorID: holdenBsky,
		Text: "Old news", History: true})
	if b.chats.read[[2]int64{first.ChatID, naomiHere}] != first.ID {
		t.Error("a message of the past is unread")
	}
	if b.chats.chats[first.ChatID].Follower(naomiHere).State != constants.StateAccepted {
		t.Error("Naomi follows Holden, and is in the chat")
	}
	mine, code := b.add(servicecalls.BlueskyMessage{ChatID: first.ChatID, Reader: naomiHere, AuthorID: naomiHere,
		Text: "Written on Bluesky", ReplyTo: first.ID})
	if code != http.StatusOK || mine.ChatID != first.ChatID {
		t.Fatalf("answered %d", code)
	}
	if m, _ := b.chats.Message(context.Background(), mine.ID); m.AuthorID != naomiHere {
		t.Errorf("written by %d", m.AuthorID)
	}
	if b.chats.read[[2]int64{first.ChatID, naomiHere}] != mine.ID {
		t.Error("what Naomi wrote is unread to her")
	}
}

// THE RULE THIS GUARDS: a group on Bluesky is shown whole, more than ten
// in it if so; somebody else here in it comes in when their own account
// reads it, and somebody on Bluesky who joins is put in it as they write.
func TestAGroupOnBlueskyTakesInWhoeverWritesInIt(t *testing.T) {
	b := newBskyTest(t)
	b.settings.allow[naomiHere] = constants.AllowAnyone
	people := []int64{naomiHere, holdenBsky}
	for id := int64(300); id < 312; id++ {
		people = append(people, id)
	}
	got, code := b.add(servicecalls.BlueskyMessage{Reader: naomiHere, People: people, AuthorID: holdenBsky,
		Text: "All hands", Group: true, Name: "Rocinante crew"})
	if code != http.StatusOK {
		t.Fatalf("answered %d", code)
	}
	c := b.chats.chats[got.ChatID]
	if c.Direct || c.Name != "Rocinante crew" || len(c.Followers) != 14 {
		t.Errorf("the group: direct %v, %q, %d in it", c.Direct, c.Name, len(c.Followers))
	}

	b.settings.allow[amosHere] = constants.AllowAnyone
	if _, code := b.add(servicecalls.BlueskyMessage{ChatID: got.ChatID, Reader: amosHere, AuthorID: drummerBsky,
		Text: "Joined"}); code != http.StatusOK {
		t.Fatalf("answered %d", code)
	}
	if f := c.Follower(amosHere); f == nil || f.Remote || f.State != constants.StateAccepted {
		t.Errorf("Amos is %+v", f)
	}
	if f := c.Follower(drummerBsky); f == nil || !f.Remote {
		t.Errorf("Drummer is %+v", f)
	}
}

// THE RULE THIS GUARDS: leaving on Bluesky is leaving here, and a chat
// nobody here is left in is deleted; accepting is only for a request;
// and a message deleted there, own or not, leaves that person's view
// alone, in a Bluesky chat only.
func TestLeavingAcceptingAndDeletingOnBlueskyAreMirrored(t *testing.T) {
	b := newBskyTest(t)
	got, _ := b.add(servicecalls.BlueskyMessage{Reader: naomiHere, People: []int64{holdenBsky}, AuthorID: holdenBsky,
		Text: "Hello"})
	c := b.chats.chats[got.ChatID]

	b.post(servicecalls.BlueskyChatStatesPath, servicecalls.BlueskyChatState{ChatID: c.ID, PersonID: naomiHere,
		State: constants.StateAccepted})
	if c.Follower(naomiHere).State != constants.StateAccepted {
		t.Error("Naomi accepted it on Bluesky")
	}
	if rec := b.post(servicecalls.BlueskyRemovalsPath, servicecalls.BlueskyRemoval{MessageID: got.ID,
		PersonID: naomiHere}); rec.Code != http.StatusNoContent || !b.chats.removed[[2]int64{naomiHere, got.ID}] {
		t.Errorf("Naomi deleted it on Bluesky: %d", rec.Code)
	}
	if rec := b.post(servicecalls.BlueskyRemovalsPath, servicecalls.BlueskyRemoval{MessageID: got.ID,
		PersonID: holdenBsky}); rec.Code != http.StatusNotFound {
		t.Errorf("somebody on Bluesky has no view here: %d", rec.Code)
	}
	b.post(servicecalls.BlueskyChatStatesPath, servicecalls.BlueskyChatState{ChatID: c.ID, PersonID: naomiHere,
		State: constants.StateLeft})
	if c.Follower(naomiHere).State != constants.StateLeft || len(b.chats.emptied) != 1 {
		t.Errorf("Naomi left it on Bluesky: %s, %v", c.Follower(naomiHere).State, b.chats.emptied)
	}
	b.post(servicecalls.BlueskyChatStatesPath, servicecalls.BlueskyChatState{ChatID: c.ID, PersonID: naomiHere,
		State: constants.StateAccepted})
	if c.Follower(naomiHere).State != constants.StateLeft {
		t.Error("accepting is only for a request")
	}

	// A chat of this server's own is not reached from Bluesky.
	b.chats.chats[50] = &entities.Chat{ID: 50, Network: constants.NetworkActivityPub, Followers: []*entities.Follower{
		{ChatID: 50, PersonID: naomiHere, State: constants.StateAccepted}}}
	b.chats.messages = append(b.chats.messages, &entities.Message{ID: 99, ChatID: 50, AuthorID: naomiHere})
	if rec := b.post(servicecalls.BlueskyRemovalsPath, servicecalls.BlueskyRemoval{MessageID: 99,
		PersonID: naomiHere}); rec.Code != http.StatusNotFound {
		t.Errorf("a chat of this server's own: %d", rec.Code)
	}
	if _, code := b.add(servicecalls.BlueskyMessage{ChatID: 50, Reader: naomiHere, AuthorID: holdenBsky,
		Text: "x"}); code != http.StatusNotFound {
		t.Errorf("a message into a chat of this server's own: %d", code)
	}
}

// THE RULE THIS GUARDS: a group on Bluesky shows a person here all of it,
// for they come into it here when their account first reads it, often
// long after they joined it there; a group begun here still hides what
// came before somebody joined.
func TestAGroupOnBlueskyHidesNothingFromBefore(t *testing.T) {
	joined := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	follower := []*entities.Follower{{PersonID: naomiHere, JoinedAt: joined}}
	naomi := &an_entities.Viewer{ID: naomiHere}
	if got := since(&entities.Chat{Network: constants.NetworkATProto, Followers: follower}, naomi); !got.IsZero() {
		t.Errorf("a group on Bluesky hides what came before %v", got)
	}
	if got := since(&entities.Chat{Followers: follower}, naomi); !got.Equal(joined) {
		t.Errorf("a group here shows from %v", got)
	}
}
