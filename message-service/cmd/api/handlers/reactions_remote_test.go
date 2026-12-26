package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"anahita-libs/servicecalls"
	"message/data/entities"
	"message/seal"
)

func (s *bskyChats) Reaction(_ context.Context, messageID, personID int64) (*entities.Reaction, error) {
	return s.reactions[[2]int64{messageID, personID}], nil
}

func (s *bskyChats) AddReaction(_ context.Context, r *entities.Reaction) error {
	s.reactions[[2]int64{r.MessageID, r.PersonID}] = r
	return nil
}

func (s *bskyChats) DeleteReaction(_ context.Context, messageID, personID int64) error {
	delete(s.reactions, [2]int64{messageID, personID})
	return nil
}

// reaction opens somebody's reaction to a message: "" when none.
func (b *bskyTest) reaction(messageID, personID int64) string {
	b.t.Helper()
	r := b.chats.reactions[[2]int64{messageID, personID}]
	if r == nil {
		return ""
	}
	key, err := b.keys.Key(b.chats.chats[r.ChatID])
	if err != nil {
		b.t.Fatal(err)
	}
	emoji, err := seal.OpenReaction(key, r)
	if err != nil {
		b.t.Fatal(err)
	}
	return emoji
}

// THE RULE THIS GUARDS: a reaction in a chat on Bluesky is kept here and
// said to Bluesky as its author's own account, the one it replaces with
// it, for Bluesky keeps several of one person's and Anahita one; taken
// back, Bluesky is told which.
func TestAReactionInABlueskyChatIsSaidToBluesky(t *testing.T) {
	b, bluesky, ask := blueskyChatHere(t)
	env := b.h.Env

	if rec := ask((&ReactionHandler{Env: env}).Add, http.MethodPut, `{"emoji":"👍"}`, "1"); rec.Code != http.StatusNoContent {
		t.Fatalf("reacted: %d %s", rec.Code, rec.Body.String())
	}
	if got := bluesky.told(t); got.Action != servicecalls.BlueskyReact || got.MessageID != 1 || got.Emoji != "👍" || got.Previous != "" {
		t.Errorf("told %+v", got)
	}
	if rec := ask((&ReactionHandler{Env: env}).Add, http.MethodPut, `{"emoji":"❤️"}`, "1"); rec.Code != http.StatusNoContent {
		t.Fatalf("changed: %d", rec.Code)
	}
	if got := bluesky.told(t); got.Emoji != "❤️" || got.Previous != "👍" {
		t.Errorf("told %+v", got)
	}
	if b.reaction(1, naomiHere) != "❤️" {
		t.Errorf("kept %q", b.reaction(1, naomiHere))
	}
	if rec := ask((&ReactionHandler{Env: env}).Delete, http.MethodDelete, "", "1"); rec.Code != http.StatusNoContent {
		t.Fatalf("taken back: %d", rec.Code)
	}
	if got := bluesky.told(t); got.Emoji != "" || got.Previous != "❤️" {
		t.Errorf("told %+v", got)
	}
	if b.reaction(1, naomiHere) != "" {
		t.Error("still kept")
	}
}

// THE RULE THIS GUARDS: a reaction from elsewhere is kept as its author's,
// one emoji, or ❤️ for anything else, as a Mastodon favourite is; only
// from somebody in the chat. Taken back with an emoji, it goes only while
// it is still that one: Bluesky echoes back a reaction replaced here.
func TestAReactionFromElsewhereIsKept(t *testing.T) {
	b, _, _ := blueskyChatHere(t)
	send := func(method string, r servicecalls.RemoteReaction) int {
		t.Helper()
		rec := httptest.NewRecorder()
		if method == http.MethodPost {
			raw, _ := json.Marshal(r)
			b.h.Routes().ServeHTTP(rec, httptest.NewRequest(method, servicecalls.RemoteReactionsPath, bytes.NewReader(raw)))
		} else {
			path := fmt.Sprintf("%s?message=%d&person=%d&emoji=%s", servicecalls.RemoteReactionsPath, r.MessageID, r.PersonID, r.Emoji)
			b.h.Routes().ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		}
		return rec.Code
	}

	if code := send(http.MethodPost, servicecalls.RemoteReaction{MessageID: 1, PersonID: holdenBsky, Emoji: "🚀"}); code != http.StatusNoContent {
		t.Fatalf("added: %d", code)
	}
	if b.reaction(1, holdenBsky) != "🚀" {
		t.Errorf("kept %q", b.reaction(1, holdenBsky))
	}
	if code := send(http.MethodPost, servicecalls.RemoteReaction{MessageID: 1, PersonID: holdenBsky}); code != http.StatusNoContent {
		t.Fatalf("a plain like: %d", code)
	}
	if b.reaction(1, holdenBsky) != heartEmoji {
		t.Errorf("a plain like kept as %q", b.reaction(1, holdenBsky))
	}
	if code := send(http.MethodPost, servicecalls.RemoteReaction{MessageID: 1, PersonID: holdenBsky, Emoji: ":blobcat:"}); code != http.StatusNoContent || b.reaction(1, holdenBsky) != heartEmoji {
		t.Errorf("an emoji by name: %d, kept as %q", code, b.reaction(1, holdenBsky))
	}

	// Somebody not in the chat.
	if code := send(http.MethodPost, servicecalls.RemoteReaction{MessageID: 1, PersonID: drummerBsky, Emoji: "👍"}); code != http.StatusNotFound {
		t.Errorf("from outside the chat: %d", code)
	}

	// Taken back as another one: it stays.
	if code := send(http.MethodDelete, servicecalls.RemoteReaction{MessageID: 1, PersonID: holdenBsky, Emoji: "🚀"}); code != http.StatusNoContent || b.reaction(1, holdenBsky) != heartEmoji {
		t.Errorf("taken back as another: %d, kept %q", code, b.reaction(1, holdenBsky))
	}
	if code := send(http.MethodDelete, servicecalls.RemoteReaction{MessageID: 1, PersonID: holdenBsky}); code != http.StatusNoContent || b.reaction(1, holdenBsky) != "" {
		t.Errorf("taken back: %d, kept %q", code, b.reaction(1, holdenBsky))
	}
}
