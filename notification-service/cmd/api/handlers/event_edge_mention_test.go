package handlers

import (
	"fmt"
	"sort"
	"testing"

	"anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	an_services "anahita-libs/data/services"
	"anahita-libs/event"
	"notification/data/entities"
	"notification/data/repositories"
	"notification/data/services"
)

// Profiles by id, of their kinds.
type mentionActors struct {
	an_services.ActorsGRPCInterface
	kinds map[int64]string
}

func (a *mentionActors) Read(id int64, viewer *an_entities.Viewer) (*an_entities.AnahitaNode, error) {
	return &an_entities.AnahitaNode{ID: id, Type: a.kinds[id]}, nil
}

// The graph: the post, and who may not see it.
type mentionGraph struct {
	an_services.GraphNodeGRPCInterface
	post   *an_entities.AnahitaNode
	hidden map[int64]bool
}

func (g *mentionGraph) Read(id int64) (*an_entities.AnahitaNode, error) {
	return g.post, nil
}

func (g *mentionGraph) FilterVisible(ids []int64, viewer *an_entities.Viewer) ([]int64, error) {
	if g.hidden[viewer.ID] {
		return []int64{}, nil
	}
	return ids, nil
}

// What was made, and what was asked to be taken away.
type mentionNotifications struct {
	keptNotifications
	deleted []*entities.Notification
}

func (m *mentionNotifications) Delete(n *entities.Notification) error {
	m.deleted = append(m.deleted, n)
	return nil
}

// THE RULE THIS GUARDS (roadmap row 199): a channel, a group or an event
// named in a post tells whoever looks after it, its admins or an event's
// hosts, as "mentioned it"; never the author, nor an admin who may not see
// the post. A person named is told as before; somebody elsewhere is not.
// Taken out in an edit, the news goes from everybody told.
func TestAMentionOfWhatSomebodyLooksAfterTellsThem(t *testing.T) {
	const (
		naomi, amos, holden, drummer, alex = 1, 2, 3, 4, 5
		rocinante, tycho, party, faraway   = 60, 61, 62, 63
		post                               = 50
	)
	kinds := map[int64]string{
		naomi: constants.NodeActorPersonEntityType, amos: constants.NodeActorPersonEntityType,
		rocinante: constants.NodeActorGroupEntityType, tycho: constants.NodeActorChannelEntityType,
		party: constants.NodeActorEventEntityType, faraway: constants.NodeActorActivityPubPersonEntityType,
	}
	world := func(rootID int64) (*eventHandler, *mentionNotifications) {
		kept := &mentionNotifications{}
		return &eventHandler{Env: &Env{
			Srv: &services.Services{
				ActorsGRPC: &mentionActors{kinds: kinds},
				GraphNodeGRPC: &mentionGraph{
					post:   &an_entities.AnahitaNode{ID: post, RootID: rootID, Type: constants.NodeMediumNoteEntityType},
					hidden: map[int64]bool{alex: true},
				},
				SocialgraphGRPC: &whoseRelations{},
				// Naomi, who wrote it, is among the group's admins.
				ActorAdminsGRPC: &whoseAdmins{of: map[int64][]int64{
					rocinante: {holden, naomi}, tycho: {drummer, alex}, party: {amos},
				}},
			},
			Repos: &repositories.Repositories{Notifications: kept},
		}}, kept
	}
	told := func(kept *mentionNotifications) []string {
		var got []string
		for _, n := range kept.made {
			got = append(got, fmt.Sprint(n.Type, " to ", n.RecipientID, " of ", n.Target.ID))
		}
		sort.Strings(got)
		return got
	}

	h, kept := world(0)
	for _, named := range []int64{amos, rocinante, tycho, party, faraway} {
		payload := &event.EventPayload{SourceService: "actor-service", SubjectID: naomi, ObjectID: post, TargetID: named}
		if err := h.eventFormatEdgeMentionAdded(payload); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		fmt.Sprint("actor_mention to ", amos, " of ", amos),
		fmt.Sprint("profile_mention to ", holden, " of ", rocinante),
		fmt.Sprint("profile_mention to ", drummer, " of ", tycho),
		fmt.Sprint("profile_mention to ", amos, " of ", party),
	}
	got := told(kept)
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("told %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("told %v, want %v", got, want)
			break
		}
	}

	// In a reply, the kind for a reply.
	h, kept = world(post - 1)
	if err := h.eventFormatEdgeMentionAdded(&event.EventPayload{SourceService: "actor-service", SubjectID: naomi, ObjectID: post, TargetID: party}); err != nil {
		t.Fatal(err)
	}
	if len(kept.made) != 1 || kept.made[0].Type != NotificationTypeProfileMentionReply {
		t.Errorf("in a reply: %+v", kept.made)
	}

	// Taken out: every kind, from whoever was told.
	h, kept = world(0)
	if err := h.eventFormatEdgeMentionDeleted(&event.EventPayload{SourceService: "actor-service", SubjectID: naomi, ObjectID: post, TargetID: rocinante}); err != nil {
		t.Fatal(err)
	}
	if len(kept.deleted) != len(mentionKinds) {
		t.Fatalf("asked to take away %d kinds, want %d", len(kept.deleted), len(mentionKinds))
	}
	for _, n := range kept.deleted {
		if n.RecipientID != 0 || n.Target.ID != rocinante || n.Subject.ID != naomi || n.Object.ID != post {
			t.Errorf("taken away %+v", n)
		}
	}
}
