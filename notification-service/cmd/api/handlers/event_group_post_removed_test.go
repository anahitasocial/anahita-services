package handlers

import (
	"testing"

	"anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	"anahita-libs/event"
	"anahita-libs/moderation"

	notification_constants "notification/constants"
	"notification/data/entities"
	"notification/data/repositories"
	"notification/data/services"
)

// WHAT THIS GUARDS (roadmap row 158 of anahita-web, item 9): a group's
// removal is told to the author when they are here, never to the admin who
// removed it nor to somebody on another server; its object is the removal,
// which no node's deletion takes away, under the removals choice.
func TestARemovalIsToldToItsAuthor(t *testing.T) {
	const (
		ezri, julian  = 1, 2
		bajor, remote = 50, 60
		removal       = 7
	)
	group := "node.actor.group-service.group.v1"
	actors := &mentionActors{kinds: map[int64]string{
		ezri:   constants.NodeActorPersonEntityType,
		julian: constants.NodeActorPersonEntityType,
		bajor:  group,
	}}
	tell := func(p *event.EventPayload) []*entities.Notification {
		t.Helper()
		kept := &keptNotifications{}
		h := &eventHandler{Env: &Env{
			Srv: &services.Services{
				SocialgraphGRPC: &mutingRelations{},
				ActorsGRPC:      &remoteActors{mentionActors: actors, remote: remote},
			},
			Repos: &repositories.Repositories{Notifications: kept},
		}}
		p.Name = event.EventGroupPostRemoved
		p.SourceService = "graph-grpc-service"
		p.ObjectID = removal
		p.ObjectType = moderation.GroupRemovalType
		p.TargetID = bajor
		p.TargetType = group
		if err := h.HandleEvents(p); err != nil {
			t.Fatal(err)
		}
		return kept.made
	}

	made := tell(&event.EventPayload{SubjectID: ezri, ViewerID: julian})
	if len(made) != 1 || made[0].RecipientID != ezri || made[0].Type != NotificationTypeRemovedByGroup ||
		made[0].Object.ID != removal || made[0].Object.Type != moderation.GroupRemovalType ||
		made[0].Subject.ID != bajor || made[0].Target.ID != bajor {
		t.Fatalf("its author: %+v", made)
	}
	if made := tell(&event.EventPayload{SubjectID: julian, ViewerID: julian}); len(made) != 0 {
		t.Fatalf("the admin who removed it: %+v", made)
	}
	if made := tell(&event.EventPayload{SubjectID: remote, ViewerID: julian}); len(made) != 0 {
		t.Fatalf("somebody elsewhere: %+v", made)
	}
	if notification_constants.TopicOf(NotificationTypeRemovedByGroup) != notification_constants.TopicRemovals {
		t.Fatal("removed_by_group is not under removals")
	}
}

// A removal is not a node: it is not asked about as one.
func TestARemovalIsNoNode(t *testing.T) {
	removed := &entities.Notification{
		Subject: &an_entities.AnahitaNode{ID: 50},
		Object:  &an_entities.AnahitaNode{ID: 7, Type: moderation.GroupRemovalType},
		Target:  &an_entities.AnahitaNode{ID: 50},
	}
	for _, id := range collectRelationNodeIDs([]*entities.Notification{removed}) {
		if id == 7 {
			t.Fatal("the removal's id was asked of the graph")
		}
	}
}
