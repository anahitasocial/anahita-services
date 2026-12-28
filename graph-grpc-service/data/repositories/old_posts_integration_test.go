package repositories_test

import (
	"database/sql"
	"slices"
	"testing"
	"time"

	"anahita-libs/data/entities"
	"graph/data/repositories"
)

// Deleting one's old posts (roadmap row 132 of anahita-web), what is
// chosen for deleting, against real MySQL:
//
//	ACCESS_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./data/repositories/ -run TestOldPosts -v
//
// Never the development database: the fixture starts by emptying nodes.
//
// Person 1 deletes; 2 is somebody else; 3 a group. Posts of 1, by id:
//
//	100 old                     goes
//	101 old, pinned             kept
//	102 old, saved by 1         kept
//	103 old, 6 likes 4 reposts  kept
//	104 old article             kept
//	105 old, its thread's 106 new: the thread waits for its last note
//	107 old, with 108 of 1 and 109 of 2 under it: goes whole
//	111 old reply to 2's 110    goes
//	113 old reply to 112, in the group: kept, the group's
//	114 old, in the group       kept, the group's
//	115 new                     kept
//	116 old collection          never

func seedOldPosts(t *testing.T, db *sql.DB) {
	t.Helper()

	old := time.Now().UTC().AddDate(-2, 0, 0)
	recent := time.Now().UTC().AddDate(0, 0, -10)

	for _, stmt := range []string{
		`DELETE FROM nodes`,
		`DELETE FROM edges`,
		`DELETE FROM old_posts`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}

	const person = "node.actor.person-service.person.v1"
	const group = "node.actor.group-service.group.v1"
	const note = "node.medium.text-service.note.v1"
	const article = "node.medium.text-service.article.v1"
	const collection = "node.medium.curation-service.collection.v1"

	type row struct {
		id        int64
		kind      string
		by        int64
		owner     int64
		ownerType string
		root      int64
		at        time.Time
		pinned    int
		likes     int
		reposts   int
	}
	rows := []row{
		{1, person, 1, 0, "", 0, old, 0, 0, 0},
		{2, person, 2, 0, "", 0, old, 0, 0, 0},
		{3, group, 2, 0, "", 0, old, 0, 0, 0},
		{100, note, 1, 1, person, 0, old, 0, 0, 0},
		{101, note, 1, 1, person, 0, old, 1, 0, 0},
		{102, note, 1, 1, person, 0, old, 0, 0, 0},
		{103, note, 1, 1, person, 0, old, 0, 6, 4},
		{104, article, 1, 1, person, 0, old, 0, 0, 0},
		{105, note, 1, 1, person, 0, old, 0, 0, 0},
		{106, note, 1, 1, person, 105, recent, 0, 0, 0},
		{107, note, 1, 1, person, 0, old, 0, 0, 0},
		{108, note, 1, 1, person, 107, old, 0, 0, 0},
		{109, note, 2, 2, person, 107, old, 0, 0, 0},
		{110, note, 2, 2, person, 0, old, 0, 0, 0},
		{111, note, 1, 1, person, 110, old, 0, 0, 0},
		{112, note, 2, 3, group, 0, old, 0, 0, 0},
		{113, note, 1, 1, person, 112, old, 0, 0, 0},
		{114, note, 1, 3, group, 0, old, 0, 0, 0},
		{115, note, 1, 1, person, 0, recent, 0, 0, 0},
		{116, collection, 1, 1, person, 0, old, 0, 0, 0},
	}
	for _, r := range rows {
		var owner, root any
		if r.owner > 0 {
			owner = r.owner
		}
		if r.root > 0 {
			root = r.root
		}
		_, err := db.Exec(`
INSERT INTO nodes (id, type, service, access, enabled, created_by, owner_id, owner_type,
                   root_id, parent_id, created_at, pinned, vote_up_count, repost_count)
VALUES (?, ?, 'test', '', 1, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.id, r.kind, r.by, owner, r.ownerType, root, root, r.at, r.pinned, r.likes, r.reposts)
		if err != nil {
			t.Fatalf("node %d: %v", r.id, err)
		}
	}
	if _, err := db.Exec(`
INSERT INTO edges (type, node_a_id, node_a_type, node_b_id, node_b_type, created_at, updated_at)
VALUES ('edge.base.bookmark.v1', 1, ?, 102, ?, UTC_TIMESTAMP(), UTC_TIMESTAMP())`, person, note); err != nil {
		t.Fatal(err)
	}
}

func everythingKept(days int64) entities.OldPosts {
	choice := entities.DefaultOldPosts()
	choice.AfterDays = days
	return choice
}

func TestOldPostsChoosesWhatGoesAndKeepsTheRest(t *testing.T) {
	db := purgeTestDB(t)
	seedOldPosts(t, db)
	repo := repositories.NewOldPostsRepo(db)
	now := time.Now().UTC()

	next, err := repo.Next(1, everythingKept(365), now, 50)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int64{100, 107, 111}; !slices.Equal(next, want) {
		t.Errorf("next: %v, want %v", next, want)
	}

	// 100, 107 with its 108 of theirs, and 111: not 109, somebody else's.
	count, err := repo.Count(1, everythingKept(365), now)
	if err != nil || count != 4 {
		t.Errorf("count: %d %v, want 4", count, err)
	}

	// Nothing kept: pinned, saved, liked and the article go too; never the
	// group's, the collection or what is new.
	bare := entities.OldPosts{AfterDays: 365}
	next, err = repo.Next(1, bare, now, 50)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int64{100, 101, 102, 103, 104, 107, 111}; !slices.Equal(next, want) {
		t.Errorf("next with nothing kept: %v, want %v", next, want)
	}

	// The limit holds across threads and replies.
	next, err = repo.Next(1, bare, now, 2)
	if err != nil || len(next) != 2 {
		t.Errorf("next, two: %v %v", next, err)
	}

	// Off takes nothing.
	if next, _ := repo.Next(1, entities.DefaultOldPosts(), now, 50); len(next) != 0 {
		t.Errorf("off: %v", next)
	}
}

func TestOldPostsStartADayAfterAChange(t *testing.T) {
	db := purgeTestDB(t)
	seedOldPosts(t, db)
	repo := repositories.NewOldPostsRepo(db)

	none, err := repo.Read(1)
	if err != nil || none.AfterDays != 0 || !none.KeepPinned || none.MinInteractions != 10 {
		t.Fatalf("default: %+v %v", none, err)
	}

	saved, err := repo.Edit(1, everythingKept(365))
	if err != nil {
		t.Fatal(err)
	}
	wait := time.Until(saved.StartsAt)
	if wait < 23*time.Hour || wait > 25*time.Hour {
		t.Errorf("starts in %v, want a day", wait)
	}

	// Not due before then, due after.
	if due, _ := repo.Due(time.Now(), 10); len(due) != 0 {
		t.Errorf("due at once: %v", due)
	}
	if due, _ := repo.Due(time.Now().Add(25*time.Hour), 10); !slices.Equal(due, []int64{1}) {
		t.Errorf("due a day later: %v", due)
	}

	// The same choice again keeps its start; another starts a day later.
	if _, err := db.Exec(`UPDATE old_posts SET starts_at = ? WHERE person_id = 1`, time.Now().UTC().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	again, err := repo.Edit(1, everythingKept(365))
	if err != nil || time.Until(again.StartsAt) > 0 {
		t.Errorf("the same choice put off its start: %v %v", again.StartsAt, err)
	}
	other, err := repo.Edit(1, everythingKept(90))
	if err != nil || time.Until(other.StartsAt) < 23*time.Hour {
		t.Errorf("another choice did not wait a day: %v %v", other.StartsAt, err)
	}

	// Off has no start, and nobody is due.
	off, err := repo.Edit(1, entities.DefaultOldPosts())
	if err != nil || !off.StartsAt.IsZero() {
		t.Errorf("off: %+v %v", off, err)
	}
	if due, _ := repo.Due(time.Now().Add(48*time.Hour), 10); len(due) != 0 {
		t.Errorf("due when off: %v", due)
	}
}
