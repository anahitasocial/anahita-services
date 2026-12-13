package repositories

import (
	"strings"
	"testing"

	an_const "anahita-libs/constants"

	"recommendation/constants"
)

// People, groups and events from other servers can be suggested, those
// from the fediverse only to somebody on the fediverse; channels are this
// server's own (the user, 2026-12-12).
func TestEligibleElsewhere(t *testing.T) {
	for _, tc := range []struct {
		kind string
		want []string
	}{
		{constants.KindPerson, []string{an_const.NodeActorATProtoPersonEntityType, an_const.NodeActorActivityPubPersonEntityType}},
		{constants.KindGroup, []string{an_const.NodeActorActivityPubGroupEntityType}},
		{constants.KindEvent, []string{an_const.NodeActorActivityPubEventEntityType}},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			clause := eligibleFor(tc.kind, 42)
			for _, each := range tc.want {
				if !strings.Contains(clause, each) {
					t.Errorf("%s: %s is not eligible", tc.kind, each)
				}
			}
			if !strings.Contains(clause, "me.person_id = 42") {
				t.Errorf("%s: whether the viewer is on the fediverse is not asked", tc.kind)
			}
			if strings.Contains(clause, "{{") {
				t.Errorf("%s: a placeholder is left: %s", tc.kind, clause)
			}
		})
	}

	if clause := eligibleFor(constants.KindChannel, 42); strings.Contains(clause, "-service.") && strings.Contains(clause, "activitypub") {
		t.Errorf("channel: one from elsewhere is eligible")
	}
}
