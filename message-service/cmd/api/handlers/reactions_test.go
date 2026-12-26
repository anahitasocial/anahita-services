package handlers

import "testing"

// WHAT THIS GUARDS: a reaction is one emoji, as a keyboard or a picker
// gives it, joined ones and flags too; never words, nor a row of them.
func TestIsEmoji(t *testing.T) {
	yes := []string{"❤️", "👍", "👍🏽", "😂", "👀", "😭", "👨‍👩‍👧", "🇨🇦", "🏴󠁧󠁢󠁳󠁣󠁴󠁿", "1️⃣", "#️⃣"}
	no := []string{"", "a", "ok", "1", "👍 ", "👍a", "<b>", "😂😂😂😂😂😂😂😂😂", "\u200d"}
	for _, s := range yes {
		if !IsEmoji(s) {
			t.Errorf("%q should be one emoji", s)
		}
	}
	for _, s := range no {
		if IsEmoji(s) {
			t.Errorf("%q should not", s)
		}
	}
}
