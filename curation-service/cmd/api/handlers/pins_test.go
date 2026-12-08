package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	libs "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/responses"
)

func pinsOf(t *testing.T, rec *httptest.ResponseRecorder) []int64 {
	t.Helper()
	got := responses.Unpaged[*responses.MediumNodeItem]{}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("%d %s: %v", rec.Code, rec.Body.String(), err)
	}
	ids := []int64{}
	for _, item := range got.Data {
		ids = append(ids, item.ID)
	}
	return ids
}

func pinEdges(edges *fakeEdges) []*entities.AnahitaEdge {
	out := []*entities.AnahitaEdge{}
	for _, edge := range edges.held {
		if edge.Type == libs.EdgeMediumCollectionPinType {
			out = append(out, edge)
		}
	}
	return out
}

// THE RULE THIS GUARDS (roadmap row 66): whoever runs a profile pins up to
// six of its own collections to the top of its Collections tab, in the
// order they choose, the whole list at once; they are listed in that
// order, as each viewer may see them; nobody else pins, and nothing but
// the pins is touched.
func TestAProfilePinsItsOwnCollectionsInOrder(t *testing.T) {
	h, edges := world(holdensNote)
	pin := func(as, owner int64, ids ...int64) *httptest.ResponseRecorder {
		return ask(h.EditPins, as, map[string]int64{"owner_id": owner}, "", map[string][]int64{"ids": ids})
	}
	// Only what is added from here on.
	settle := func() { edges.added = nil }

	rec := pin(naomi, naomi, anotherCollection, walks, anotherCollection)
	if rec.Code != http.StatusOK {
		t.Fatalf("Naomi pins two: %d %s", rec.Code, rec.Body.String())
	}
	if got := pinEdges(edges); len(got) != 2 || got[0].NodeBID != anotherCollection || got[0].Ordering != 1 ||
		got[1].NodeBID != walks || got[1].Ordering != 2 || got[0].NodeAID != naomi {
		t.Errorf("pinned %+v; want 12 then 200, once each, from Naomi", got)
	}
	if got := pinsOf(t, rec); len(got) != 2 || got[0] != anotherCollection || got[1] != walks {
		t.Errorf("answered %v; want [12 200]", got)
	}
	settle()

	// A new list takes the place of the old, and touches nothing else.
	if rec := pin(naomi, naomi, walks, unseen); rec.Code != http.StatusOK {
		t.Fatalf("Naomi pins anew: %d", rec.Code)
	}
	settle()
	got := pinEdges(edges)
	if len(got) != 2 || got[0].NodeBID != walks || got[1].NodeBID != unseen {
		t.Errorf("pinned %+v; want 200 then 203", got)
	}
	citations := 0
	for _, edge := range edges.held {
		if edge.Type == libs.EdgeMediumCitationType {
			citations++
		}
	}
	if citations != 1 {
		t.Errorf("%d of the collection's posts left; want its one", citations)
	}

	// Read, as anybody: one nobody may see is left out.
	if got := pinsOf(t, ask(h.Pins, amos, map[string]int64{"owner_id": naomi}, "", nil)); len(got) != 1 || got[0] != walks {
		t.Errorf("Amos sees %v; want [200]", got)
	}

	for name, each := range map[string]struct {
		as, owner int64
		ids       []int64
		status    int
		err       string
	}{
		"seven":                      {naomi, naomi, []int64{1001, 1002, 1003, 1004, 1005, 1006, 1007}, http.StatusUnprocessableEntity, ErrTooManyPins},
		"Holden's on Naomi's":        {naomi, naomi, []int64{holdens}, http.StatusUnprocessableEntity, ErrPinNotAllowed},
		"a note":                     {naomi, naomi, []int64{holdensNote}, http.StatusUnprocessableEntity, ErrPinNotAllowed},
		"one that is not":            {naomi, naomi, []int64{999}, http.StatusUnprocessableEntity, ErrPinNotAllowed},
		"Holden, on Naomi's profile": {holden, naomi, []int64{walks}, http.StatusForbidden, ""},
		"Amos, on the group's":       {amos, rocinante, []int64{rocinantes}, http.StatusForbidden, ""},
	} {
		rec := pin(each.as, each.owner, each.ids...)
		if rec.Code != each.status || (each.err != "" && refusal(t, rec) != each.err) {
			t.Errorf("%s: %d %q; want %d %q", name, rec.Code, refusal(t, rec), each.status, each.err)
		}
	}
	if len(edges.added) != 0 {
		t.Errorf("%d pinned by what was refused", len(edges.added))
	}

	// An admin pins on the group they look after.
	if rec := pin(holden, rocinante, rocinantes); rec.Code != http.StatusOK || len(edges.added) != 1 || edges.added[0].NodeAID != rocinante {
		t.Errorf("Holden pins on Rocinante: %d, added %+v", rec.Code, edges.added)
	}
	settle()

	// An empty list unpins them all.
	if rec := pin(naomi, naomi); rec.Code != http.StatusOK || len(pinsOf(t, rec)) != 0 {
		t.Errorf("Naomi unpins all: %d %v", rec.Code, pinsOf(t, rec))
	}
	if got := pinEdges(edges); len(got) != 1 || got[0].NodeAID != rocinante {
		t.Errorf("left %+v; want Rocinante's alone", got)
	}
}
