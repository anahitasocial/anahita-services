package repositories

import (
	"fmt"
	"testing"
	"time"

	"anahita-libs/constants"
)

// THE RULE THIS GUARDS (roadmap row 200): forgetting somebody elsewhere
// forgets the answers to the events elsewhere they organise, which go with
// them, and nobody else's.
func TestForgettingAnOrganiserForgetsAnswersToTheirEvents(t *testing.T) {
	db := missedDB(t)
	repo := NewFollows(db)
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}

	const (
		ana           = 1      // here
		naomi, amos   = 10, 11 // elsewhere, organisers
		dinner, other = 20, 21 // their events
	)
	host := func(organiser, event int64) {
		exec(`INSERT INTO edges (type, node_a_id, node_a_type, node_b_id, node_b_type, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			constants.EdgeActorHostEntityType, organiser, constants.NodeActorActivityPubPersonEntityType,
			event, constants.NodeActorActivityPubEventEntityType, now)
	}
	asked := func(far int64, direction, state string) {
		exec(`INSERT INTO activitypub_follows (local_id, remote_id, direction, activity_id, state, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`, ana, far, direction, fmt.Sprintf("a-%d-%s", far, direction), state, now, now)
	}
	host(naomi, dinner)
	host(amos, other)
	asked(naomi, FollowOut, "accepted")
	asked(dinner, FollowOut, "going")
	asked(other, FollowOut, "maybe")

	if err := repo.DeleteAllWith(naomi); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		remote int64
		kept   bool
	}{{naomi, false}, {dinner, false}, {other, true}} {
		row, err := repo.Read(ana, check.remote, FollowOut)
		if err != nil || (row != nil) != check.kept {
			t.Errorf("%d kept: %v, want %v (%v)", check.remote, row != nil, check.kept, err)
		}
	}
}
