package repositories

import "database/sql"

type Repositories struct {
	Cases CasesInterface
	// What administrators do (roadmap row 232 of anahita-web).
	ModerationLog ModerationLogInterface
}

func NewRepositories(db *sql.DB) *Repositories {
	return &Repositories{
		Cases:         NewCases(db),
		ModerationLog: NewModerationLog(db),
	}
}
