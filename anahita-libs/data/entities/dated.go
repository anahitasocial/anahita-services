package entities

// Dated is a post's place in a timeline: its date, as precise as it is
// known, and a short label (anahita-libs/timelines).
type Dated struct {
	// The date: `1912`, `1912-04`, `1912-04-15`, or a day and a time with
	// its zone, `1969-07-20T20:17Z`.
	Date string `json:"date"`
	// How precise the date is: `year`, `month`, `day` or `minute`.
	Precision string `json:"precision"`
	// A short label: "Launch", "Stage 2". Empty when it has none.
	Label string `json:"label,omitempty"`
}
