package ap

import (
	"encoding/json"
	"strings"
	"testing"
)

// A profile always says its name and its summary, empty or not: Pixelfed
// takes a profile's Update only with both in it, and keeps what it knew
// otherwise.
func TestAProfileAlwaysSaysItsNameAndSummary(t *testing.T) {
	out, _ := json.Marshal(&Actor{ID: "https://api.example.org/ap/users/a", Type: "Person"})
	for _, said := range []string{`"name":""`, `"summary":""`} {
		if !strings.Contains(string(out), said) {
			t.Errorf("%s is not in %s", said, out)
		}
	}
}
