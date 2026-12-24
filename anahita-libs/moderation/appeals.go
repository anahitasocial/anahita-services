package moderation

import (
	"encoding/json"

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

// WhyOf is the reason and the rule kept in an entry's details, when the
// administrator gave them (roadmap row 158 of anahita-web).
func WhyOf(details string) entities.Moderation {
	var why entities.Moderation
	if details == "" || json.Unmarshal([]byte(details), &why) != nil {
		return entities.Moderation{}
	}
	return why
}
