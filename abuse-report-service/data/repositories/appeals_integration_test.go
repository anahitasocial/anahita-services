package repositories

import (
	"database/sql"
	"errors"
	"os"
	"testing"

	"abusereport/constants"
	"abusereport/data/entities"

	libs_constants "anahita-libs/constants"
	"anahita-libs/moderation"

	_ "github.com/go-sql-driver/mysql"
)

// Against a real MySQL, as the cases are: the join with the moderation log,
// whose decisions are whose, and one appeal for each.
//
//	ABUSE_TEST_DSN='root@tcp(127.0.0.1:13309)/fresh?parseTime=true' go test ./data/repositories/ -v
func realAppeals(t *testing.T) (*appeals, *sql.DB) {
	t.Helper()

	dsn := os.Getenv("ABUSE_TEST_DSN")
	if dsn == "" {
		t.Skip("ABUSE_TEST_DSN is not set")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	for _, table := range []string{"appeals", "moderation_log", "nodes"} {
		if _, err := db.Exec("DELETE FROM " + table); err != nil {
			t.Fatalf("empty %s: %v", table, err)
		}
	}
	return &appeals{db: db}, db
}

const (
	naomi  = int64(21)
	amos   = int64(22)
	avasar = int64(23) // an administrator
	tycho  = int64(40) // a group
)

func logged(t *testing.T, db *sql.DB, by int64, action, targetType string, targetID, subjectID int64) int64 {
	t.Helper()
	id, err := moderation.Write(t.Context(), db, moderation.Entry{
		ActorID: by, Action: action, TargetType: targetType, TargetID: targetID,
		TargetName: "it", SubjectID: subjectID,
		Details: map[string]any{"reason": "Off topic"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestRealDecisionsAndTheirAppeals(t *testing.T) {
	repo, db := realAppeals(t)
	const note = "node.medium.text-service.note.v1"
	const group = "node.actor.group-service.group.v1"

	deleted := logged(t, db, avasar, moderation.PostDeleted, note, 100, naomi)
	archived := logged(t, db, avasar, moderation.ProfileArchived, group, tycho, naomi)
	spam := logged(t, db, avasar, moderation.RemovedAsSpam, libs_constants.NodeActorPersonEntityType, amos, amos)
	logged(t, db, avasar, moderation.WarningSet, note, 101, amos)

	// Naomi's own: the post, not the group she made.
	list, total, err := repo.Decisions(naomi, nil, 20, 0)
	if err != nil || total != 1 || len(list) != 1 || list[0].ID != deleted || list[0].Appeal != nil {
		t.Fatalf("Naomi's: %v %d %+v", err, total, list)
	}
	// With the group, as its admin.
	list, total, err = repo.Decisions(naomi, []int64{tycho}, 20, 0)
	if err != nil || total != 2 || list[0].ID != archived {
		t.Fatalf("with the group: %v %d %+v", err, total, list)
	}
	// The group's alone.
	if list, _, err = repo.Decisions(0, []int64{tycho}, 20, 0); err != nil || len(list) != 1 {
		t.Fatalf("the group's: %v %+v", err, list)
	}
	if ids, err := repo.DecidedProfiles(); err != nil || len(ids) != 1 || ids[0] != tycho {
		t.Fatalf("decided profiles: %v %v", ids, err)
	}
	// Removal as spam is no decision to appeal.
	if _, err := repo.Decision(spam); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("spam: %v", err)
	}

	id, err := repo.Add(entities.Appeal{LogID: deleted, PersonID: naomi, Text: "It was on topic"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Add(entities.Appeal{LogID: deleted, PersonID: naomi, Text: "Again"}); !errors.Is(err, ErrAppealed) {
		t.Fatalf("twice: %v", err)
	}
	d, err := repo.Decision(deleted)
	if err != nil || d.Appeal == nil || d.Appeal.ID != id || d.Appeal.Status != constants.AppealStatusOpen {
		t.Fatalf("with its appeal: %v %+v", err, d)
	}

	open, err := repo.Browse(constants.AppealStatusOpen, 20, 0)
	if err != nil || len(open) != 1 || open[0].Decision == nil || open[0].Decision.Action != moderation.PostDeleted {
		t.Fatalf("browse: %v %+v", err, open)
	}
	if n, _ := repo.Count(constants.AppealStatusOpen); n != 1 {
		t.Errorf("count: %d", n)
	}

	if ok, err := repo.Reject(id, avasar, "It was not"); err != nil || !ok {
		t.Fatalf("reject: %v %v", ok, err)
	}
	if ok, _ := repo.Reject(id, avasar, "Again"); ok {
		t.Error("rejected twice")
	}
	a, err := repo.Read(id)
	if err != nil || a.Status != constants.AppealStatusRejected || a.DecidedBy != avasar || a.Note != "It was not" || a.DecidedAt == nil {
		t.Fatalf("read: %v %+v", err, a)
	}
}

func TestRealOtherAdministrators(t *testing.T) {
	repo, db := realAppeals(t)
	for _, row := range []struct {
		id         int64
		kind, role string
		enabled    int
	}{
		{avasar, libs_constants.NodeActorPersonEntityType, libs_constants.PersonTypeAdmin, 1},
		{naomi, libs_constants.NodeActorPersonEntityType, libs_constants.PersonTypeSuperAdmin, 1},
		{amos, libs_constants.NodeActorPersonEntityType, libs_constants.PersonTypeAdmin, 0},
		{tycho, "node.actor.group-service.group.v1", libs_constants.PersonTypeAdmin, 1},
	} {
		if _, err := db.Exec(`INSERT INTO nodes (id, type, service, access, person_type, enabled, name, created_at, updated_at)
VALUES (?, ?, 'test', 'public', ?, ?, 'x', NOW(), NOW())`, row.id, row.kind, row.role, row.enabled); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := repo.OtherAdministrators(avasar); err != nil || n != 1 {
		t.Fatalf("besides Avasarala: %d %v", n, err)
	}
	if n, _ := repo.OtherAdministrators(naomi); n != 1 {
		t.Fatalf("besides Naomi: %d", n)
	}
	if _, err := db.Exec(`DELETE FROM nodes`); err != nil {
		t.Fatal(err)
	}
}
