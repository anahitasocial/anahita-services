package handlers

import (
	"testing"

	"anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	"anahita-libs/event"
	"anahita-libs/moderation"

	"notification/data/entities"
	"notification/data/repositories"
	"notification/data/services"
)

// WHAT THIS GUARDS (roadmap row 158 of anahita-web): a decision is told to
// the person it is about, or to a group's admins but the administrator who
// decided; nobody on another server is told; and its object is the entry in
// the moderation log, which no node's deletion takes away.
func TestADecisionIsToldToWhoeverItIsAbout(t *testing.T) {
	const (
		sheppard, mckay, weir = 1, 2, 3
		atlantis, remote      = 50, 60
		post, entry           = 900, 7
	)
	group := "node.actor.group-service.group.v1"
	actors := &mentionActors{kinds: map[int64]string{
		sheppard: constants.NodeActorPersonEntityType,
		atlantis: group,
	}}
	tell := func(p *event.EventPayload) []*entities.Notification {
		t.Helper()
		kept := &keptNotifications{}
		h := &eventHandler{Env: &Env{
			Srv: &services.Services{
				SocialgraphGRPC: &mutingRelations{},
				ActorsGRPC:      &remoteActors{mentionActors: actors, remote: remote},
				ActorAdminsGRPC: &whoseAdmins{of: map[int64][]int64{atlantis: {mckay, weir}}},
			},
			Repos: &repositories.Repositories{Notifications: kept},
		}}
		p.Name = event.EventModerationDecided
		p.SourceService = "text-service"
		p.ObjectType = moderation.EntryType
		if err := h.HandleEvents(p); err != nil {
			t.Fatal(err)
		}
		return kept.made
	}

	// A post taken down: its author.
	made := tell(&event.EventPayload{ObjectID: entry, SubjectID: sheppard,
		TargetID: post, TargetType: "node.medium.text-service.note.v1", ViewerID: weir})
	if len(made) != 1 || made[0].RecipientID != sheppard || made[0].Type != NotificationTypeModerated ||
		made[0].Object.ID != entry || made[0].Object.Type != moderation.EntryType || made[0].Subject.ID != sheppard {
		t.Fatalf("a post's author: %+v", made)
	}

	// A group archived: its admins, not the administrator who decided.
	made = tell(&event.EventPayload{ObjectID: entry, SubjectID: mckay,
		TargetID: atlantis, TargetType: group, ViewerID: weir})
	if len(made) != 1 || made[0].RecipientID != mckay || made[0].Subject.ID != atlantis {
		t.Fatalf("a group's admins: %+v", made)
	}

	// Somebody on another server: nobody.
	if made = tell(&event.EventPayload{ObjectID: entry, SubjectID: remote,
		TargetID: post, TargetType: "node.medium.text-service.note.v1", ViewerID: weir}); len(made) != 0 {
		t.Fatalf("somebody elsewhere: %+v", made)
	}
}

// A decision is not a node: it is not asked about as one.
func TestADecisionIsNoNode(t *testing.T) {
	decided := &entities.Notification{
		Subject: &an_entities.AnahitaNode{ID: 1},
		Object:  &an_entities.AnahitaNode{ID: 7, Type: moderation.EntryType},
		Target:  &an_entities.AnahitaNode{ID: 1},
	}
	for _, id := range collectRelationNodeIDs([]*entities.Notification{decided}) {
		if id == 7 {
			t.Fatal("the entry's id was asked of the graph")
		}
	}
}

type remoteActors struct {
	*mentionActors
	remote int64
}

func (a *remoteActors) Read(id int64, viewer *an_entities.Viewer) (*an_entities.AnahitaNode, error) {
	node, _ := a.mentionActors.Read(id, viewer)
	if id == a.remote {
		node.Type = constants.NodeActorActivityPubPersonEntityType
		node.URI = "https://social.example/users/vala"
	}
	return node, nil
}

// An appeal's answer is told to whoever appealed, about the profile the
// decision was about, and never to the administrator who answered.
func TestAnAppealsAnswerIsToldToWhoeverAppealed(t *testing.T) {
	const (
		sheppard, mckay, weir = 1, 2, 3
		atlantis, entry       = 50, 7
	)
	group := "node.actor.group-service.group.v1"
	actors := &mentionActors{kinds: map[int64]string{
		sheppard: constants.NodeActorPersonEntityType,
		mckay:    constants.NodeActorPersonEntityType,
		atlantis: group,
	}}
	tell := func(p *event.EventPayload) []*entities.Notification {
		t.Helper()
		kept := &keptNotifications{}
		h := &eventHandler{Env: &Env{
			Srv: &services.Services{
				SocialgraphGRPC: &mutingRelations{},
				ActorsGRPC:      &remoteActors{mentionActors: actors},
			},
			Repos: &repositories.Repositories{Notifications: kept},
		}}
		p.Name = event.EventAppealAnswered
		p.SourceService = "abuse-report-service"
		p.ObjectType = moderation.TargetAppeal
		p.ObjectID = 4
		if err := h.HandleEvents(p); err != nil {
			t.Fatal(err)
		}
		return kept.made
	}

	made := tell(&event.EventPayload{SubjectID: sheppard, ModerationID: entry,
		TargetID: 900, TargetType: "node.medium.text-service.note.v1", ViewerID: weir})
	if len(made) != 1 || made[0].RecipientID != sheppard || made[0].Type != NotificationTypeAppealAnswered ||
		made[0].Object.ID != entry || made[0].Object.Type != moderation.EntryType || made[0].Subject.ID != sheppard {
		t.Fatalf("a post's author: %+v", made)
	}

	made = tell(&event.EventPayload{SubjectID: mckay, ModerationID: entry,
		TargetID: atlantis, TargetType: group, ViewerID: weir})
	if len(made) != 1 || made[0].RecipientID != mckay || made[0].Subject.ID != atlantis {
		t.Fatalf("a group's admin: %+v", made)
	}

	if made = tell(&event.EventPayload{SubjectID: weir, ModerationID: entry,
		TargetID: 900, TargetType: "node.medium.text-service.note.v1", ViewerID: weir}); len(made) != 0 {
		t.Fatalf("the administrator who answered: %+v", made)
	}
}
