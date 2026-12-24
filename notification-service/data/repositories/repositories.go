package repositories

import (
	"database/sql"
)

func NewRepositories(db *sql.DB) *Repositories {
	return &Repositories{
		Notifications: NewNotification(db),
		Decisions:     NewDecision(db),
		GroupRemovals: NewGroupRemoval(db),
	}
}

type Repositories struct {
	Notifications NotificationInterface
	// Decisions are what the administrators decided, that notifications
	// tell of (roadmap row 158 of anahita-web).
	Decisions DecisionInterface
	// GroupRemovals are what a group's admins removed that the reader
	// wrote, that removed_by_group tells of (row 158, item 9).
	GroupRemovals GroupRemovalInterface
}
