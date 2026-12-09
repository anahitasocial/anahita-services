package ap

import (
	"encoding/json"
	"strings"
	"time"

	"anahita-libs/data/entities"
	"anahita-libs/timelines"
)

// A collection of posts from another server (roadmap row 66, decision 48):
// an Anahita server's OrderedCollection (collection.go), or Pixelfed's
// PostCollection, its items listed in it or a page at a time.

// collectionTypes are what a collection of posts is called.
var collectionTypes = map[string]bool{
	"OrderedCollection": true,
	"Collection":        true,
	"PostCollection":    true,
}

// ReceivedCollection is a collection of posts as another server sends it.
type ReceivedCollection struct {
	ID           string          `json:"id"`
	Type         json.RawMessage `json:"type"`
	AttributedTo json.RawMessage `json:"attributedTo"`
	Name         string          `json:"name"`
	Summary      string          `json:"summary"`
	Published    string          `json:"published"`
	Updated      string          `json:"updated"`
	To           json.RawMessage `json:"to"`
	Cc           json.RawMessage `json:"cc"`
	// Its posts, here or on its first page.
	OrderedItems []json.RawMessage `json:"orderedItems"`
	Items        []json.RawMessage `json:"items"`
	First        json.RawMessage   `json:"first"`
	// On a page: the next one.
	Next json.RawMessage `json:"next"`
}

// IsCollection says whether it is a collection of posts, by its type: a
// list of somebody's followers is one too, and is told apart by where it
// came from, not here.
func (c *ReceivedCollection) IsCollection() bool {
	for _, kind := range typesOf(c.Type) {
		if collectionTypes[kind] {
			return true
		}
	}
	return false
}

// IsPage says whether it is a page of a collection.
func (c *ReceivedCollection) IsPage() bool {
	for _, kind := range typesOf(c.Type) {
		if kind == "OrderedCollectionPage" || kind == "CollectionPage" {
			return true
		}
	}
	return false
}

// Author is whose it is.
func (c *ReceivedCollection) Author() string { return idOf(c.AttributedTo) }

// IsPublic says whether it is open to everybody. Pixelfed's says nothing of
// whom it is for, and serves only public ones: that is taken as public.
func (c *ReceivedCollection) IsPublic() bool {
	if len(c.To) == 0 && len(c.Cc) == 0 {
		return true
	}
	note := ReceivedNote{To: c.To, Cc: c.Cc}
	return note.IsPublic()
}

// FirstPage is the address of its first page, or "" when its items are in
// it, or the page is given whole (FirstPageItems).
func (c *ReceivedCollection) FirstPage() string {
	if len(c.First) == 0 || c.First[0] == '{' {
		return ""
	}
	return idOf(c.First)
}

// FirstPageItems is the first page when it is given whole, or nil.
func (c *ReceivedCollection) FirstPageItems() *ReceivedCollection {
	if len(c.First) == 0 || c.First[0] != '{' {
		return nil
	}
	var page ReceivedCollection
	if json.Unmarshal(c.First, &page) != nil {
		return nil
	}
	return &page
}

// NextPage is the address of the page after this one, or "".
func (c *ReceivedCollection) NextPage() string { return idOf(c.Next) }

// ReceivedItem is a post in a collection from elsewhere: its address and,
// in an Anahita server's timeline, its date and caption there.
type ReceivedItem struct {
	Post  string
	Dated *entities.Dated
}

// ItemsHere are the posts listed in it, or on this page, in order.
func (c *ReceivedCollection) ItemsHere() []ReceivedItem {
	raw := c.OrderedItems
	if len(raw) == 0 {
		raw = c.Items
	}
	items := make([]ReceivedItem, 0, len(raw))
	for _, each := range raw {
		if item, ok := readItem(each); ok {
			items = append(items, item)
		}
	}
	return items
}

// timelineItem is a post in an Anahita server's timeline (TimelineItem).
type timelineItem struct {
	Type          string          `json:"type"`
	Object        json.RawMessage `json:"object"`
	Summary       string          `json:"summary"`
	StartTime     string          `json:"startTime"`
	DatePrecision string          `json:"datePrecision"`
	ID            string          `json:"id"`
}

// readItem reads one item: an address, a post given whole, or a timeline's
// item, the post its object.
func readItem(raw json.RawMessage) (ReceivedItem, bool) {
	var address string
	if json.Unmarshal(raw, &address) == nil {
		return ReceivedItem{Post: address}, address != ""
	}
	var item timelineItem
	if json.Unmarshal(raw, &item) != nil {
		return ReceivedItem{}, false
	}
	// A post given whole, by its own address.
	if len(item.Object) == 0 {
		return ReceivedItem{Post: item.ID}, item.ID != ""
	}
	read := ReceivedItem{Post: idOf(item.Object)}
	if read.Post == "" {
		return ReceivedItem{}, false
	}
	read.Dated = datedFrom(item.StartTime, item.DatePrecision, item.Summary)
	return read, true
}

// IsTimeline says whether its items carry dates: a timeline's, as an
// Anahita server sends one.
func IsTimeline(items []ReceivedItem) bool {
	for _, item := range items {
		if item.Dated != nil {
			return true
		}
	}
	return false
}

// datedFrom is a timeline item's date and caption, as precise as it says;
// nil for one with no date that can be read.
func datedFrom(start, precision, caption string) *entities.Dated {
	moment, err := time.Parse(time.RFC3339, strings.TrimSpace(start))
	if err != nil {
		return nil
	}
	dated := &entities.Dated{Precision: precision, Caption: strings.TrimSpace(caption)}
	switch precision {
	case timelines.Year:
		dated.Date = moment.Format("2006")
	case timelines.Month:
		dated.Date = moment.Format("2006-01")
	case timelines.Day:
		dated.Date = moment.Format("2006-01-02")
	default:
		dated.Precision = timelines.Minute
		dated.Date = moment.Format("2006-01-02T15:04Z07:00")
	}
	if !timelines.Valid(dated) {
		dated.Caption = ""
		if !timelines.Valid(dated) {
			return nil
		}
	}
	return dated
}

// typesOf reads a type sent as one word or as several.
func typesOf(raw json.RawMessage) []string {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return []string{one}
	}
	var many []string
	_ = json.Unmarshal(raw, &many)
	return many
}

// AnnouncedCollection is the collection a note announces, by the object
// link an Anahita server gives the announcement of one (decision 55), or
// "".
func (n *ReceivedNote) AnnouncedCollection() string {
	var tags []Tag
	if json.Unmarshal(n.Tag, &tags) != nil {
		return ""
	}
	for _, tag := range tags {
		if tag.Type == "Link" && tag.MediaType == ObjectLinkType && tag.Href != "" {
			return tag.Href
		}
	}
	return ""
}
