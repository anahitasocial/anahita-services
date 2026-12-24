package repositories

import (
	"context"
	"database/sql"
	"strings"
	"time"

	an_const "anahita-libs/constants"
	"anahita-libs/moderation"
	"notification/data/entities"
)

// DecisionInterface reads the decisions notifications tell of, from the
// moderation log (anahita-libs/moderation), which the services write.
type DecisionInterface interface {
	// Read answers the decisions with these ids, by id; one that is not
	// there is left out.
	Read(ids []int64) (map[int64]*entities.Decision, error)
}

// NewDecision makes the decisions' repository.
func NewDecision(db *sql.DB) DecisionInterface {
	return &Decision{db: db, dbTimeout: an_const.DBTimeout}
}

// Decision reads the moderation log.
type Decision struct {
	db        *sql.DB
	dbTimeout time.Duration
}

// With its appeal's answer, from abuse-report-service's table: nothing
// when there is none.
const readDecisions = `
SELECT m.id, m.action, m.target_type, COALESCE(m.target_id, 0), m.target_name, m.details, m.created_at,
       COALESCE(a.status, ''), COALESCE(a.note, '')
FROM moderation_log m
LEFT JOIN appeals a ON a.log_id = m.id
WHERE m.id IN (%s)`

// Read answers the decisions with these ids.
func (repo *Decision) Read(ids []int64) (map[int64]*entities.Decision, error) {
	found := map[int64]*entities.Decision{}
	if len(ids) == 0 {
		return found, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	rows, err := repo.db.QueryContext(ctx, strings.Replace(readDecisions, "%s", marks, 1), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			decision = &entities.Decision{}
			details  sql.NullString
		)
		if err := rows.Scan(&decision.ID, &decision.Action, &decision.TargetType,
			&decision.TargetID, &decision.TargetName, &details, &decision.CreatedAt,
			&decision.AppealStatus, &decision.AppealNote); err != nil {
			return nil, err
		}
		why := moderation.WhyOf(details.String)
		decision.Reason, decision.Rule = why.Reason, why.Rule
		found[decision.ID] = decision
	}
	return found, rows.Err()
}
