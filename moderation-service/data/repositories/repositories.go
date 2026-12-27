package repositories

import "database/sql"

type Repositories struct {
	Cases CasesInterface
	// Appeals of the administrators' decisions (roadmap row 158 of
	// anahita-web).
	Appeals AppealsInterface
	// What administrators do (roadmap row 232 of anahita-web).
	ModerationLog ModerationLogInterface
}

func NewRepositories(db *sql.DB) *Repositories {
	return &Repositories{
		Cases:         NewCases(db),
		Appeals:       NewAppeals(db),
		ModerationLog: NewModerationLog(db),
	}
}
