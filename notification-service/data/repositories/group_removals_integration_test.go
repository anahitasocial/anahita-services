package repositories

import (
	"database/sql"
	"os"
	"testing"
	"time"

	"notification/data/entities"

	_ "github.com/go-sql-driver/mysql"
)

// Against a MySQL made from migration-job/schema/init.sql:
//
//	ACCESS_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./data/repositories/ -run TestGroupRemovals -v
//
// WHAT THIS GUARDS (roadmap row 158 of anahita-web, item 9): a removal is
// read by id; one that no notification tells of goes once a day old, and
// one still told of stays.
func TestGroupRemovals(t *testing.T) {
	dsn := os.Getenv("ACCESS_TEST_DSN")
	if dsn == "" {
		t.Skip("set ACCESS_TEST_DSN to run against MySQL")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{`DELETE FROM notifications`, `DELETE FROM group_removals`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	add := func(name, reason, at string) int64 {
		t.Helper()
		r, err := db.Exec(`
INSERT INTO group_removals (node_id, group_id, author_id, removed_by, target_name, reason, created_at)
VALUES (900, 50, 1, 2, ?, ?, ?)`, name, reason, at)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		return id
	}
	old := time.Now().UTC().Add(-48 * time.Hour).Format("2006-01-02 15:04:05")
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	told := add("The TARDIS", "Off topic", old)
	untold := add("Stargate Command", "", old)
	fresh := add("Ceres Station", "", now)

	repo := NewGroupRemoval(db)
	n := entities.NewNotification()
	n.Type = "removed_by_group"
	n.Service = "graph-grpc-service"
	n.RecipientID = 1
	n.Subject.ID, n.Subject.Type = 50, "node.actor.group-service.group.v1"
	n.Object.ID, n.Object.Type = told, "group-removal"
	n.Target.ID, n.Target.Type = 50, "node.actor.group-service.group.v1"
	if _, err := NewNotification(db).Add(n); err != nil {
		t.Fatal(err)
	}

	found, err := repo.Read([]int64{told, untold, 999999})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || found[told].TargetName != "The TARDIS" || found[told].Reason != "Off topic" {
		t.Fatalf("Read: %+v", found)
	}

	gone, err := repo.DeleteUntold(time.Now().Add(-24*time.Hour), 100)
	if err != nil {
		t.Fatal(err)
	}
	left, _ := repo.Read([]int64{told, untold, fresh})
	if gone != 1 || left[untold] != nil || left[told] == nil || left[fresh] == nil {
		t.Errorf("DeleteUntold: %d gone, left %v", gone, left)
	}
}
