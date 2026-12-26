package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"anahita-libs/crypt"
	an_entities "anahita-libs/data/entities"
	"anahita-libs/servicecalls"
	"message/config"
	"message/constants"
	"message/data/entities"
	"message/seal"
)

// fediverseChat is a chat of three kept in memory: Holden and Naomi here,
// and Drummer on another server, with three of Holden's messages.
func fediverseChat(t *testing.T, remote bool) (*InternalHandler, *stored) {
	t.Helper()
	server, err := crypt.NewLocalCrypt("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	keys := seal.NewKeyring(server)
	sealed, version, key, err := keys.New()
	if err != nil {
		t.Fatal(err)
	}
	const holden, naomi, drummer = 10, 20, 30
	c := &entities.Chat{ID: 1, SealedKey: sealed, KeyVersion: version, Followers: []*entities.Follower{
		{PersonID: holden, State: constants.StateAccepted, Role: constants.RoleAdmin},
		{PersonID: naomi, State: constants.StateRequest},
		{PersonID: drummer, State: constants.StateAccepted, Remote: remote},
		{PersonID: 40, State: constants.StateLeft},
	}}
	repo := &stored{c: c}
	for i := int64(1); i <= 3; i++ {
		body := entities.Body{Text: "words"}
		if i == 3 {
			body.ReplyTo = 1
		}
		sealedBody, err := seal.Seal(key, c.ID, holden, body)
		if err != nil {
			t.Fatal(err)
		}
		repo.messages = append(repo.messages, &entities.Message{
			ID: i, ChatID: c.ID, AuthorID: holden, Body: sealedBody, CreatedAt: time.Now(),
		})
	}
	return &InternalHandler{Env: &Env{Chats: repo, Keys: keys}}, repo
}

// THE RULE THIS GUARDS: a message written in a chat with somebody on
// another server is handed to activitypub-service opened, with everybody
// else in the chat, here and elsewhere, the message it answers and the one
// before it; never one of a chat that stays here.
func TestAMessageToSendCarriesItsPeopleAndThread(t *testing.T) {
	h, _ := fediverseChat(t, true)
	w := httptest.NewRecorder()
	h.outgoing(w, httptest.NewRequest(http.MethodGet, servicecalls.OutgoingMessagesPath+"?message=3", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("answered %d", w.Code)
	}
	var m servicecalls.OutgoingMessage
	if err := json.NewDecoder(w.Body).Decode(&m); err != nil {
		t.Fatal(err)
	}
	if m.Text != "words" || m.AuthorID != 10 || m.ReplyTo != 1 || m.Previous != 2 {
		t.Errorf("message %+v", m)
	}
	if len(m.People) != 2 || m.People[0] != 20 || m.People[1] != 30 {
		t.Errorf("people %v, want those in it and asked, not who left", m.People)
	}

	h, _ = fediverseChat(t, false)
	w = httptest.NewRecorder()
	h.outgoing(w, httptest.NewRequest(http.MethodGet, servicecalls.OutgoingMessagesPath+"?message=3", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("a chat that stays here: answered %d", w.Code)
	}
}

// THE RULE THIS GUARDS: a chat reaches other servers while somebody from
// elsewhere is in it, and only this server's people keep it alive.
func TestAChatReachesOutWhileSomebodyFromElsewhereIsInIt(t *testing.T) {
	c := &entities.Chat{Followers: []*entities.Follower{
		{PersonID: 1, State: constants.StateAccepted},
		{PersonID: 2, State: constants.StateLeft, Remote: true},
	}}
	if c.Remote() {
		t.Error("somebody from elsewhere who left still counts")
	}
	c.Followers[1].State = constants.StateAccepted
	if !c.Remote() {
		t.Error("somebody from elsewhere in it does not count")
	}
	if here := localPresent(c); len(here) != 1 || here[0] != 1 {
		t.Errorf("people here %v", here)
	}
}

// THE RULE THIS GUARDS: a message from elsewhere is kept whole up to
// 5,000 characters, and cut there (the user, 2026-12-26).
func TestALongMessageFromElsewhereIsCutAt5000(t *testing.T) {
	long := make([]rune, constants.MaxRemoteLength+10)
	for i := range long {
		long[i] = 'é'
	}
	if got := []rune(cutRunes(string(long), constants.MaxRemoteLength)); len(got) != constants.MaxRemoteLength {
		t.Errorf("kept %d characters", len(got))
	}
	if got := cutRunes("short", constants.MaxRemoteLength); got != "short" {
		t.Errorf("cut a short one: %q", got)
	}
	if got := others([]int64{3, 1, 3, 2}, 1); len(got) != 2 || got[0] != 3 || got[1] != 2 {
		t.Errorf("others %v", got)
	}
}


// fakeCalls is activitypub-service: Drummer's server keeps messages
// encrypted.
type fakeCalls struct{ asked []int64 }

func (f *fakeCalls) Federating(_ context.Context, _ string, people []int64) ([]int64, error) {
	return people, nil
}

func (f *fakeCalls) SealedPeople(_ context.Context, _ string, people []int64) ([]int64, error) {
	f.asked = append(f.asked, people...)
	return []int64{30}, nil
}

// Somebody from another server whose server keeps messages encrypted is
// said to be, and nobody from here is asked about.
func TestSomebodyOnAServerThatKeepsMessagesEncryptedIsSaidToBe(t *testing.T) {
	h, repo := fediverseChat(t, true)
	calls := &fakeCalls{}
	h.Calls, h.Config = calls, &config.Config{ActivityPubHost: "activitypub-service"}
	seen := h.people(nil, nil)
	seen.sealed = h.sealed([]int64{30})
	r := h.response(context.Background(), repo.c, &an_entities.Viewer{ID: 10}, seen)
	for _, f := range r.Followers {
		if f.Sealed != (f.ID == 30) {
			t.Errorf("%d sealed %v", f.ID, f.Sealed)
		}
	}
	if len(calls.asked) != 1 || calls.asked[0] != 30 {
		t.Errorf("asked about %v", calls.asked)
	}
}
