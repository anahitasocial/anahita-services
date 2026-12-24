package repositories_test

import (
	"database/sql"
	"testing"
	"time"

	"graph/data/repositories"
	"graph/sweeper"
)

// Posts an administrator deleted, held until the time to appeal ends
// (roadmap row 158 of anahita-web), against real MySQL:
//
//	ACCESS_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./data/repositories/ -run TestHeld -v
//
// Never the development database: the fixture starts by emptying nodes.
// Thread 13: 22 and 23 answer it, 24 answers 23, 26 answers 24.

func enabledOf(t *testing.T, db *sql.DB, id int64) bool {
	t.Helper()
	var on bool
	if err := db.QueryRow(`SELECT enabled FROM nodes WHERE id = ?`, id).Scan(&on); err != nil {
		t.Fatalf("node %d: %v", id, err)
	}
	return on
}

func holdOf(t *testing.T, db *sql.DB, id int64) int64 {
	t.Helper()
	var hold int64
	err := db.QueryRow(`SELECT hold_id FROM held_posts WHERE node_id = ?`, id).Scan(&hold)
	if err == sql.ErrNoRows {
		return 0
	}
	if err != nil {
		t.Fatalf("hold of %d: %v", id, err)
	}
	return hold
}

func TestHeldPostsAreTurnedOffWithTheirThreadAndOnAgain(t *testing.T) {
	db := purgeTestDB(t)
	seedPurgeFixture(t, db)
	if _, err := db.Exec(`DELETE FROM held_posts`); err != nil {
		t.Fatal(err)
	}
	repo := repositories.NewHeldPostsRepo(db)
	past, later := time.Now().Add(-time.Hour), time.Now().Add(20*24*time.Hour)

	// A reply, with what answers it.
	held, err := repo.Hold(23, 0, past)
	if err != nil || len(held) != 3 || held[0].ID != 23 {
		t.Fatalf("holding 23: %v, %d nodes", err, len(held))
	}
	// Then its post: what is held already stays in its own hold.
	if _, err := repo.Hold(13, 7, later); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]int64{13: 13, 22: 13, 23: 23, 24: 23, 26: 23} {
		if enabledOf(t, db, id) {
			t.Errorf("%d is on", id)
		}
		if got := holdOf(t, db, id); got != want {
			t.Errorf("%d: in hold %d, want %d", id, got, want)
		}
	}

	due, err := repo.Due(time.Now(), 10)
	if err != nil || len(due) != 1 || due[0] != 23 {
		t.Fatalf("due: %v %v", due, err)
	}

	// An appeal accepted: on again, and no longer held.
	if err := repo.Release(13, true); err != nil {
		t.Fatal(err)
	}
	if !enabledOf(t, db, 13) || !enabledOf(t, db, 22) || enabledOf(t, db, 23) || holdOf(t, db, 13) != 0 {
		t.Error("releasing 13 did not turn on its own, and only its own")
	}
}

func TestTheSweeperDeletesWhatWasHeldOnceItsTimeIsOver(t *testing.T) {
	db := purgeTestDB(t)
	seedPurgeFixture(t, db)
	if _, err := db.Exec(`DELETE FROM held_posts`); err != nil {
		t.Fatal(err)
	}
	repos := repositories.NewRepositories(db)
	past := time.Now().Add(-time.Hour)

	// A post with a reply under it, and a reply that was answered.
	if _, err := repos.HeldPosts.Hold(10, 0, past); err != nil {
		t.Fatal(err)
	}
	if _, err := repos.HeldPosts.Hold(23, 0, past); err != nil {
		t.Fatal(err)
	}
	// One whose time is not over.
	if _, err := repos.HeldPosts.Hold(14, 0, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	if swept := sweeper.Held(repos); swept != 2 {
		t.Fatalf("swept %d, want 2", swept)
	}

	var left int
	db.QueryRow(`SELECT COUNT(*) FROM nodes WHERE id IN (10, 20)`).Scan(&left)
	if left != 0 {
		t.Errorf("the post and its reply: %d left", left)
	}

	// The answered reply is emptied, and what answered it is shown again.
	var body string
	var deleted sql.NullTime
	if err := db.QueryRow(`SELECT body, deleted_at FROM nodes WHERE id = 23`).Scan(&body, &deleted); err != nil {
		t.Fatal(err)
	}
	if body != "" || !deleted.Valid || !enabledOf(t, db, 23) || !enabledOf(t, db, 24) || !enabledOf(t, db, 26) {
		t.Errorf("23: body %q, deleted %v; 23, 24, 26 on: %v %v %v",
			body, deleted.Valid, enabledOf(t, db, 23), enabledOf(t, db, 24), enabledOf(t, db, 26))
	}

	if holdOf(t, db, 10) != 0 || holdOf(t, db, 23) != 0 || holdOf(t, db, 14) != 14 || enabledOf(t, db, 14) {
		t.Error("the holds left are not the one whose time is not over")
	}
}

// A hold whose appeal is open is kept past its time, until the appeal is
// answered; a rejected one is swept.
func TestAHoldWithAnOpenAppealIsNotDue(t *testing.T) {
	db := purgeTestDB(t)
	seedPurgeFixture(t, db)
	for _, table := range []string{"held_posts", "appeals"} {
		if _, err := db.Exec(`DELETE FROM ` + table); err != nil {
			t.Fatal(err)
		}
	}
	repo := repositories.NewHeldPostsRepo(db)
	if _, err := repo.Hold(13, 7, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO appeals (log_id, person_id, text, status, created_at)
VALUES (7, 1, 'It was on topic', 'open', NOW())`); err != nil {
		t.Fatal(err)
	}

	if due, err := repo.Due(time.Now(), 10); err != nil || len(due) != 0 {
		t.Fatalf("open appeal: due %v %v", due, err)
	}

	if _, err := db.Exec(`UPDATE appeals SET status = 'rejected' WHERE log_id = 7`); err != nil {
		t.Fatal(err)
	}
	if due, err := repo.Due(time.Now(), 10); err != nil || len(due) != 1 || due[0] != 13 {
		t.Fatalf("rejected: due %v %v", due, err)
	}
	if _, err := db.Exec(`DELETE FROM appeals`); err != nil {
		t.Fatal(err)
	}
}

// An account an administrator deleted, whose appeal is open, waits for the
// answer before it is purged, past its grace period if need be.
func TestAnAccountWithAnOpenAppealIsNotPurged(t *testing.T) {
	db := purgeTestDB(t)
	seedPurgeFixture(t, db)
	for _, stmt := range []string{
		`DELETE FROM appeals`,
		`DELETE FROM moderation_log WHERE id = 70`,
		`INSERT INTO moderation_log (id, actor_id, action, target_type, target_id, target_name, subject_id, details, created_at)
VALUES (70, 3, 'profile-deleted', 'node.actor.person-service.person.v1', 1, 'Ada', 1, '{}', NOW())`,
		`INSERT INTO appeals (log_id, person_id, text, status, created_at)
VALUES (70, 1, 'Not mine to lose', 'open', NOW())`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM appeals`)
		_, _ = db.Exec(`DELETE FROM moderation_log WHERE id = 70`)
	})
	repos := repositories.NewRepositories(db)
	if _, err := repos.Nodes.SoftDeleteActor(1); err != nil {
		t.Fatal(err)
	}

	later := time.Now().Add(24 * time.Hour)
	if queue, err := repos.Nodes.BrowseDeletedBefore(later, 10); err != nil || len(queue) != 0 {
		t.Fatalf("open appeal: queue %v %v", queue, err)
	}

	if _, err := db.Exec(`UPDATE appeals SET status = 'rejected' WHERE log_id = 70`); err != nil {
		t.Fatal(err)
	}
	if queue, err := repos.Nodes.BrowseDeletedBefore(later, 10); err != nil || len(queue) != 1 || queue[0] != 1 {
		t.Fatalf("rejected: queue %v %v", queue, err)
	}
}

// A profile the administrators deleted is theirs to bring back until one of
// them restores it; a deletion nobody logged is its own admins' (item 8b).
func TestDeletedByAdministratorsUntilRestored(t *testing.T) {
	db := purgeTestDB(t)
	seedPurgeFixture(t, db)
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM moderation_log WHERE id IN (71, 72, 73)`)
	})
	repos := repositories.NewRepositories(db)
	said := func(when string, want bool) {
		t.Helper()
		got, err := repos.Nodes.DeletedByAdministrators(1)
		if err != nil || got != want {
			t.Fatalf("%s: %v %v, want %v", when, got, err, want)
		}
	}

	if _, err := repos.Nodes.SoftDeleteActor(1); err != nil {
		t.Fatal(err)
	}
	said("nothing logged", false)
	if _, err := db.Exec(`INSERT INTO moderation_log (id, actor_id, action, target_type, target_id, target_name, subject_id, details, created_at)
VALUES (71, 3, 'profile-disabled', 'node.actor.person-service.person.v1', 1, 'Ada', 1, '{}', NOW())`); err != nil {
		t.Fatal(err)
	}
	said("disabled only", false)
	if _, err := db.Exec(`INSERT INTO moderation_log (id, actor_id, action, target_type, target_id, target_name, subject_id, details, created_at)
VALUES (72, 3, 'profile-deleted', 'node.actor.person-service.person.v1', 1, 'Ada', 1, '{}', NOW())`); err != nil {
		t.Fatal(err)
	}
	said("deleted", true)
	if _, err := db.Exec(`INSERT INTO moderation_log (id, actor_id, action, target_type, target_id, target_name, subject_id, details, created_at)
VALUES (73, 3, 'profile-restored', 'node.actor.person-service.person.v1', 1, 'Ada', 1, '{}', NOW())`); err != nil {
		t.Fatal(err)
	}
	said("restored since", false)

	// Deleted by them long ago, restored unlogged, deleted again by its own.
	if _, err := db.Exec(`DELETE FROM moderation_log WHERE id = 73`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE moderation_log SET created_at = NOW() - INTERVAL 2 DAY WHERE id = 72`); err != nil {
		t.Fatal(err)
	}
	said("an older deletion", false)
}

// What an accepted appeal undoes, against MySQL: an archived profile is
// brought back, a held post's hold is found, and a deleted profile is not
// live (anahita-web row 158, item 5).
func TestWhatAnAcceptedAppealUndoes(t *testing.T) {
	db := purgeTestDB(t)
	seedPurgeFixture(t, db)
	if _, err := db.Exec(`DELETE FROM held_posts`); err != nil {
		t.Fatal(err)
	}
	repos := repositories.NewRepositories(db)

	if ok, err := repos.Nodes.ArchiveActor(2); err != nil || !ok {
		t.Fatalf("archive: %v %v", ok, err)
	}
	if ok, err := repos.Nodes.UnarchiveActor(2); err != nil || !ok {
		t.Fatalf("unarchive: %v %v", ok, err)
	}
	if ok, err := repos.Nodes.UnarchiveActor(2); err != nil || ok {
		t.Errorf("unarchive twice: %v %v", ok, err)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM nodes WHERE id = 2 AND archived_at IS NULL`); n != 1 {
		t.Error("still archived")
	}

	if live, err := repos.Nodes.Live(1); err != nil || !live {
		t.Fatalf("live: %v %v", live, err)
	}
	if _, err := repos.Nodes.SoftDeleteActor(1); err != nil {
		t.Fatal(err)
	}
	if live, err := repos.Nodes.Live(1); err != nil || live {
		t.Errorf("deleted, live: %v %v", live, err)
	}

	held := repositories.NewHeldPostsRepo(db)
	if holds, err := held.Holds(13); err != nil || holds {
		t.Fatalf("nothing held: %v %v", holds, err)
	}
	if _, err := held.Hold(13, 7, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if holds, err := held.Holds(13); err != nil || !holds {
		t.Fatalf("held: %v %v", holds, err)
	}
	if err := held.Release(13, true); err != nil {
		t.Fatal(err)
	}
	if holds, err := held.Holds(13); err != nil || holds {
		t.Errorf("released: %v %v", holds, err)
	}
}
