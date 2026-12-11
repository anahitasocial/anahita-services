package handlers

import (
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// A post made here may be owned by a group of another server, which its
// followers here post in, and never by a person there (roadmap row 73).
func TestAPostHereIsOwnedByNoPersonOfAnotherServer(t *testing.T) {
	for ownerType, allowed := range map[string]bool{
		constants.NodeActorPersonEntityType:            true,
		constants.NodeActorGroupEntityType:             true,
		constants.NodeActorActivityPubGroupEntityType:  true,
		constants.NodeActorActivityPubPersonEntityType: false,
		constants.NodeActorATProtoPersonEntityType:     false,
	} {
		node := &entities.AnahitaNode{OwnerType: ownerType}
		if err := refuseRemoteOwner(node); (err == nil) != allowed {
			t.Errorf("%s: %v, want allowed %v", ownerType, err, allowed)
		}
	}
	// A reply is its writer's, wherever its thread is.
	reply := &entities.AnahitaNode{OwnerType: constants.NodeActorActivityPubPersonEntityType, ParentID: 9}
	if err := refuseRemoteOwner(reply); err != nil {
		t.Errorf("a reply: %v", err)
	}
}
