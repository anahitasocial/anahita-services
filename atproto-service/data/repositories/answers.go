package repositories

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Which event each answer heard from Bluesky was to (roadmap row 200).
//
// An RSVP record that is taken away is heard as its name alone, with
// nothing said of what it answered. So the event it answered is kept beside
// its name when it is made.

type AnswersInterface interface {
	// Save keeps which event an answer was to.
	Save(actorID int64, rkey string, eventID int64) error
	// Take answers with the event an answer was to, and forgets it; and
	// says whether another answer of theirs to the same event is still
	// kept. 0 when nothing is known of it.
	Take(actorID int64, rkey string) (eventID int64, more bool, err error)
}

type Answers struct {
	db *sql.DB
}

func NewAnswers(db *sql.DB) *Answers {
	return &Answers{db: db}
}

const saveAnswer = `
INSERT INTO atproto_answers (actor_id, rkey, event_id, created_at)
VALUES (?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
    event_id = VALUES(event_id)`

func (repo *Answers) Save(actorID int64, rkey string, eventID int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, saveAnswer, actorID, rkey, eventID, time.Now().UTC())
	return err
}

const readAnswer = `
SELECT event_id
FROM atproto_answers
WHERE actor_id = ?
  AND rkey = ?`

const deleteAnswer = `
DELETE FROM atproto_answers
WHERE actor_id = ?
  AND rkey = ?`

const countAnswers = `
SELECT COUNT(*)
FROM atproto_answers
WHERE event_id = ?
  AND actor_id = ?`

func (repo *Answers) Take(actorID int64, rkey string) (int64, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	var eventID int64
	err := repo.db.QueryRowContext(ctx, readAnswer, actorID, rkey).Scan(&eventID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if _, err := repo.db.ExecContext(ctx, deleteAnswer, actorID, rkey); err != nil {
		return 0, false, err
	}
	var left int
	if err := repo.db.QueryRowContext(ctx, countAnswers, eventID, actorID).Scan(&left); err != nil {
		return 0, false, err
	}
	return eventID, left > 0, nil
}
