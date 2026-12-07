package handlers

import (
	"testing"

	"anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	an_services "anahita-libs/data/services"
	"anahita-libs/event"
	"notification/data/repositories"
	"notification/data/services"
)

// The graph: nodes by id, and who may not see which.
type itemGraph struct {
	an_services.GraphNodeGRPCInterface
	nodes  map[int64]*an_entities.AnahitaNode
	hidden map[int64]map[int64]bool
}

func (g *itemGraph) Read(id int64) (*an_entities.AnahitaNode, error) {
	if node, ok := g.nodes[id]; ok {
		return node, nil
	}
	return &an_entities.AnahitaNode{}, nil
}

func (g *itemGraph) FilterVisible(ids []int64, viewer *an_entities.Viewer) ([]int64, error) {
	out := []int64{}
	for _, id := range ids {
		if !g.hidden[viewer.ID][id] {
			out = append(out, id)
		}
	}
	return out, nil
}

// THE RULE THIS GUARDS (roadmap row 66): a post put in somebody's
// collection tells its author, when they may see the collection; nobody is
// told of putting in their own post. Taken out, by whoever, the news goes.
func TestAPostPutInACollectionTellsItsAuthor(t *testing.T) {
	const (
		naomi, holden    = 1, 2
		post             = 50
		shelf, hiddenOne = 70, 71
	)
	person := constants.NodeActorPersonEntityType
	collection := constants.NodeMediumCollectionEntityType
	world := func() (*eventHandler, *mentionNotifications) {
		kept := &mentionNotifications{}
		return &eventHandler{Env: &Env{
			Srv: &services.Services{
				GraphNodeGRPC: &itemGraph{
					nodes: map[int64]*an_entities.AnahitaNode{
						naomi:     {ID: naomi, Type: person},
						holden:    {ID: holden, Type: person},
						post:      {ID: post, Type: constants.NodeMediumNoteEntityType, CreatedBy: naomi},
						shelf:     {ID: shelf, Type: collection, CreatedBy: holden},
						hiddenOne: {ID: hiddenOne, Type: collection, CreatedBy: holden},
					},
					hidden: map[int64]map[int64]bool{naomi: {hiddenOne: true}},
				},
				SocialgraphGRPC: &whoseRelations{},
			},
			Repos: &repositories.Repositories{Notifications: kept},
		}}, kept
	}
	added := func(by, in int64) *event.EventPayload {
		return &event.EventPayload{
			Name: "edge.item.anthology.added.v1", SourceService: "anthology-service",
			OwnerID: naomi, SubjectID: by, ObjectID: in, TargetID: post,
		}
	}

	h, kept := world()
	if err := h.itemAdded(added(holden, shelf)); err != nil {
		t.Fatal(err)
	}
	if len(kept.made) != 1 {
		t.Fatalf("made %d notifications, want 1", len(kept.made))
	}
	n := kept.made[0]
	if n.Type != NotificationTypeCollectionItemAdd || n.RecipientID != naomi ||
		n.Subject.ID != holden || n.Object.ID != shelf || n.Target.ID != post {
		t.Errorf("told %+v, want Naomi told Holden put post 50 in collection 70", n)
	}

	h, kept = world()
	if err := h.itemAdded(added(naomi, shelf)); err != nil {
		t.Fatal(err)
	}
	if len(kept.made) != 0 {
		t.Errorf("Naomi told of putting in her own post: %+v", kept.made)
	}

	h, kept = world()
	if err := h.itemAdded(added(holden, hiddenOne)); err != nil {
		t.Fatal(err)
	}
	if len(kept.made) != 0 {
		t.Errorf("Naomi told of a collection she may not see: %+v", kept.made)
	}

	h, kept = world()
	if err := h.itemDeleted(&event.EventPayload{
		Name: "edge.item.anthology.deleted.v1", SourceService: "anthology-service",
		SubjectID: holden, ObjectID: shelf, TargetID: post,
	}); err != nil {
		t.Fatal(err)
	}
	if len(kept.deleted) != 1 {
		t.Fatalf("asked to delete %d times, want once", len(kept.deleted))
	}
	gone := kept.deleted[0]
	if gone.Type != NotificationTypeCollectionItemAdd || gone.Subject.ID != holden ||
		gone.Object.ID != shelf || gone.Target.ID != post || gone.RecipientID != 0 {
		t.Errorf("deleted %+v, want Holden's news of post 50 in collection 70, for everybody", gone)
	}
}
