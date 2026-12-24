package repositories

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"abusereport/constants"
	"abusereport/data/entities"

	libs_constants "anahita-libs/constants"
	"anahita-libs/moderation"

	"github.com/go-sql-driver/mysql"
)

// ErrAppealed is returned when a decision has been appealed already: one
// appeal for each.
var ErrAppealed = errors.New("the decision has been appealed already")

// AppealsInterface is the storage for appeals of the administrators'
// decisions (roadmap row 158 of anahita-web). The decisions themselves are
// the moderation log's, read here with their appeals.
type AppealsInterface interface {
	// Decision is one decision that can be appealed, with its appeal.
	// sql.ErrNoRows when there is none, or it cannot be appealed.
	Decision(logID int64) (*entities.Decision, error)
	// Decisions is a page of the decisions about a person, and those about
	// the given profiles, newest first, and how many there are in all. A
	// decision about a group, an event or a channel is in its profile's,
	// not in the person's who made it.
	Decisions(personID int64, profileIDs []int64, limit, offset uint64) ([]*entities.Decision, uint64, error)
	// DecidedProfiles are the groups, events and channels with a decision
	// about them: those to ask whether the viewer administers.
	DecidedProfiles() ([]int64, error)

	// Add files an appeal. ErrAppealed when the decision has one.
	Add(appeal entities.Appeal) (int64, error)
	// Browse and Count are the appeals of a status, newest first, each
	// with its decision.
	Browse(status string, limit, offset uint64) ([]*entities.Appeal, error)
	Count(status string) (uint64, error)
	// Read is one appeal, with its decision.
	Read(id int64) (*entities.Appeal, error)
	// Reject and Accept answer an open appeal, and report whether this
	// call did.
	Reject(id, decidedBy int64, note string) (bool, error)
	Accept(id, decidedBy int64, note string) (bool, error)

	// OtherAdministrators is how many administrators and super
	// administrators there are besides one, on accounts that can be used.
	OtherAdministrators(exceptID int64) (int, error)
}

type appeals struct {
	db *sql.DB
}

func NewAppeals(db *sql.DB) AppealsInterface {
	return &appeals{db: db}
}

// decisionColumns is what scanDecision reads, in its order: the entry, then
// its appeal, which may be missing.
const decisionColumns = `
	m.id,
	m.actor_id,
	m.action,
	m.target_type,
	COALESCE(m.target_id, 0),
	m.target_name,
	COALESCE(m.subject_id, 0),
	COALESCE(m.details, ''),
	m.created_at,
	COALESCE(a.id, 0),
	COALESCE(a.person_id, 0),
	COALESCE(a.text, ''),
	COALESCE(a.status, ''),
	COALESCE(a.decided_by, 0),
	a.decided_at,
	COALESCE(a.note, ''),
	a.created_at`

const (
	selectDecision = `
		SELECT ` + decisionColumns + `
		  FROM moderation_log m
		  LEFT JOIN appeals a
		    ON a.log_id = m.id
		 WHERE m.id = ?
		   AND m.action IN (%s)`

	// Whose they are: the person's own, leaving out those about a profile
	// that is not a person, and the profiles'. %s are the actions, then the
	// profiles.
	selectDecisions = `
		SELECT ` + decisionColumns + `
		  FROM moderation_log m
		  LEFT JOIN appeals a
		    ON a.log_id = m.id
		 WHERE m.action IN (%s)
		   AND (
		         (m.subject_id = ?
		          AND (m.target_type NOT LIKE 'node.actor.%%' OR m.target_type = ?))
		         OR m.target_id IN (%s)
		       )
		 ORDER BY m.id DESC
		 LIMIT ? OFFSET ?`

	countDecisions = `
		SELECT COUNT(*)
		  FROM moderation_log m
		 WHERE m.action IN (%s)
		   AND (
		         (m.subject_id = ?
		          AND (m.target_type NOT LIKE 'node.actor.%%' OR m.target_type = ?))
		         OR m.target_id IN (%s)
		       )`

	selectDecidedProfiles = `
		SELECT DISTINCT target_id
		  FROM moderation_log
		 WHERE action IN (%s)
		   AND target_type LIKE 'node.actor.%%'
		   AND target_type <> ?
		   AND target_id IS NOT NULL`

	insertAppeal = `
		INSERT INTO appeals (
			log_id,
			person_id,
			text,
			status,
			created_at
		) VALUES (?, ?, ?, ?, NOW())`

	selectAppeals = `
		SELECT ` + decisionColumns + `
		  FROM appeals a
		  JOIN moderation_log m
		    ON m.id = a.log_id
		 WHERE a.status = ?
		 ORDER BY a.created_at DESC, a.id DESC
		 LIMIT ? OFFSET ?`

	countAppeals = `
		SELECT COUNT(*)
		  FROM appeals
		 WHERE status = ?`

	selectAppeal = `
		SELECT ` + decisionColumns + `
		  FROM appeals a
		  JOIN moderation_log m
		    ON m.id = a.log_id
		 WHERE a.id = ?`

	// Only an open one: two administrators answering at once, the second
	// finds it answered.
	answerAppeal = `
		UPDATE appeals
		   SET status     = ?,
		       decided_by = ?,
		       decided_at = NOW(),
		       note       = ?
		 WHERE id = ?
		   AND status = ?`

	// People's nodes only: every node has a person_type column, and a
	// stray value on another must not count (nodes_super_admin.go).
	countOtherAdministrators = `
		SELECT COUNT(*)
		  FROM nodes
		 WHERE type = ?
		   AND person_type IN (?, ?)
		   AND id <> ?
		   AND deleted_at IS NULL
		   AND enabled = 1`
)

// appealable are the actions that can be appealed, as placeholders and
// their arguments.
func appealable() (string, []any) {
	actions := moderation.AppealableActions()
	args := make([]any, 0, len(actions))
	for _, action := range actions {
		args = append(args, action)
	}
	return placeholders(len(actions)), args
}

func placeholders(n int) string {
	if n == 0 {
		return "NULL"
	}
	return "?" + strings.Repeat(", ?", n-1)
}

// scanDecision reads a row of decisionColumns: a decision, and its appeal
// when it has one.
func scanDecision(row scanner) (*entities.Decision, error) {
	d := &entities.Decision{}
	a := &entities.Appeal{}
	var appealedAt sql.NullTime
	if err := row.Scan(&d.ID, &d.ActorID, &d.Action, &d.TargetType, &d.TargetID, &d.TargetName,
		&d.SubjectID, &d.Details, &d.CreatedAt,
		&a.ID, &a.PersonID, &a.Text, &a.Status, &a.DecidedBy, &a.DecidedAt, &a.Note,
		&appealedAt); err != nil {
		return nil, err
	}
	if a.ID > 0 {
		a.LogID = d.ID
		a.CreatedAt = appealedAt.Time
		d.Appeal = a
	}
	return d, nil
}

// appealOf is the appeal of a row read with its decision.
func appealOf(d *entities.Decision) *entities.Appeal {
	a := d.Appeal
	d.Appeal = nil
	a.Decision = d
	return a
}

func (r *appeals) Decision(logID int64) (*entities.Decision, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	in, args := appealable()
	return scanDecision(r.db.QueryRowContext(ctx,
		strings.Replace(selectDecision, "%s", in, 1), append([]any{logID}, args...)...))
}

func (r *appeals) Decisions(personID int64, profileIDs []int64, limit, offset uint64) ([]*entities.Decision, uint64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	in, args := appealable()
	args = append(args, personID, libs_constants.NodeActorPersonEntityType)
	for _, id := range profileIDs {
		args = append(args, id)
	}
	profiles := placeholders(len(profileIDs))

	var total uint64
	if err := r.db.QueryRowContext(ctx, fill(countDecisions, in, profiles), args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.db.QueryContext(ctx, fill(selectDecisions, in, profiles), append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	list := []*entities.Decision{}
	for rows.Next() {
		d, err := scanDecision(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, d)
	}
	return list, total, rows.Err()
}

// fill puts the lists of placeholders in a query, in order, leaving the
// %% of a LIKE as one %.
func fill(query string, lists ...string) string {
	for _, list := range lists {
		query = strings.Replace(query, "%s", list, 1)
	}
	return strings.ReplaceAll(query, "%%", "%")
}

func (r *appeals) DecidedProfiles() ([]int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	in, args := appealable()
	rows, err := r.db.QueryContext(ctx, fill(selectDecidedProfiles, in),
		append(args, libs_constants.NodeActorPersonEntityType)...)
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

func (r *appeals) Add(appeal entities.Appeal) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	result, err := r.db.ExecContext(ctx, insertAppeal,
		appeal.LogID, appeal.PersonID, appeal.Text, constants.AppealStatusOpen)
	var dup *mysql.MySQLError
	if errors.As(err, &dup) && dup.Number == 1062 {
		return 0, ErrAppealed
	}
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (r *appeals) Browse(status string, limit, offset uint64) ([]*entities.Appeal, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	rows, err := r.db.QueryContext(ctx, selectAppeals, status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []*entities.Appeal{}
	for rows.Next() {
		d, err := scanDecision(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, appealOf(d))
	}
	return list, rows.Err()
}

func (r *appeals) Count(status string) (uint64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	var total uint64
	err := r.db.QueryRowContext(ctx, countAppeals, status).Scan(&total)
	return total, err
}

func (r *appeals) Read(id int64) (*entities.Appeal, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	d, err := scanDecision(r.db.QueryRowContext(ctx, selectAppeal, id))
	if err != nil {
		return nil, err
	}
	return appealOf(d), nil
}

func (r *appeals) Reject(id, decidedBy int64, note string) (bool, error) {
	return r.answer(id, decidedBy, note, constants.AppealStatusRejected)
}

func (r *appeals) Accept(id, decidedBy int64, note string) (bool, error) {
	return r.answer(id, decidedBy, note, constants.AppealStatusAccepted)
}

func (r *appeals) answer(id, decidedBy int64, note, status string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	result, err := r.db.ExecContext(ctx, answerAppeal,
		status, decidedBy, note, id, constants.AppealStatusOpen)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}

func (r *appeals) OtherAdministrators(exceptID int64) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	var count int
	err := r.db.QueryRowContext(ctx, countOtherAdministrators,
		libs_constants.NodeActorPersonEntityType,
		libs_constants.PersonTypeAdmin, libs_constants.PersonTypeSuperAdmin,
		exceptID,
	).Scan(&count)
	return count, err
}
