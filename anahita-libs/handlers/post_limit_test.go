package handlers

import (
	"context"
	"strings"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// limitsOf is posts.Limits as atproto-service would answer: 300 for the
// profiles with a Bluesky account connected, and what it was asked.
type limitsOf struct {
	connected map[int64]bool
	asked     []int64
}

func (l *limitsOf) For(_ context.Context, profileID int64) int {
	l.asked = append(l.asked, profileID)
	if l.connected[profileID] {
		return 300
	}
	return 500
}

const (
	holdenID  = 7   // a person with a Bluesky account connected
	naomiID   = 8   // a person without
	ceresID   = 900 // a channel with one connected
	tychoID   = 901 // a group
	longWords = 350
)

// THE RULE THIS GUARDS: a profile's posts are held to its own limit where
// it is their writer, a person's own or a channel's, and a reply to its
// writer's; a post somebody writes on a group is not held to theirs.
func TestWhosePostsAreHeldToBlueskysLength(t *testing.T) {
	channel := &entities.AnahitaNode{OwnerID: ceresID, OwnerType: constants.NodeActorChannelEntityType, CreatedBy: holdenID}
	OwnPost(channel, holdenID)
	for name, c := range map[string]struct {
		post *entities.AnahitaNode
		want int64
	}{
		"a person's own post":         {&entities.AnahitaNode{OwnerID: holdenID, CreatedBy: holdenID}, holdenID},
		"a channel's post":            {channel, ceresID},
		"a post on a group":           {&entities.AnahitaNode{OwnerID: tychoID, CreatedBy: holdenID}, 0},
		"a reply, by its writer":      {&entities.AnahitaNode{OwnerID: holdenID, CreatedBy: holdenID, ParentID: 1}, holdenID},
		"a reply read back":           {&entities.AnahitaNode{OwnerID: holdenID, CreatedBy: holdenID, RootID: 1}, holdenID},
		"a reply made as the channel": {&entities.AnahitaNode{OwnerID: ceresID, CreatedBy: ceresID, ParentID: 1}, ceresID},
		"nothing":                     {nil, 0},
	} {
		if got := LimitedBy(c.post); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

// Words over 300 on a connected profile are refused, a thread's later
// notes too; words that fit everywhere are never asked about.
func TestALongPostOnAConnectedProfileIsRefused(t *testing.T) {
	long := strings.Repeat("a", longWords)
	limits := &limitsOf{connected: map[int64]bool{holdenID: true, ceresID: true}}
	ctx := context.Background()

	if got := TooLong(ctx, limits, &entities.AnahitaNode{OwnerID: holdenID, CreatedBy: holdenID}, long); got != 300 {
		t.Errorf("Holden's long note: %d, want 300", got)
	}
	if got := TooLong(ctx, limits, &entities.AnahitaNode{OwnerID: holdenID, CreatedBy: holdenID}, "short", long); got != 300 {
		t.Errorf("a thread with one long note: %d, want 300", got)
	}
	if got := TooLong(ctx, limits, &entities.AnahitaNode{OwnerID: naomiID, CreatedBy: naomiID}, long); got != 0 {
		t.Errorf("Naomi, not connected: %d, want 0", got)
	}
	if got := TooLong(ctx, limits, &entities.AnahitaNode{OwnerID: tychoID, CreatedBy: holdenID}, long); got != 0 {
		t.Errorf("Holden on a group: %d, want 0", got)
	}

	limits.asked = nil
	if got := TooLong(ctx, limits, &entities.AnahitaNode{OwnerID: holdenID, CreatedBy: holdenID}, strings.Repeat("a", 300)); got != 0 || len(limits.asked) != 0 {
		t.Errorf("300 exactly: %d, asked %v; want 0, nobody asked", got, limits.asked)
	}
	if got := TooLong(ctx, nil, &entities.AnahitaNode{OwnerID: holdenID, CreatedBy: holdenID}, long); got != 0 {
		t.Errorf("with nothing to ask: %d, want 0", got)
	}
}
