package repositories

import (
	"database/sql"

	"anahita-libs/moderation"
)

// ModerationLogInterface is the moderation log (roadmap row 232 of
// anahita-web): what administrators do, kept for good.
type ModerationLogInterface interface {
	// Log keeps an entry once the change it records has succeeded.
	Log(entry moderation.Entry)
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
