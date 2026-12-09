package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	libs "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/timelines"
	"curation/constants"
)

// Naomi's timeline (204), beside the world of items_test.go: Holden's note
// was written on 2 March 2026, Amos's on 1 January 2026.
const naomisLine = 204

// timelineWorld is the handler of timelines, with Naomi's holding the
// given edges.
func timelineWorld(held ...*entities.AnahitaEdge) (*CollectionHandler, *fakeEdges) {
	h, edges := world()
	h.kind = constants.Timeline
	nodes := h.Srv.MediaGRPC.(*fakeMedia).nodes
	nodes[naomisLine] = node(naomisLine, constants.NodeMediumTimelineType, naomi, naomi)
	nodes[holdensNote].CreatedAt = time.Date(2026, 3, 2, 9, 30, 0, 0, time.UTC)
	nodes[amosNote].CreatedAt = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	edges.held = held
	return h, edges
}

// dated is a citation from Naomi's timeline, its item in its meta.
func dated(to int64, date, precision string, ordering int32) *entities.AnahitaEdge {
	edge := citation("", constants.NodeMediumTimelineType, naomisLine, to, ordering)
	edge.Meta = timelines.Meta(&timelines.Item{Date: date, Precision: precision})
	return edge
}

// orderOf is the posts of the edges, in the order of their ordering.
func orderOf(edges []*entities.AnahitaEdge) map[int64]int32 {
	out := map[int64]int32{}
	for _, edge := range edges {
		out[edge.NodeBID] = edge.Ordering
	}
	return out
}

// THE RULE THIS GUARDS: a post goes into a timeline at its own date, to
// the minute, unless a date is sent, as precise as it says; the items are
// then numbered in the order of their dates (decisions 16 and 28).
func TestAPostGoesIntoATimelineAtItsDate(t *testing.T) {
	h, edges := timelineWorld(dated(amosNote, "2026-01-01T12:00Z", timelines.Minute, 1))
	put := func(post int64, body any) int {
		return ask(h.PutItem, naomi, map[string]int64{"id": naomisLine, "post_id": post}, "", body).Code
	}

	if code := put(holdensNote, nil); code != http.StatusOK || len(edges.added) != 1 {
		t.Fatalf("Holden's note: %d, added %d", code, len(edges.added))
	}
	if got := timelines.Read(edges.added[0].Meta); got == nil || got.Date != "2026-03-02T09:30Z" ||
		got.Precision != timelines.Minute || got.Caption != "" {
		t.Errorf("Holden's note went in as %+v; want its own date, to the minute", got)
	}
	if got := orderOf(edges.held); got[amosNote] != 1 || got[holdensNote] != 2 {
		t.Errorf("order %v; Amos's note, then Holden's", got)
	}

	// The Titanic's year, put before them both, with its caption.
	caption := "Sinking"
	edges.held = []*entities.AnahitaEdge{dated(amosNote, "2026-01-01T12:00Z", timelines.Minute, 1)}
	edges.added = nil
	if code := put(holdensNote, map[string]any{"date": "1912", "precision": "year", "caption": caption}); code != http.StatusOK {
		t.Fatalf("with a date: %d", code)
	}
	if got := timelines.Read(edges.added[0].Meta); got == nil || got.Date != "1912" || got.Caption != caption {
		t.Errorf("went in as %+v", got)
	}
	if got := orderOf(edges.held); got[holdensNote] != 1 || got[amosNote] != 2 {
		t.Errorf("order %v; 1912 first", got)
	}
}

func TestADateNotOfItsPrecisionIsRefused(t *testing.T) {
	h, edges := timelineWorld()
	for _, body := range []map[string]any{
		{"date": "1912-04-15", "precision": "year"},
		{"date": "1912-02-30", "precision": "day"},
		{"date": "1912", "precision": "year", "caption": strings.Repeat("Ceres ", 100)},
	} {
		rec := ask(h.PutItem, naomi, map[string]int64{"id": naomisLine, "post_id": holdensNote}, "", body)
		if rec.Code != http.StatusUnprocessableEntity || refusal(t, rec) != ErrDateInvalid {
			t.Errorf("%v: %d %q", body, rec.Code, refusal(t, rec))
		}
	}
	if len(edges.added) != 0 {
		t.Errorf("%d put in", len(edges.added))
	}
}

// THE RULE THIS GUARDS: a post in a timeline has its date and caption
// changed by whoever may change the timeline, and moves to its new date;
// nobody else changes them.
func TestAPostsDateInATimelineIsChangedByItsEditors(t *testing.T) {
	h, edges := timelineWorld(
		dated(amosNote, "2026-01-01T12:00Z", timelines.Minute, 1),
		dated(holdensNote, "2026-03-02T09:30Z", timelines.Minute, 2),
	)
	params := map[string]int64{"id": naomisLine, "post_id": holdensNote}

	if rec := ask(h.PutItem, holden, params, "", map[string]any{"caption": "Mine"}); rec.Code != http.StatusForbidden {
		t.Errorf("Holden, who may not change it: %d", rec.Code)
	}
	if rec := ask(h.PutItem, naomi, params, "", map[string]any{"date": "1969-07", "precision": "month"}); rec.Code != http.StatusOK {
		t.Fatalf("Naomi: %d", rec.Code)
	}
	if len(edges.added) != 0 {
		t.Errorf("a post in it already is not put in again")
	}
	if got := orderOf(edges.held); got[holdensNote] != 1 || got[amosNote] != 2 {
		t.Errorf("order %v; July 1969 first", got)
	}

	// The caption alone, its lines kept and its ends trimmed: the date stays.
	if rec := ask(h.PutItem, naomi, params, "", map[string]any{"caption": "  Landing\nTranquility Base  "}); rec.Code != http.StatusOK {
		t.Fatalf("a caption: %d", rec.Code)
	}
	for _, edge := range edges.held {
		if edge.NodeBID != holdensNote {
			continue
		}
		if got := timelines.Read(edge.Meta); got == nil || got.Date != "1969-07" || got.Caption != "Landing\nTranquility Base" {
			t.Errorf("now %+v", got)
		}
	}
}

// THE RULE THIS GUARDS: in a timeline the dates come first; the order an
// editor sends settles only those the dates do not tell apart (decision
// 28; docs/collections.md).
func TestATimelinesOrderIsItsDatesThenTheEditors(t *testing.T) {
	h, edges := timelineWorld(
		dated(amosNote, "1912", timelines.Year, 1),
		dated(holdensNote, "1912", timelines.Year, 2),
		dated(hiddenPost, "1900", timelines.Year, 3),
	)
	order := map[string]any{"order": []int64{holdensNote, amosNote, hiddenPost}}
	if rec := ask(h.EditOrder, naomi, map[string]int64{"id": naomisLine}, "", order); rec.Code != http.StatusOK {
		t.Fatalf("order: %d %s", rec.Code, rec.Body.String())
	}
	if got := orderOf(edges.edited); got[hiddenPost] != 1 || got[holdensNote] != 2 || got[amosNote] != 3 {
		t.Errorf("order %v; 1900, then the two of 1912 as sent", got)
	}
}

// A timeline holds no collection of any kind, and no collection holds a
// timeline.
func TestNoKindOfCollectionHoldsAnother(t *testing.T) {
	h, _ := timelineWorld()
	rec := ask(h.PutItem, naomi, map[string]int64{"id": naomisLine, "post_id": anotherCollection}, "", nil)
	if rec.Code != http.StatusUnprocessableEntity || refusal(t, rec) != ErrItemNotAllowed {
		t.Errorf("a collection in a timeline: %d %q", rec.Code, refusal(t, rec))
	}

	c, _ := world()
	c.Srv.MediaGRPC.(*fakeMedia).nodes[naomisLine] = node(naomisLine, constants.NodeMediumTimelineType, naomi, naomi)
	rec = ask(c.PutItem, naomi, map[string]int64{"id": walks, "post_id": naomisLine}, "", nil)
	if rec.Code != http.StatusUnprocessableEntity || refusal(t, rec) != ErrItemNotAllowed {
		t.Errorf("a timeline in a collection: %d %q", rec.Code, refusal(t, rec))
	}

	// And a timeline is not read as a collection, nor the other way.
	if rec := ask(h.Read, naomi, map[string]int64{"id": walks}, "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("a collection read as a timeline: %d", rec.Code)
	}
}

// datedGraph lists a timeline's posts as the graph would, saying how it
// was asked.
type datedGraph struct {
	services.GraphGRPCInterface
	asked *services.GrapBrowseNeighboursRequest
}

func (f *datedGraph) BrowseNeighbours(req *services.GrapBrowseNeighboursRequest) ([]*entities.AnahitaNode, uint64, error) {
	f.asked = req
	if req.Limit == 1 {
		return nil, 2, nil
	}
	return []*entities.AnahitaNode{{ID: amosNote}, {ID: holdensNote}}, 2, nil
}

// THE RULE THIS GUARDS: a timeline's posts each carry their date and caption
// there, and are read newest first when its owner chose that (decision 27).
func TestATimelinesPostsCarryTheirDatesNewestFirstWhenChosen(t *testing.T) {
	h, _ := timelineWorld(
		dated(amosNote, "1912", timelines.Year, 1),
		dated(holdensNote, "1969-07-20T20:17Z", timelines.Minute, 2),
	)
	graph := &datedGraph{}
	h.Srv.GraphGRPC = graph
	line := h.Srv.MediaGRPC.(*fakeMedia).nodes[naomisLine]

	read := func() []map[string]any {
		rec := ask(h.Items, naomi, map[string]int64{"id": naomisLine}, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("items: %d", rec.Code)
		}
		got := struct {
			Data []map[string]any `json:"data"`
		}{}
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		return got.Data
	}

	items := read()
	if graph.asked.OrderingDir != libs.DirAsc || graph.asked.Ordering != libs.OrderingArranged {
		t.Errorf("oldest first unless chosen: %+v", graph.asked)
	}
	if len(items) != 2 {
		t.Fatalf("%d items", len(items))
	}
	if d, _ := items[0]["dated"].(map[string]any); d == nil || d["date"] != "1912" || d["precision"] != "year" {
		t.Errorf("first carries %v", items[0]["dated"])
	}

	line.Meta = timelines.WithNewestFirst(line.Meta, true)
	read()
	if graph.asked.OrderingDir != libs.DirDesc {
		t.Errorf("newest first, as chosen: %+v", graph.asked)
	}

	// The timeline says so.
	rec := ask(h.Read, amos, map[string]int64{"id": naomisLine}, "", nil)
	got := struct {
		NewestFirst bool `json:"newest_first"`
	}{}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if !got.NewestFirst {
		t.Errorf("a timeline read newest first says so: %s", rec.Body.String())
	}
}

// THE RULE THIS GUARDS (decision 60, the user, 2026-12-08): once a post is
// in a timeline, its date and caption are its owner's and admins' to
// change; not even whoever asked for it to go in changes them.
func TestOnlyTheTimelinesEditorsRedateAPost(t *testing.T) {
	mine := dated(holdensNote, "2026-03-02T09:30Z", timelines.Minute, 2)
	mine.CreatedBy = amos
	h, _ := timelineWorld(dated(amosNote, "2026-01-01T12:00Z", timelines.Minute, 1), mine)
	code := ask(h.PutItem, amos, map[string]int64{"id": naomisLine, "post_id": holdensNote}, "",
		map[string]any{"date": "1969", "precision": "year", "caption": "Tranquility Base"}).Code
	if code != http.StatusForbidden {
		t.Errorf("Amos, who put it in: %d; want 403", code)
	}
	if got := timelines.Read(mine.Meta); got == nil || got.Date != "2026-03-02T09:30Z" {
		t.Errorf("now %+v", got)
	}
}
