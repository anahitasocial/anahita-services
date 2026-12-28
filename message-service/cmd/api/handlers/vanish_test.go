package handlers

import (
	"context"
	"testing"
	"time"

	"anahita-libs/event"
	"message/constants"
	"message/data/entities"
	"message/data/repositories"
)

// Vanishing messages (roadmap row 132 of anahita-web): who may set a
// chat's timer, and what the sweep deletes and says.

type vanishChats struct {
	repositories.ChatsInterface

	chats   map[int64]*entities.Chat
	due     []*entities.Message
	deleted []int64
}

func (f *vanishChats) Vanished(_ context.Context, before time.Time, limit uint64) ([]*entities.Message, error) {
	return f.due, nil
}

func (f *vanishChats) Read(_ context.Context, id int64) (*entities.Chat, error) {
	return f.chats[id], nil
}

func (f *vanishChats) DeleteMessage(_ context.Context, m *entities.Message) error {
	f.deleted = append(f.deleted, m.ID)
	return nil
}

type told struct{ names []string }

func (t *told) Publish(payload *event.EventPayload, routingKey string) error {
	t.names = append(t.names, routingKey)
	return nil
}

func TestWhoMaySetTheTimer(t *testing.T) {
	two := &entities.Chat{Direct: true, Followers: []*entities.Follower{
		{PersonID: 1, Role: constants.RoleAdmin, State: constants.StateAccepted},
		{PersonID: 2, Role: constants.RoleFollower, State: constants.StateAccepted},
		{PersonID: 3, Role: constants.RoleFollower, State: constants.StateAccepted, Remote: true},
	}}
	many := &entities.Chat{Followers: two.Followers}
	asked := &entities.Chat{Direct: true, Followers: []*entities.Follower{
		{PersonID: 4, Role: constants.RoleFollower, State: constants.StateRequest},
	}}
	for _, c := range []struct {
		chat   *entities.Chat
		person int64
		may    bool
	}{
		{two, 1, true},
		{two, 2, true},
		{two, 3, false},
		{many, 1, true},
		{many, 2, false},
		{asked, 4, false},
		{two, 9, false},
	} {
		if got := mayTime(c.chat, c.person); got != c.may {
			t.Errorf("%d in a chat of two %v: %v, want %v", c.person, c.chat.Direct, got, c.may)
		}
	}
	if constants.IsVanishChoice(3600) || !constants.IsVanishChoice(0) || !constants.IsVanishChoice(2419200) {
		t.Error("the timers offered are not off, a day, a week and four weeks")
	}
}

func TestTheSweepDeletesAndTells(t *testing.T) {
	remote := &entities.Chat{ID: 7, Network: constants.NetworkActivityPub, Followers: []*entities.Follower{
		{PersonID: 1, State: constants.StateAccepted},
		{PersonID: 3, State: constants.StateAccepted, Remote: true},
	}}
	here := &entities.Chat{ID: 8, Network: constants.NetworkActivityPub, Followers: []*entities.Follower{
		{PersonID: 1, State: constants.StateAccepted},
	}}
	chats := &vanishChats{
		chats: map[int64]*entities.Chat{7: remote, 8: here},
		due:   []*entities.Message{{ID: 70, ChatID: 7, AuthorID: 1}, {ID: 71, ChatID: 7, AuthorID: 3}, {ID: 80, ChatID: 8, AuthorID: 1}},
	}
	bus := &told{}
	env := &Env{Chats: chats, Announcer: bus}

	if gone := env.sweepVanished(context.Background(), time.Now()); gone != 3 {
		t.Errorf("%d deleted, want 3", gone)
	}
	if len(chats.deleted) != 3 {
		t.Errorf("deleted %v", chats.deleted)
	}
	// Told of the two in the chat with somebody elsewhere, where
	// activitypub-service sends a Delete for ours and forgets theirs; not
	// of the one in a chat with nobody elsewhere.
	if len(bus.names) != 2 || bus.names[0] != event.EventChatMessageDeleted {
		t.Errorf("told %v", bus.names)
	}
}
