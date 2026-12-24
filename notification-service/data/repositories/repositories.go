package repositories

import (
	"database/sql"
)

func NewRepositories(db *sql.DB) *Repositories {
	return &Repositories{
		Notifications: NewNotification(db),
		Decisions:     NewDecision(db),
	}
}

type Repositories struct {
	Notifications NotificationInterface
	// Decisions are what the administrators decided, that notifications
	// tell of (roadmap row 158 of anahita-web).
	Decisions DecisionInterface
}
