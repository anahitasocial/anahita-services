package repositories

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"message/constants"
)

// Setting is one person's choices: who may message them, and whether
// their messages go in other people's downloads.
type Setting struct {
	Allow       string
	InDownloads bool
}

// SettingsInterface keeps who may message each person, and whether their
// messages go in other people's downloads.
type SettingsInterface interface {
	// Allow is a person's choice; the default when they made none.
	Allow(ctx context.Context, personID int64) (string, error)
	// Allows is several people's choices at once.
	Allows(ctx context.Context, personIDs []int64) (map[int64]string, error)
	// Read is a person's choices; the defaults when they made none.
	Read(ctx context.Context, personID int64) (Setting, error)
	// InDownloads is, of these people, who let their messages go in other
	// people's downloads: nobody, unless they said so.
	InDownloads(ctx context.Context, personIDs []int64) (map[int64]bool, error)
	// Edit records a person's choices.
	Edit(ctx context.Context, personID int64, setting Setting) error
	// Delete forgets a person's choice, when they are gone.
	Delete(ctx context.Context, personID int64) error
}

type settings struct {
	db *sql.DB
}

func NewSettings(db *sql.DB) SettingsInterface {
	return &settings{db: db}
}

const selectSettings = `
	SELECT
		person_id,
		allow,
		in_downloads
	FROM message_settings
	WHERE person_id IN (%s)`

// read is these people's choices, the defaults for those who made none.
func (r *settings) read(ctx context.Context, personIDs []int64) (map[int64]Setting, error) {
	found := map[int64]Setting{}
	personIDs = unique(personIDs)
	for _, id := range personIDs {
		found[id] = Setting{Allow: constants.AllowDefault}
	}
	if len(personIDs) == 0 {
		return found, nil
	}
	args := make([]any, 0, len(personIDs))
	for _, id := range personIDs {
		args = append(args, id)
	}
	rows, err := r.db.QueryContext(ctx, strings.Replace(selectSettings, "%s", placeholders(len(personIDs)), 1), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var setting Setting
		if err := rows.Scan(&id, &setting.Allow, &setting.InDownloads); err != nil {
			return nil, err
		}
		found[id] = setting
	}
	return found, rows.Err()
}

func (r *settings) Allows(ctx context.Context, personIDs []int64) (map[int64]string, error) {
	found, err := r.read(ctx, personIDs)
	if err != nil {
		return nil, err
	}
	allows := make(map[int64]string, len(found))
	for id, setting := range found {
		allows[id] = setting.Allow
	}
	return allows, nil
}

func (r *settings) InDownloads(ctx context.Context, personIDs []int64) (map[int64]bool, error) {
	found, err := r.read(ctx, personIDs)
	if err != nil {
		return nil, err
	}
	in := make(map[int64]bool, len(found))
	for id, setting := range found {
		in[id] = setting.InDownloads
	}
	return in, nil
}

func (r *settings) Read(ctx context.Context, personID int64) (Setting, error) {
	found, err := r.read(ctx, []int64{personID})
	if err != nil {
		return Setting{}, err
	}
	return found[personID], nil
}

func (r *settings) Allow(ctx context.Context, personID int64) (string, error) {
	allows, err := r.Allows(ctx, []int64{personID})
	if err != nil {
		return "", err
	}
	return allows[personID], nil
}

const upsertSetting = `
	INSERT INTO message_settings
		(person_id, allow, in_downloads, updated_at)
	VALUES
		(?, ?, ?, ?)
	ON DUPLICATE KEY UPDATE
		allow = VALUES(allow),
		in_downloads = VALUES(in_downloads),
		updated_at = VALUES(updated_at)`

func (r *settings) Edit(ctx context.Context, personID int64, setting Setting) error {
	_, err := r.db.ExecContext(ctx, upsertSetting, personID, setting.Allow, setting.InDownloads, time.Now().UTC())
	return err
}

const deleteAllow = `
	DELETE FROM message_settings
	WHERE person_id = ?`

func (r *settings) Delete(ctx context.Context, personID int64) error {
	_, err := r.db.ExecContext(ctx, deleteAllow, personID)
	return err
}
