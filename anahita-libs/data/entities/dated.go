package entities

// Dated is a post's place in a timeline: its date, as precise as it is
// known, and a caption, as a gallery's wall card has (anahita-libs/timelines;
// docs/plans/done/collections.md, decision 58).
type Dated struct {
	// The date: `1912`, `1912-04`, `1912-04-15`, or a day and a time with
	// its zone, `1969-07-20T20:17Z`.
	Date string `json:"date"`
	// How precise the date is: `year`, `month`, `day` or `minute`.
	Precision string `json:"precision"`
	// Its caption, in the timeline: a few words or a short paragraph, its
	// lines kept. Empty when it has none: the post is shown as it is.
	Caption string `json:"caption,omitempty"`
}
