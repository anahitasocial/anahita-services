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
// anahita-web): what administrators do, kept for good.
type ModerationLogInterface interface {
	// Log keeps an entry once the change it records has succeeded.
	Log(entry moderation.Entry)
	// Browse is a page of the log, newest first, and how many there are
	// in all.
	Browse(filter ModerationLogFilter, limit, offset int) ([]*ModerationLogEntry, int, error)
	// Actors is who appears in the log as having done something, the most
	// recent first.
	Actors() ([]int64, error)
	// Why is the reason and the rule an entry keeps, when the administrator
	// gave them (roadmap row 158 of anahita-web).
	Why(id int64) (entities.Moderation, error)
	// Answer is an appeal's status, the administrator's note, and the
	// action of the decision appealed, from abuse-report-service's table.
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

// ModerationLogFilter narrows the log. Zero values narrow nothing.
type ModerationLogFilter struct {
	// Who did it.
	ActorID int64
	// The actions of one kind (moderation.ActionsOf).
	Actions []string
	// Who it was about.
	SubjectID int64
}

// ModerationLogEntry is one entry as kept.
type ModerationLogEntry struct {
	ID         int64
	ActorID    int64
	Action     string
	TargetType string
	TargetID   int64
	TargetName string
	SubjectID  int64
	Details    string
	CreatedAt  time.Time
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

const moderationLogColumns = `
SELECT id, actor_id, action, target_type, COALESCE(target_id, 0),
       target_name, COALESCE(subject_id, 0), details, created_at
FROM moderation_log`

const moderationLogCount = `
SELECT COUNT(*)
FROM moderation_log`

const moderationLogPage = `
ORDER BY id DESC
LIMIT ? OFFSET ?`

const moderationLogActors = `
SELECT actor_id
FROM moderation_log
WHERE actor_id > 0
GROUP BY actor_id
ORDER BY MAX(id) DESC`

// where is the filter as SQL, and its arguments.
func (f ModerationLogFilter) where() (string, []any) {
	var (
		clauses []string
		args    []any
	)
	if f.ActorID > 0 {
		clauses = append(clauses, "actor_id = ?")
		args = append(args, f.ActorID)
	}
	if len(f.Actions) > 0 {
		clauses = append(clauses, "action IN (?"+strings.Repeat(", ?", len(f.Actions)-1)+")")
		for _, action := range f.Actions {
			args = append(args, action)
		}
	}
	if f.SubjectID > 0 {
		clauses = append(clauses, "subject_id = ?")
		args = append(args, f.SubjectID)
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return "\nWHERE " + strings.Join(clauses, "\n  AND "), args
}

func (r *moderationLog) Browse(filter ModerationLogFilter, limit, offset int) ([]*ModerationLogEntry, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	where, args := filter.where()

	var total int
	if err := r.db.QueryRowContext(ctx, moderationLogCount+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.db.QueryContext(ctx, moderationLogColumns+where+moderationLogPage,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	entries := []*ModerationLogEntry{}
	for rows.Next() {
		entry := &ModerationLogEntry{}
		if err := rows.Scan(&entry.ID, &entry.ActorID, &entry.Action, &entry.TargetType,
			&entry.TargetID, &entry.TargetName, &entry.SubjectID, &entry.Details, &entry.CreatedAt); err != nil {
			return nil, 0, err
		}
		entries = append(entries, entry)
	}
	return entries, total, rows.Err()
}

func (r *moderationLog) Actors() ([]int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	rows, err := r.db.QueryContext(ctx, moderationLogActors)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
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
