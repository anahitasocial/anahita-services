package repositories

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"
)

// Against a MySQL made from migration-job/schema/init.sql:
//
//	ACCESS_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./data/repositories/ -run TestAGroupRemovalIsKept -v
//
// WHAT THIS GUARDS (roadmap row 158 of anahita-web, item 9): a group's
// removal is kept with what notification-service tells its author.
func TestAGroupRemovalIsKept(t *testing.T) {
	dsn := os.Getenv("ACCESS_TEST_DSN")
	if dsn == "" {
		t.Skip("set ACCESS_TEST_DSN to run against MySQL")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`DELETE FROM group_removals`); err != nil {
		t.Fatal(err)
	}

	id, err := NewGroupRemovalsRepo(db).Add(GroupRemoval{NodeID: 900, GroupID: 50, AuthorID: 1,
		RemovedBy: 2, TargetName: "Rocinante's drive", Reason: "Off topic"})
	if err != nil || id <= 0 {
		t.Fatalf("Add: %d, %v", id, err)
	}
	var node, group, author, by int64
	var name, reason string
	var recent bool
	if err := db.QueryRow(`
SELECT node_id, group_id, author_id, removed_by, target_name, reason, created_at > UTC_TIMESTAMP() - INTERVAL 1 MINUTE
FROM group_removals
WHERE id = ?`, id).Scan(&node, &group, &author, &by, &name, &reason, &recent); err != nil {
		t.Fatal(err)
	}
	if node != 900 || group != 50 || author != 1 || by != 2 || name != "Rocinante's drive" || reason != "Off topic" || !recent {
		t.Errorf("kept %d %d %d %d %q %q %v", node, group, author, by, name, reason, recent)
	}
}
