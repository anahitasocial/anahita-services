package responses

import "time"

// OldPosts is a person's choice to delete their old posts (roadmap row 132
// of anahita-web).
type OldPosts struct {
	// Posts older than this many days go; 0 for off.
	AfterDays int64 `json:"after_days"`
	// What is kept, whatever its age: any of `pinned`, `saved`,
	// `articles` and `interactions`.
	Keep []string `json:"keep"`
	// The likes and reposts together that keep a post, when
	// `interactions` is kept.
	MinInteractions int64 `json:"min_interactions"`
	// When it starts to delete: a day after it was turned on or changed.
	// Null when off.
	StartsAt *time.Time `json:"starts_at"`
	// How many of their posts it takes by this time tomorrow: their posts,
	// the notes of their threads and their replies. Of the choice asked
	// about, when one was.
	WouldDelete int64 `json:"would_delete"`
}
