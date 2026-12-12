package handlers

import (
	"encoding/json"
	"net/http"
	"testing"

	libs "anahita-libs/constants"
	"anahita-libs/data/entities"
	an_handlers "anahita-libs/handlers"
	anthperms "curation/cmd/api/permissions"
	"curation/constants"
	curation "curation/data/services"
)

// Tycho Station (60) is a channel Naomi and Holden are admins of.
const tycho = 60

// A post added is kept where it is read, under the next id.
func (f *fakeMedia) AddWithLocations(medium *entities.AnahitaNode, viewer *entities.Viewer, locationIDs []int64) (*entities.AnahitaNode, error) {
	medium.ID = int64(300 + len(f.nodes))
	f.nodes[medium.ID] = medium
	return medium, nil
}

// Tycho a channel; everybody else as fakeActors has them.
type channelActors struct {
	fakeActors
}

func (f channelActors) Read(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	if id != tycho {
		return f.fakeActors.Read(id, viewer)
	}
	return node(tycho, libs.NodeActorChannelEntityType, tycho, tycho), nil
}

// Who may see what, as the graph's gate has it for a draft
// (graph-grpc-service, draftCondition): its author alone.
type draftGraph struct {
	fakeGraphNode
	media *fakeMedia
}

func (f *draftGraph) FilterVisible(ids []int64, viewer *entities.Viewer) ([]int64, error) {
	out := []int64{}
	for _, id := range ids {
		if n, ok := f.media.nodes[id]; ok && n.Draft && n.CreatedBy != viewer.ID {
			continue
		}
		out = append(out, id)
	}
	return out, nil
}

// channelWorld is a handler of a kind, with who may read what decided by
// the real permissions, not the fakes the other tests use.
func channelWorld(kind constants.Kind) (*CollectionHandler, *fakeMedia) {
	media := &fakeMedia{nodes: map[int64]*entities.AnahitaNode{}}
	return &CollectionHandler{kind: kind, Env: &Env{
		Perms: anthperms.NewPermissions(),
		Srv: &curation.Services{
			MediaGRPC:     media,
			GraphNodeGRPC: &draftGraph{media: media},
			FilesGRPC:     fakeFiles{},
			ActorsGRPC:    channelActors{fakeActors{collectionsBy: libs.ItemAccessApprove}},
			SocialgraphGRPC: fakeSocialgraph{
				admins: map[int64][]int64{tycho: {naomi, holden}},
			},
		},
	}}, media
}

// THE RULE THIS GUARDS (banu.io, 2026-12-12): a collection or a timeline
// made on a channel by one of its admins is a draft its writer reads, and
// the channel's own once published. It was the channel's from the start, so
// the draft, seen by its author alone, was seen by nobody: made (201), its
// page answered 403 at once.
func TestAChannelsDraftCollectionIsItsWritersUntilPublished(t *testing.T) {
	for _, kind := range []constants.Kind{constants.Collection, constants.Timeline} {
		t.Run(kind.Name, func(t *testing.T) {
			h, media := channelWorld(kind)

			made := ask(h.Add, naomi, map[string]int64{"owner_id": tycho}, "",
				map[string]any{"title": "Ceres", "access": libs.AnahitaAccessPublic, "draft": true})
			if made.Code != http.StatusCreated {
				t.Fatalf("Naomi makes a draft on Tycho: %d", made.Code)
			}
			var answer struct {
				ID int64 `json:"id"`
			}
			_ = json.Unmarshal(made.Body.Bytes(), &answer)
			draft := media.nodes[answer.ID]
			if draft == nil || !draft.Draft || draft.CreatedBy != naomi || draft.OwnerID != tycho {
				t.Fatalf("the draft: %+v", draft)
			}

			read := func(as int64) int {
				return ask(h.Read, as, map[string]int64{"id": answer.ID}, "", nil).Code
			}
			if status := read(naomi); status != http.StatusOK {
				t.Errorf("Naomi reads the draft she made: %d", status)
			}
			if status := read(holden); status == http.StatusOK {
				t.Error("Holden, another admin, reads Naomi's draft")
			}
			if status := read(amos); status == http.StatusOK {
				t.Error("Amos reads a draft")
			}

			if status := ask(h.Publish, holden, map[string]int64{"id": answer.ID}, "", nil).Code; status == http.StatusOK {
				t.Fatal("Holden publishes Naomi's draft")
			}
			if status := ask(h.Publish, naomi, map[string]int64{"id": answer.ID}, "", nil).Code; status != http.StatusOK {
				t.Fatalf("Naomi publishes it: %d", status)
			}
			published := media.nodes[answer.ID]
			if published.Draft || published.CreatedBy != tycho || an_handlers.WrittenBy(published.Meta) != naomi {
				t.Errorf("published: draft %v, author %d, written by %d",
					published.Draft, published.CreatedBy, an_handlers.WrittenBy(published.Meta))
			}
			for _, as := range []int64{naomi, holden, amos} {
				if status := read(as); status != http.StatusOK {
					t.Errorf("%d reads it published: %d", as, status)
				}
			}
		})
	}
}

// A person's own draft is untouched by any of it: theirs, made and
// published.
func TestAPersonsDraftCollectionStaysTheirs(t *testing.T) {
	h, media := channelWorld(constants.Timeline)
	made := ask(h.Add, naomi, map[string]int64{"owner_id": naomi}, "",
		map[string]any{"title": "Ceres", "draft": true})
	if made.Code != http.StatusCreated {
		t.Fatalf("Naomi makes a draft on her profile: %d", made.Code)
	}
	var answer struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(made.Body.Bytes(), &answer)
	if status := ask(h.Read, naomi, map[string]int64{"id": answer.ID}, "", nil).Code; status != http.StatusOK {
		t.Errorf("Naomi reads her draft: %d", status)
	}
	if status := ask(h.Publish, naomi, map[string]int64{"id": answer.ID}, "", nil).Code; status != http.StatusOK {
		t.Fatalf("Naomi publishes it: %d", status)
	}
	if got := media.nodes[answer.ID]; got.CreatedBy != naomi || an_handlers.WrittenBy(got.Meta) != 0 {
		t.Errorf("published: author %d, meta %s", got.CreatedBy, got.Meta)
	}
}
