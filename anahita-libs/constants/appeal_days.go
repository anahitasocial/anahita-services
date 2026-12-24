package constants

import (
	"os"
	"strconv"
	"strings"
)

// How long a decision of the server's administrators can be appealed by
// whoever it is about (anahita-web roadmap row 158): twenty days unless the
// installation says otherwise in APPEAL_DAYS (the user, 2026-12-24). A post
// an administrator deleted is kept, turned off, as long, and then swept.
//
// One number for everything that says it or acts on it, as
// ACCOUNT_GRACE_DAYS is. Not stored with a decision, but each hold keeps
// the date it reached when it was made.
const (
	EnvAppealDays     = "APPEAL_DAYS"
	AppealDaysDefault = 20
)

// AppealDays is the days a decision can be appealed.
func AppealDays() int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(EnvAppealDays)))
	if err != nil || value <= 0 {
		return AppealDaysDefault
	}
	return value
}
