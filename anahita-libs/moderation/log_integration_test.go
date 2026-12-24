package moderation

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"
)

// An entry is kept as it was given, against MySQL with the schema of
// schema/init.sql:
//
//	MODERATION_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./moderation/ -run Kept -v
func TestAnEntryIsKept(t *testing.T) {
	dsn := os.Getenv("MODERATION_TEST_DSN")
	if dsn == "" {
		t.Skip("set MODERATION_TEST_DSN to run against MySQL")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	const name = "social.example (moderation log test)"
	t.Cleanup(func() { db.Exec(`DELETE FROM moderation_log WHERE target_name = ?`, name) })

	id, err := Write(context.Background(), db, Entry{
		ActorID: 5, Action: ServerLimited, TargetType: TargetServer, TargetName: name,
		Details: map[string]any{"reason": "Spam"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if id <= 0 {
		t.Errorf("the entry's id: got %d", id)
	}
	var (
		action, targetType, details string
		targetID, subjectID         sql.NullInt64
	)
	row := db.QueryRow(`SELECT action, target_type, target_id, subject_id, details FROM moderation_log WHERE target_name = ?`, name)
	if err := row.Scan(&action, &targetType, &targetID, &subjectID, &details); err != nil {
		t.Fatal(err)
	}
	if action != ServerLimited || targetType != TargetServer || targetID.Valid || subjectID.Valid || details != `{"reason":"Spam"}` {
		t.Errorf("kept %s %s %v %v %s", action, targetType, targetID, subjectID, details)
	}
}
