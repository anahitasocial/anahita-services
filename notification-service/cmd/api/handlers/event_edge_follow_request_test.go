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

// WHAT THIS GUARDS: followers brought in at once from Bluesky, hundreds of
// them, are not each told of: the person asked for them, and a line for
// each would bury the rest of what they are told.
func TestFollowersBroughtInAreNotEachToldOf(t *testing.T) {
	const ana, bob = 1, 400
	kept := &keptNotifications{}
	h := &eventHandler{Env: &Env{
		Srv:   &services.Services{SocialgraphGRPC: &mutingRelations{}},
		Repos: &repositories.Repositories{Notifications: kept},
	}}

	if err := h.HandleEvents(&event.EventPayload{
		Name:          "edge.follow.socialgraph.added.v1",
		SourceService: "graph-grpc-service",
		ObjectID:      bob, ObjectType: "node.actor.atproto-service.person.v1",
		TargetID: ana, TargetType: "node.actor.person.v1",
		ViewerID: bob,
		Quiet:    true,
	}); err != nil {
		t.Fatal(err)
	}
	if len(kept.made) != 0 {
		t.Errorf("told %d times, want none", len(kept.made))
	}
}

// WHAT THIS GUARDS: whoever asked for an import from Bluesky, which takes
// minutes and may outlast their visit to the page, is told when it ends,
// once; a channel's import tells the admin who asked, not every admin.
func TestAnImportFromBlueskyEndingIsToldToItsAsker(t *testing.T) {
	const ana, garden = 1, 900
	kept := &keptNotifications{}
	h := &eventHandler{Env: &Env{
		Srv:   &services.Services{SocialgraphGRPC: &mutingRelations{}, ActorsGRPC: &fakeActors{}},
		Repos: &repositories.Repositories{Notifications: kept},
	}}

	for _, name := range []string{event.EventBlueskyFollowersImported, event.EventBlueskyFollowsImported} {
		if err := h.HandleEvents(&event.EventPayload{
			Name: name, SourceService: "atproto-service",
			SubjectID: garden, ObjectID: garden, TargetID: garden, ViewerID: ana,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if len(kept.made) != 2 {
		t.Fatalf("told %d times, want 2", len(kept.made))
	}
	if n := kept.made[0]; n.Type != NotificationTypeBlueskyFollowersImported || n.RecipientID != ana || n.Target.ID != garden {
		t.Errorf("%+v", n)
	}
	if n := kept.made[1]; n.Type != NotificationTypeBlueskyFollowsImported {
		t.Errorf("%+v", n)
	}
}
