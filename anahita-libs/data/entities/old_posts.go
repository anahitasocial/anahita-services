package entities

import "time"

// OldPosts is a person's choice to delete their old posts (roadmap row 132
// of anahita-web, docs/plans/old-posts.md): posts older than AfterDays go,
// but what is kept; 0 is off, as it is for everybody until they choose.
type OldPosts struct {
	AfterDays    int64
	KeepPinned   bool
	KeepSaved    bool
	KeepArticles bool
	// Posts with at least this many likes and reposts together are kept;
	// 0 keeps none for that.
	MinInteractions int64
	// Nothing is deleted before then: a day after it was turned on or
	// changed. Zero when it has never been chosen.
	StartsAt time.Time
}

// OldPostsAges are the ages a person may choose, in days: a month, three
// months, six months, a year and two years. 0 is off.
var OldPostsAges = []int64{30, 90, 180, 365, 730}

// OldPostsDelay is how long after it is turned on or changed the choice
// starts to delete: a day, so that nothing goes by surprise.
const OldPostsDelay = 24 * time.Hour

// OldPostsMinInteractions is the number of likes and reposts that keeps a
// post, at first; OldPostsMaxInteractions the most it may be set to.
const (
	OldPostsMinInteractions = 10
	OldPostsMaxInteractions = 10000
)

// The names of what is kept, in the API's `keep`.
const (
	OldPostsKeepPinned       = "pinned"
	OldPostsKeepSaved        = "saved"
	OldPostsKeepArticles     = "articles"
	OldPostsKeepInteractions = "interactions"
)

// DefaultOldPosts is the choice of somebody who has not chosen: off, and
// everything kept that can be.
func DefaultOldPosts() OldPosts {
	return OldPosts{
		KeepPinned:      true,
		KeepSaved:       true,
		KeepArticles:    true,
		MinInteractions: OldPostsMinInteractions,
	}
}

// IsOldPostsAge is whether days is off or one of the ages offered.
func IsOldPostsAge(days int64) bool {
	if days == 0 {
		return true
	}
	for _, each := range OldPostsAges {
		if each == days {
			return true
		}
	}
	return false
}

// SameChoice is whether two choices delete the same posts: when they do,
// saving one over the other does not put off the start.
func (o OldPosts) SameChoice(other OldPosts) bool {
	return o.AfterDays == other.AfterDays &&
		o.KeepPinned == other.KeepPinned &&
		o.KeepSaved == other.KeepSaved &&
		o.KeepArticles == other.KeepArticles &&
		o.MinInteractions == other.MinInteractions
}
