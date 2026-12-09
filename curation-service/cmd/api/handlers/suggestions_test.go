package handlers

import (
	"encoding/json"
	"net/http"
	"testing"

	"anahita-libs/data/entities"
	"anahita-libs/data/services"
)

// What the graph suggests, and whose it was asked for.
type suggestingGraph struct {
	services.GraphGRPCInterface
	ids   []int64
	owner int64
}

func (g *suggestingGraph) SuggestCollections(ownerID, postID int64, nodeType string, viewer *entities.Viewer, limit uint32) ([]int64, error) {
	g.owner = ownerID
	return g.ids, nil
}

// THE RULE THIS GUARDS (decision 52, the user, 2026-12-07): the suggested
// collections are the viewer's own unless another profile is named, in
// the graph's order, of the ones the viewer may see.
func TestSuggestedCollectionsAreTheOnesTheViewerMaySee(t *testing.T) {
	h, _ := world()
	graph := &suggestingGraph{ids: []int64{anotherCollection, unseen, walks}}
	h.Srv.GraphGRPC = graph

	rec := ask(h.Suggested, naomi, map[string]int64{"post_id": holdensNote}, "", nil)
	got := HoldersResponse{}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusOK || len(got.Data) != 2 || got.Data[0] != anotherCollection || got.Data[1] != walks {
		t.Errorf("%d %v; want %d then %d, not the one she may not see", rec.Code, got.Data, anotherCollection, walks)
	}
	if graph.owner != naomi {
		t.Errorf("asked of %d; want Naomi's own", graph.owner)
	}

	ask(h.Suggested, naomi, map[string]int64{"post_id": holdensNote}, "owner_id=50", nil)
	if graph.owner != rocinante {
		t.Errorf("asked of %d; want the Rocinante's", graph.owner)
	}
}
