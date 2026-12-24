package entities

import (
	"strings"
	"unicode/utf8"
)

// The most a moderation reason and a rule may hold, in characters: a
// report's details, and a rule's title.
const (
	ModerationReasonMax = 1000
	ModerationRuleMax   = 100
)

// Moderation is why an administrator did something to what is not theirs
// (roadmap row 158): a few words, the rule it breaks, or both. A request
// that does such a thing carries it in its body, `reason` and `rule`; it is
// kept in the moderation log, and whoever it was about reads it.
type Moderation struct {
	// Why, in a few words, up to 1,000 characters: what the person it is
	// about reads. Kept only from an administrator acting on what is not
	// theirs.
	Reason string `json:"reason"`
	// The rule it breaks, its title as the administrator read it, up to
	// 100 characters.
	Rule string `json:"rule"`
}

// Clean trims both, and says whether each is within its length.
func (m Moderation) Clean() (Moderation, bool) {
	m.Reason = strings.TrimSpace(m.Reason)
	m.Rule = strings.TrimSpace(m.Rule)
	ok := utf8.RuneCountInString(m.Reason) <= ModerationReasonMax &&
		utf8.RuneCountInString(m.Rule) <= ModerationRuleMax
	return m, ok
}

// Details is what goes in the moderation log's details: only what was said.
func (m Moderation) Details() map[string]any {
	details := map[string]any{}
	if m.Reason != "" {
		details["reason"] = m.Reason
	}
	if m.Rule != "" {
		details["rule"] = m.Rule
	}
	return details
}
