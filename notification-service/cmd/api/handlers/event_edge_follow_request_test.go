package handlers

import (
	"testing"

	"anahita-libs/event"

	"notification/data/repositories"
	"notification/data/services"
)

// WHAT THIS GUARDS: somebody here who followed, or asked to follow, a
// profile on another server is told when it says no, so that they do not
// go on thinking they follow it.
func TestAFollowerIsToldOfANo(t *testing.T) {
	const amos, photography = 1, 300
	kept := &keptNotifications{}
	h := &eventHandler{Env: &Env{
		Srv:   &services.Services{SocialgraphGRPC: &mutingRelations{}},
		Repos: &repositories.Repositories{Notifications: kept},
	}}

	if err := h.HandleEvents(&event.EventPayload{
		Name:          "edge.follow-request.activitypub-service.declined.v1",
		SourceService: "activitypub-service",
		ObjectID:      amos, ObjectType: "node.actor.person.v1",
		TargetID: photography, TargetType: "node.actor.activitypub-service.group.v1",
		ViewerID: amos,
	}); err != nil {
		t.Fatal(err)
	}

	if len(kept.made) != 1 {
		t.Fatalf("told %d times, want 1", len(kept.made))
	}
	n := kept.made[0]
	if n.Type != NotificationTypeActorFollowRequestDecline || n.RecipientID != amos ||
		n.Subject.ID != photography || n.Target.ID != photography {
		t.Errorf("%+v", n)
	}
}
