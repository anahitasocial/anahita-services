package moderation

import (
	"encoding/json"
	"slices"
	"time"

	"anahita-libs/constants"

	"anahita-libs/data/entities"
)

// EntryType is an entry's type where it stands for a node would: the
// object of a notification that tells of a decision (roadmap row 158 of
// anahita-web).
const EntryType = "moderation-log"

// appealable are the decisions the person they were about may appeal
// (roadmap row 158 of anahita-web): a post taken down or given a warning, a
// profile disabled, deleted or archived. Removal as spam is not among them.
var appealable = map[string]bool{
	PostDeleted:     true,
	WarningSet:      true,
	ProfileDisabled: true,
	ProfileDeleted:  true,
	ProfileArchived: true,
}

// Appealable says whether an action is a decision that can be appealed.
func Appealable(action string) bool {
	return appealable[action]
}

// AppealableActions are the actions that can be appealed, in order.
func AppealableActions() []string {
	actions := make([]string, 0, len(appealable))
	for action := range appealable {
		actions = append(actions, action)
	}
	slices.Sort(actions)
	return actions
}

// AppealEndsAt is until when a decision made at a time can be appealed
// (APPEAL_DAYS).
func AppealEndsAt(decided time.Time) time.Time {
	return decided.AddDate(0, 0, constants.AppealDays())
}

// WhyOf is the reason and the rule kept in an entry's details, when the
// administrator gave them (roadmap row 158 of anahita-web).
func WhyOf(details string) entities.Moderation {
	var why entities.Moderation
	if details == "" || json.Unmarshal([]byte(details), &why) != nil {
		return entities.Moderation{}
	}
	return why
}
