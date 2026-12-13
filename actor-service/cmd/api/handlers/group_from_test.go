package handlers

import (
	"reflect"
	"testing"

	"actor/constants"

	an_constants "anahita-libs/constants"
)

// Groups are listed from here, from other servers or both; channels and
// events have no counterpart elsewhere and are listed as they are here.
func TestGroupTypesFrom(t *testing.T) {
	groups := &groupHandler{nodeType: constants.NodeActorGroupType}
	channels := &groupHandler{nodeType: an_constants.NodeActorChannelEntityType}
	remote := an_constants.NodeActorActivityPubGroupEntityType

	for _, tc := range []struct {
		name    string
		handler *groupHandler
		from    string
		want    []string
	}{
		{"groups, nothing asked", groups, "", []string{constants.NodeActorGroupType}},
		{"groups here", groups, "local", []string{constants.NodeActorGroupType}},
		{"groups elsewhere", groups, "remote", []string{remote}},
		{"groups everywhere", groups, "all", []string{constants.NodeActorGroupType, remote}},
		{"channels everywhere", channels, "all", []string{an_constants.NodeActorChannelEntityType}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.handler.typesFrom(tc.from); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("typesFrom(%q) = %v, want %v", tc.from, got, tc.want)
			}
		})
	}
}
