package ap

import (
	"encoding/json"
	"testing"
)

// A post addressed to everybody only in `cc` is unlisted; in `to`, or in
// both, it is public (roadmap row 229 of anahita-web).
func TestAnUnlistedPost(t *testing.T) {
	for raw, want := range map[string]bool{
		`{"to":["https://www.w3.org/ns/activitystreams#Public"],"cc":["https://m.example/users/a/followers"]}`: false,
		`{"to":["https://m.example/users/a/followers"],"cc":["https://www.w3.org/ns/activitystreams#Public"]}`: true,
		`{"to":"https://m.example/users/a/followers","cc":"as:Public"}`:                                        true,
		`{"to":["Public"],"cc":["as:Public"]}`:                                                                 false,
		`{"to":["https://m.example/users/a/followers"]}`:                                                       false,
	} {
		var note ReceivedNote
		if err := json.Unmarshal([]byte(raw), &note); err != nil {
			t.Fatal(err)
		}
		if got := note.IsUnlisted(); got != want {
			t.Errorf("%s: %v", raw, got)
		}
		if want && !note.IsPublic() {
			t.Errorf("%s: unlisted and not public", raw)
		}
	}
}
