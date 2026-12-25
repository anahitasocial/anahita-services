package repositories

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"message/constants"
)

// SettingsInterface keeps who may message each person.
type SettingsInterface interface {
	// Allow is a person's choice; the default when they made none.
	Allow(ctx context.Context, personID int64) (string, error)
	// Allows is several people's choices at once.
	Allows(ctx context.Context, personIDs []int64) (map[int64]string, error)
	// Edit records a person's choice.
	Edit(ctx context.Context, personID int64, allow string) error
	// Delete forgets a person's choice, when they are gone.
	Delete(ctx context.Context, personID int64) error
}

type settings struct {
	db *sql.DB
}

func NewSettings(db *sql.DB) SettingsInterface {
	return &settings{db: db}
}

const selectAllows = `
	SELECT
		person_id,
		allow
	FROM message_settings
	WHERE person_id IN (%s)`

func (r *settings) Allows(ctx context.Context, personIDs []int64) (map[int64]string, error) {
	allows := map[int64]string{}
	personIDs = unique(personIDs)
	for _, id := range personIDs {
		allows[id] = constants.AllowDefault
	}
	if len(personIDs) == 0 {
		return allows, nil
	}
	args := make([]any, 0, len(personIDs))
	for _, id := range personIDs {
		args = append(args, id)
	}
	rows, err := r.db.QueryContext(ctx, strings.Replace(selectAllows, "%s", placeholders(len(personIDs)), 1), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var allow string
		if err := rows.Scan(&id, &allow); err != nil {
			return nil, err
		}
		allows[id] = allow
	}
	return allows, rows.Err()
}

func (r *settings) Allow(ctx context.Context, personID int64) (string, error) {
	allows, err := r.Allows(ctx, []int64{personID})
	if err != nil {
		return "", err
	}
	return allows[personID], nil
}

const upsertAllow = `
	INSERT INTO message_settings
		(person_id, allow, updated_at)
	VALUES
		(?, ?, ?)
	ON DUPLICATE KEY UPDATE
		allow = VALUES(allow),
		updated_at = VALUES(updated_at)`

func (r *settings) Edit(ctx context.Context, personID int64, allow string) error {
	_, err := r.db.ExecContext(ctx, upsertAllow, personID, allow, time.Now().UTC())
	return err
}

const deleteAllow = `
	DELETE FROM message_settings
	WHERE person_id = ?`

func (r *settings) Delete(ctx context.Context, personID int64) error {
	_, err := r.db.ExecContext(ctx, deleteAllow, personID)
	return err
}
