package repositories

import "testing"

// Only a list of actors from here and from other servers together is
// ordered with those here first; a list of either keeps the order asked
// for alone.
func TestMixesLocalAndRemote(t *testing.T) {
	for _, tc := range []struct {
		name  string
		types []string
		want  bool
	}{
		{"people here", []string{"node.actor.person-service.person.v1"}, false},
		{"people elsewhere", []string{
			"node.actor.activitypub-service.person.v1",
			"node.actor.atproto-service.person.v1",
		}, false},
		{"people everywhere", []string{
			"node.actor.person-service.person.v1",
			"node.actor.activitypub-service.person.v1",
			"node.actor.atproto-service.person.v1",
		}, true},
		{"groups everywhere", []string{
			"node.actor.group-service.group.v1",
			"node.actor.activitypub-service.group.v1",
		}, true},
		{"nothing", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := mixesLocalAndRemote(tc.types); got != tc.want {
				t.Errorf("mixesLocalAndRemote(%v) = %v, want %v", tc.types, got, tc.want)
			}
		})
	}
}
