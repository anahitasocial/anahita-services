package bsky

import (
	"encoding/json"
	"testing"
)

// A profile is listed for anybody unless its owner asked Bluesky not to
// show it to people who are not signed in.
func TestPublic(t *testing.T) {
	cases := []struct {
		name string
		json string
		want bool
	}{
		{"no labels", `{"did":"did:plc:a"}`, true},
		{"other labels", `{"did":"did:plc:a","labels":[{"val":"porn"}]}`, true},
		{"asked not to be shown", `{"did":"did:plc:a","labels":[{"src":"did:plc:a","val":"!no-unauthenticated"}]}`, false},
	}
	for _, each := range cases {
		profile := &Profile{}
		if err := json.Unmarshal([]byte(each.json), profile); err != nil {
			t.Fatalf("%s: %v", each.name, err)
		}
		if got := Public(profile.Labels); got != each.want {
			t.Errorf("%s: Public = %v, want %v", each.name, got, each.want)
		}
	}
}
