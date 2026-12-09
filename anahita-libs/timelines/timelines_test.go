package timelines

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"anahita-libs/data/entities"
)

func TestADateIsReadAsPreciseAsItIsGiven(t *testing.T) {
	for _, each := range []struct {
		item  Item
		valid bool
	}{
		{Item{Date: "1912", Precision: Year}, true},
		{Item{Date: "1", Precision: Year}, true},
		{Item{Date: "0", Precision: Year}, false},
		{Item{Date: "1912-04", Precision: Month}, true},
		{Item{Date: "1912-13", Precision: Month}, false},
		{Item{Date: "1912-04-15", Precision: Day}, true},
		{Item{Date: "1912-02-30", Precision: Day}, false},
		{Item{Date: "1969-07-20T20:17Z", Precision: Minute}, true},
		{Item{Date: "1969-07-20T16:17-04:00", Precision: Minute}, true},
		{Item{Date: "1969-07-20", Precision: Minute}, false},
		{Item{Date: "1912-04-15", Precision: Year}, false},
		{Item{Date: "1912", Precision: "century"}, false},
		{Item{Date: "1912", Precision: Year, Caption: strings.Repeat("é", MaxCaption)}, true},
		{Item{Date: "1912", Precision: Year, Caption: strings.Repeat("é", MaxCaption+1)}, false},
	} {
		if got := Valid(&each.item); got != each.valid {
			t.Errorf("%+v: valid %v, want %v", each.item, got, each.valid)
		}
	}
}

func TestAMinuteKeepsItsZoneAndIsComparedInUTC(t *testing.T) {
	a := &Item{Date: "1969-07-20T20:17Z", Precision: Minute}
	b := &Item{Date: "1969-07-20T16:17-04:00", Precision: Minute}
	startA, _ := Start(a)
	startB, _ := Start(b)
	if !startA.Equal(startB) {
		t.Errorf("%v and %v are the same minute", startA, startB)
	}
	if Before(a, b) || Before(b, a) {
		t.Error("the same minute comes before neither")
	}
}

func TestAPostGoesInWithItsOwnDateToTheMinute(t *testing.T) {
	created := time.Date(2026, 12, 8, 21, 5, 42, 0, time.FixedZone("PST", -8*3600))
	item := Of(created)
	if item.Date != "2026-12-09T05:05Z" || item.Precision != Minute || item.Caption != "" {
		t.Errorf("got %+v", item)
	}
	if !Valid(item) {
		t.Errorf("%+v is not valid", item)
	}
}

func TestItemsAreInTheOrderOfTheirDatesTheLessPreciseFirst(t *testing.T) {
	edge := func(id int64, date, precision string, ordering int32) *entities.AnahitaEdge {
		return &entities.AnahitaEdge{ID: id, Ordering: ordering,
			Meta: Meta(&Item{Date: date, Precision: precision})}
	}
	// As they were: the Moon landing first, by hand.
	edges := []*entities.AnahitaEdge{
		edge(1, "1969-07-20T20:17Z", Minute, 1),
		edge(2, "1912-04-15", Day, 2),
		edge(3, "1912", Year, 3),
		edge(4, "1912-04", Month, 4),
		edge(5, "1912", Year, 5),
		{ID: 6, Ordering: 6},
	}
	Arrange(edges)
	got := []int64{}
	for i, each := range edges {
		got = append(got, each.ID)
		if each.Ordering != int32(i+1) {
			t.Errorf("%d is numbered %d at %d", each.ID, each.Ordering, i+1)
		}
	}
	// 1912 twice, in the order they came, then April 1912, the 15th, 1969,
	// and the one with no date last.
	want := []int64{3, 5, 4, 2, 1, 6}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestNewestFirstIsKeptBesideWhatElseTheMetaHolds(t *testing.T) {
	meta := json.RawMessage(`{"link_preview":{"url":"https://example.org"}}`)
	if NewestFirst(meta) {
		t.Error("oldest first unless chosen")
	}
	meta = WithNewestFirst(meta, true)
	if !NewestFirst(meta) {
		t.Errorf("not kept: %s", meta)
	}
	kept := map[string]any{}
	_ = json.Unmarshal(meta, &kept)
	if kept["link_preview"] == nil {
		t.Errorf("the rest was lost: %s", meta)
	}
	if meta = WithNewestFirst(meta, false); NewestFirst(meta) {
		t.Errorf("not taken off: %s", meta)
	}
	if WithNewestFirst(nil, false) != nil {
		t.Error("nothing to keep is no meta")
	}
}

func TestAnItemIsKeptInItsEdgesMeta(t *testing.T) {
	item := &Item{Date: "1912-04-15", Precision: Day, Caption: "Sinking"}
	read := Read(Meta(item))
	if read == nil || *read != *item {
		t.Errorf("got %+v", read)
	}
	if Read("") != nil || Read("{}") != nil || Read("not json") != nil {
		t.Error("no item where none is kept")
	}
}
