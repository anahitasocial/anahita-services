package repositories

import (
	"testing"
	"time"

	"anahita-libs/moderation"
)

// Standing, against MySQL: the latest of the asked decisions about the
// person, with its appeal. See realTokens for AUTH_TEST_DSN.
//
//	AUTH_TEST_DSN='root@tcp(127.0.0.1:13309)/fresh?parseTime=true' go test ./data/repositories/ -run Real -v
func TestRealStanding(t *testing.T) {
	db := realTokens(t).db
	const person = "node.actor.person-service.person.v1"
	for _, stmt := range []string{
		`DELETE FROM appeals WHERE log_id BETWEEN 80 AND 89`,
		`DELETE FROM moderation_log WHERE id BETWEEN 80 AND 89`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM appeals WHERE log_id BETWEEN 80 AND 89`)
		_, _ = db.Exec(`DELETE FROM moderation_log WHERE id BETWEEN 80 AND 89`)
	})
	add := func(id int64, action string, target, subject int64, details string) {
		t.Helper()
		if _, err := db.Exec(`INSERT INTO moderation_log
(id, actor_id, action, target_type, target_id, target_name, subject_id, details, created_at)
VALUES (?, 3, ?, ?, ?, 'Naomi', ?, ?, ?)`, id, action, person, target, subject, details, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
	}
	log := &moderationLog{db: db}

	if s, err := log.Standing(17, moderation.ProfileDisabled, moderation.ProfileEnabled); err != nil || s != nil {
		t.Fatalf("none: %+v %v", s, err)
	}

	add(80, moderation.ProfileDisabled, 17, 17, `{"reason":"Insults in replies.","rule":"Be kind"}`)
	add(81, moderation.WarningSet, 99, 17, `{}`)
	add(82, moderation.ProfileDisabled, 18, 18, `{}`)
	s, err := log.Standing(17, moderation.ProfileDisabled, moderation.ProfileEnabled)
	if err != nil || s == nil || s.LogID != 80 || s.Action != moderation.ProfileDisabled ||
		s.Why.Reason != "Insults in replies." || s.Why.Rule != "Be kind" || s.Appeal != "" {
		t.Fatalf("disabled: %+v %v", s, err)
	}

	if _, err := db.Exec(`INSERT INTO appeals (log_id, person_id, text, status, note, created_at)
VALUES (80, 17, 'It was a quote', 'rejected', 'It was not', NOW())`); err != nil {
		t.Fatal(err)
	}
	s, err = log.Standing(17, moderation.ProfileDisabled, moderation.ProfileEnabled)
	if err != nil || s.Appeal != "rejected" || s.AppealText != "It was a quote" || s.AppealNote != "It was not" {
		t.Fatalf("appealed: %+v %v", s, err)
	}

	add(83, moderation.ProfileEnabled, 17, 17, `{}`)
	if s, err := log.Standing(17, moderation.ProfileDisabled, moderation.ProfileEnabled); err != nil || s.Action != moderation.ProfileEnabled {
		t.Fatalf("enabled since: %+v %v", s, err)
	}
}
