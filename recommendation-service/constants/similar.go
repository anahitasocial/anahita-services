package constants

import "time"

// Related posts and similar profiles (roadmap row 215 of anahita-web): two
// nodes go together when the same edges lead to both. What people did on
// purpose counts most: putting posts in one collection, citing them in one
// article, tagging them alike. Nothing learned, nothing tracked, and no
// penalty for age: a post from 2019 that five people collected relates
// better than yesterday's.
//
// A post's are RELATED posts, of any kind: an article and a photo can
// belong together without looking alike. A profile's are SIMILAR profiles,
// of its own kind only: people for a person, groups for a group (the user,
// 2026-12-12).

// The kinds of related post that may be asked for alone: the photo posts,
// or every other kind, to go under them (the user, 2026-12-13).
const (
	KindPhoto = "photo"
	KindOther = "other"
)

// Why a post is related, as the answer names it.
const (
	// In the same collections or timelines. `ids` are those.
	ReasonCollectedTogether = "collected_together"
	// Cited by the same articles. `ids` are those.
	ReasonCitedTogether = "cited_together"
	// Cites the same posts.
	ReasonCitesTheSame = "cites_the_same"
	// Carries the same hashtags, the rarer the more. `ids` are those.
	ReasonSharesHashtags = "shares_hashtags"
	// At the same location. `ids` are those.
	ReasonSameLocation = "same_location"
	// By the same writer: filler, after what is related for a reason, and
	// never on its own.
	ReasonSameAuthor = "same_author"
)

// Why a profile is similar, as the answer names it.
const (
	// Posts of both are in the same collections or timelines. `ids` are
	// those.
	ReasonCollectedWith = "collected_with"
	// Posts of both are cited by the same articles. `ids` are those.
	ReasonCitedAlongside = "cited_alongside"
	// Both post with the same hashtags, the rarer the more. `ids` are
	// those.
	ReasonPostsAboutTheSame = "posts_about_the_same"
	// A group, an event or a channel with admins or hosts in common.
	ReasonSameAdmins = "same_admins"
	// At, or posting from, the same locations. `ids` are those.
	ReasonSameArea = "same_area"
)

// What each counts for, and the most it may: as Weights does for
// suggestions.
var RelatedWeights = map[string]Weight{
	ReasonCollectedTogether: {Each: 4, Most: 12},
	ReasonCitedTogether:     {Each: 4, Most: 12},
	ReasonCitesTheSame:      {Each: 2, Most: 8},
	ReasonSharesHashtags:    {Each: 1, Most: 6},
	ReasonSameLocation:      {Each: 2, Most: 4},
	ReasonSameAuthor:        {Each: 0.5, Most: 0.5},
}

// The reasons two posts go together that each person may weigh for
// themselves (roadmap row 216 of anahita-web), in the order to list them:
// all but the same author, which only breaks ties.
var RelatedWeighed = []string{
	ReasonCollectedTogether,
	ReasonCitedTogether,
	ReasonCitesTheSame,
	ReasonSharesHashtags,
	ReasonSameLocation,
}

// IsRelatedWeighed says whether a reason is one a person may weigh.
func IsRelatedWeighed(reason string) bool {
	for _, each := range RelatedWeighed {
		if each == reason {
			return true
		}
	}
	return false
}

// RelatedWeightsFor is the weights to rank somebody's related posts by: the
// service's own, with theirs in place of each they have set, as WeightsFor
// is for suggestions.
func RelatedWeightsFor(own map[string]float64) map[string]Weight {
	return weightsFrom(RelatedWeights, own)
}

var SimilarWeights = map[string]Weight{
	ReasonCollectedWith:     {Each: 3, Most: 12},
	ReasonCitedAlongside:    {Each: 3, Most: 12},
	ReasonPostsAboutTheSame: {Each: 1, Most: 8},
	ReasonSameAdmins:        {Each: 3, Most: 6},
	ReasonSameArea:          {Each: 1, Most: 3},
}

// The order reasons are given in when two count the same: what people did
// on purpose first.
var RelatedOrder = []string{
	ReasonCollectedTogether,
	ReasonCitedTogether,
	ReasonCitesTheSame,
	ReasonSharesHashtags,
	ReasonSameLocation,
	ReasonSameAuthor,
}

var SimilarOrder = []string{
	ReasonCollectedWith,
	ReasonCitedAlongside,
	ReasonSameAdmins,
	ReasonPostsAboutTheSame,
	ReasonSameArea,
}

// A hashtag on a post counts twice when it is on few posts, and not at all
// when it is on so many that it says nothing of what the post is about.
const (
	RareHashtagPosts   = 20
	CommonHashtagPosts = 500
)

// How many are sent at most, and what one must score to be sent at all:
// none, rather than weak ones. A post's related posts come nine to a
// page: of photos, the web app's grid of three rows of three (the user,
// 2026-12-13). A profile's similar profiles come three to a page, the
// three on its card (the user, 2026-12-13).
const (
	RelatedLimit = 9
	SimilarLimit = 3
	// The whole list of a post's related posts, and of a profile's similar
	// profiles, read a page at a time: in the light box, in a dialog (the
	// user, 2026-12-13).
	RelatedMost  = 100
	SimilarMost  = 100
	SimilarFloor = 2
	// How many each signal brings, before they are ranked together.
	SimilarCandidates = 100
)

// How long what is worked out is kept: it is the same for everybody, and
// only what a viewer may not see is taken out for them. A post's change
// as it is collected and cited; a profile's slowly.
const (
	RelatedKeptFor = time.Hour
	SimilarKeptFor = 24 * time.Hour
	// The most kept at once, in each; past it, the oldest go.
	SimilarKeptMost = 5000
)
