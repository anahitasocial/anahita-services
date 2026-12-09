// Package timelines is what a timeline's items carry and how they are put
// in order (docs/collections.md, Timelines; docs/plans/done/collections.md,
// decisions 16, 27, 28 and 58).
//
// A timeline is a collection whose posts each carry a date and, if its
// curator writes one, a caption, as a gallery's wall card, on the citation edge from the timeline to the post: the date as
// precise as it is known, a year, a month, a day, or a day and a time. Its
// items are in the order of their dates, the earliest first; of two on the
// same day or year, the one with less precision first, then as moved by
// hand. Whether it is read newest first is the timeline's own setting, in
// its meta.
package timelines

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"anahita-libs/data/entities"
)

// How precise a date is, the least first.
const (
	Year   = "year"
	Month  = "month"
	Day    = "day"
	Minute = "minute"
)

// MaxCaption is the most letters a caption has: a short paragraph, as a
// gallery's wall card (decision 58).
const MaxCaption = 500

var rank = map[string]int{Year: 0, Month: 1, Day: 2, Minute: 3}

var (
	yearForm  = regexp.MustCompile(`^\d{1,4}$`)
	monthForm = regexp.MustCompile(`^(\d{4})-(\d{2})$`)
	dayForm   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// Item is a post's place in a timeline, kept in its edge's meta.
type Item = entities.Dated

// Valid says whether an item's date is one of its precision, and its caption
// short enough.
func Valid(item *Item) bool {
	if item == nil {
		return false
	}
	if utf8.RuneCountInString(item.Caption) > MaxCaption {
		return false
	}
	_, err := Start(item)
	return err == nil
}

// Start is the moment an item's date begins, in UTC: 1912 is the first
// minute of 1912. Years from 1 to 9999, as the browser's own date inputs
// take them.
func Start(item *Item) (time.Time, error) {
	if item == nil {
		return time.Time{}, fmt.Errorf("no date")
	}
	date := strings.TrimSpace(item.Date)
	switch item.Precision {
	case Year:
		if !yearForm.MatchString(date) {
			return time.Time{}, fmt.Errorf("%q is not a year", date)
		}
		year, _ := strconv.Atoi(date)
		if year < 1 {
			return time.Time{}, fmt.Errorf("%q is not a year", date)
		}
		return time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC), nil
	case Month:
		parts := monthForm.FindStringSubmatch(date)
		if parts == nil {
			return time.Time{}, fmt.Errorf("%q is not a month", date)
		}
		year, _ := strconv.Atoi(parts[1])
		month, _ := strconv.Atoi(parts[2])
		if year < 1 || month < 1 || month > 12 {
			return time.Time{}, fmt.Errorf("%q is not a month", date)
		}
		return time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC), nil
	case Day:
		if !dayForm.MatchString(date) {
			return time.Time{}, fmt.Errorf("%q is not a day", date)
		}
		day, err := time.Parse("2006-01-02", date)
		if err != nil || day.Year() < 1 {
			return time.Time{}, fmt.Errorf("%q is not a day", date)
		}
		return day, nil
	case Minute:
		// With the zone it was given in, which is kept: 20:17Z, or
		// 16:17-04:00 for the same minute.
		for _, layout := range []string{"2006-01-02T15:04Z07:00", time.RFC3339} {
			if moment, err := time.Parse(layout, date); err == nil && moment.Year() >= 1 {
				return moment.UTC(), nil
			}
		}
		return time.Time{}, fmt.Errorf("%q is not a day and a time", date)
	}
	return time.Time{}, fmt.Errorf("%q is not a precision", item.Precision)
}

// Of is the item a post takes when it is put in a timeline: its own date,
// to the minute, and no caption.
func Of(created time.Time) *Item {
	return &Item{Date: created.UTC().Format("2006-01-02T15:04Z07:00"), Precision: Minute}
}

// Read is the item kept in an edge's meta, or nil.
func Read(meta string) *Item {
	if meta == "" {
		return nil
	}
	item := &Item{}
	if err := json.Unmarshal([]byte(meta), item); err != nil || item.Precision == "" {
		return nil
	}
	return item
}

// Meta is an item as it is kept in its edge's meta.
func Meta(item *Item) string {
	if item == nil {
		return ""
	}
	out, err := json.Marshal(item)
	if err != nil {
		return ""
	}
	return string(out)
}

// Before says whether one item comes before another: the earlier date
// first, and of two that begin together, the less precise.
func Before(a, b *Item) bool {
	startA, errA := Start(a)
	startB, errB := Start(b)
	// One with no date it can read goes last, as it was.
	if errA != nil || errB != nil {
		return errA == nil && errB != nil
	}
	if !startA.Equal(startB) {
		return startA.Before(startB)
	}
	return rank[a.Precision] < rank[b.Precision]
}

// Arrange puts a timeline's edges in the order of their items' dates and
// numbers them from 1, in their ordering. Those the dates do not tell
// apart keep the order they come in, which is the order moved by hand.
func Arrange(edges []*entities.AnahitaEdge) {
	items := make(map[*entities.AnahitaEdge]*Item, len(edges))
	for _, edge := range edges {
		items[edge] = Read(edge.Meta)
	}
	sort.SliceStable(edges, func(i, j int) bool {
		return Before(items[edges[i]], items[edges[j]])
	})
	for i, edge := range edges {
		edge.Ordering = int32(i + 1)
	}
}

// settings is what a timeline keeps in its own meta.
type settings struct {
	NewestFirst bool `json:"newest_first,omitempty"`
}

// NewestFirst says whether a timeline is read newest first, from its meta;
// oldest first unless its owner chose otherwise.
func NewestFirst(meta json.RawMessage) bool {
	if len(meta) == 0 {
		return false
	}
	kept := settings{}
	if err := json.Unmarshal(meta, &kept); err != nil {
		return false
	}
	return kept.NewestFirst
}

// WithNewestFirst is a timeline's meta with its setting changed, whatever
// else the meta holds kept.
func WithNewestFirst(meta json.RawMessage, newestFirst bool) json.RawMessage {
	kept := map[string]any{}
	if len(meta) > 0 {
		_ = json.Unmarshal(meta, &kept)
	}
	if newestFirst {
		kept["newest_first"] = true
	} else {
		delete(kept, "newest_first")
	}
	if len(kept) == 0 {
		return nil
	}
	out, err := json.Marshal(kept)
	if err != nil {
		return meta
	}
	return out
}
