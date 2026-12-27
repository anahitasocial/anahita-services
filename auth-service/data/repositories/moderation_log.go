package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"anahita-libs/data/entities"
	"anahita-libs/moderation"
)

// ModerationLogInterface is the moderation log (roadmap row 232 of
// anahita-web): what administrators do, kept for good. auth-service writes
// it and reads a person's standing at sign-in; administrators browse it in
// moderation-service (roadmap row 247).
type ModerationLogInterface interface {
	// Log keeps an entry once the change it records has succeeded.
	Log(entry moderation.Entry)
	// Why is the reason and the rule an entry keeps, when the administrator
	// gave them (roadmap row 158 of anahita-web).
	Why(id int64) (entities.Moderation, error)
	// Answer is an appeal's status, the administrator's note, and the
	// action of the decision appealed, from moderation-service's table.
	Answer(appealID int64) (status, note, action string, err error)
	// Standing is the latest of the given decisions about a person, with
	// its appeal, or nil when there is none: what the sign-in page tells
	// somebody whose account an administrator disabled or deleted.
	Standing(personID int64, actions ...string) (*Standing, error)
}

// Standing is a decision about a person, and their appeal of it.
type Standing struct {
	// The decision, by its id in the log.
	LogID     int64
	Action    string
	Why       entities.Moderation
	DecidedAt time.Time
	// The appeal: open, accepted or rejected; empty while there is none.
	Appeal     string
	AppealText string
	// The administrator's answer, once there is one.
	AppealNote string
}

type moderationLog struct {
	db *sql.DB
}

// NewModerationLog returns the moderation log, on the shared database.
func NewModerationLog(db *sql.DB) ModerationLogInterface {
	return &moderationLog{db: db}
}

func (r *moderationLog) Log(entry moderation.Entry) {
	moderation.Log(r.db, entry)
}

const moderationLogDetails = `
SELECT details
FROM moderation_log
WHERE id = ?`

func (r *moderationLog) Why(id int64) (entities.Moderation, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	var details sql.NullString
	if err := r.db.QueryRowContext(ctx, moderationLogDetails, id).Scan(&details); err != nil {
		return entities.Moderation{}, err
	}
	return moderation.WhyOf(details.String), nil
}

const appealAnswer = `
SELECT a.status, a.note, m.action
FROM appeals a
JOIN moderation_log m ON m.id = a.log_id
WHERE a.id = ?`

func (r *moderationLog) Answer(appealID int64) (string, string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	var status, note, action string
	err := r.db.QueryRowContext(ctx, appealAnswer, appealID).Scan(&status, &note, &action)
	return status, note, action, err
}

const moderationLogStanding = `
SELECT m.id, m.action, m.details, m.created_at,
       COALESCE(a.status, ''), COALESCE(a.text, ''), COALESCE(a.note, '')
FROM moderation_log m
LEFT JOIN appeals a ON a.log_id = m.id
WHERE m.subject_id = ?
  AND m.target_id = ?
  AND m.action IN (%s)
ORDER BY m.id DESC
LIMIT 1`

func (r *moderationLog) Standing(personID int64, actions ...string) (*Standing, error) {
	if personID <= 0 || len(actions) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	args := []any{personID, personID}
	for _, action := range actions {
		args = append(args, action)
	}
	query := fmt.Sprintf(moderationLogStanding, "?"+strings.Repeat(", ?", len(actions)-1))

	standing := &Standing{}
	var details string
	err := r.db.QueryRowContext(ctx, query, args...).Scan(&standing.LogID, &standing.Action,
		&details, &standing.DecidedAt, &standing.Appeal, &standing.AppealText, &standing.AppealNote)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	standing.Why = moderation.WhyOf(details)
	return standing, nil
}
