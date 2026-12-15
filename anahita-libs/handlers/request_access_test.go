package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"anahita-libs/data/entities"
	"anahita-libs/data/services"

	"github.com/labstack/echo/v4"
)

// countingSocialgraph says who the viewer follows, and counts how often it
// was asked and about whom.
type countingSocialgraph struct {
	services.SocialgraphGRPCInterface
	asked [][]int64
}

func (s *countingSocialgraph) Browse(ids []int64, viewer int64) (map[int64]*entities.ActorRelation, error) {
	s.asked = append(s.asked, ids)
	found := map[int64]*entities.ActorRelation{}
	for _, id := range ids {
		if id == 7 {
			found[id] = &entities.ActorRelation{IsLeading: true}
		}
	}
	return found, nil
}

// THE RULE THIS GUARDS (banu.io's speed plan, item 9): a list asks who its
// viewer is to each owner and author once a request, not once a post. A
// profile's nine photos asked socialgraph-service nine times the same thing.
func TestAListAsksWhoTheViewerIsOnce(t *testing.T) {
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/photos/7/", nil), httptest.NewRecorder())
	graph := &countingSocialgraph{}
	viewer := &entities.Viewer{ID: 3}

	post := func(owner, author int64) *entities.AnahitaNode {
		return &entities.AnahitaNode{OwnerID: owner, CreatedBy: author}
	}

	// Nine photos of Amos's, on his own profile.
	for range 9 {
		ctx, err := RequestAccessContext(c, graph, post(7, 7), viewer)
		if err != nil {
			t.Fatal(err)
		}
		if ctx.OwnerViewerRel == nil || !ctx.OwnerViewerRel.IsLeading || ctx.AuthorViewerRel != ctx.OwnerViewerRel {
			t.Fatalf("how the viewer stands: %+v %+v", ctx.OwnerViewerRel, ctx.AuthorViewerRel)
		}
	}
	if len(graph.asked) != 1 || len(graph.asked[0]) != 1 || graph.asked[0][0] != 7 {
		t.Fatalf("asked %v, want once about 7", graph.asked)
	}

	// One in a group, by Naomi: only who was not asked yet. Nobody followed
	// is an answer too, and is not asked again.
	for range 2 {
		ctx, _ := RequestAccessContext(c, graph, post(40, 12), viewer)
		if ctx.OwnerViewerRel != nil || ctx.AuthorViewerRel != nil {
			t.Errorf("relations made up: %+v %+v", ctx.OwnerViewerRel, ctx.AuthorViewerRel)
		}
	}
	if len(graph.asked) != 2 || len(graph.asked[1]) != 2 {
		t.Errorf("asked %v, want a second time about 40 and 12", graph.asked)
	}

	// Another request asks again.
	other := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/photos/7/", nil), httptest.NewRecorder())
	_, _ = RequestAccessContext(other, graph, post(7, 7), viewer)
	if len(graph.asked) != 3 {
		t.Errorf("asked %d times, want a new request to ask", len(graph.asked))
	}
}
