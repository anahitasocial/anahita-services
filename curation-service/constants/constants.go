package constants

import (
	libs "anahita-libs/constants"
)

const (
	// A collection: posts of any kind, gathered and put in order
	// (docs/collections.md).
	NodeMediumCollectionType = libs.NodeMediumCollectionEntityType
	// A timeline: posts of any kind, each with a date and a caption,
	// in the order of their dates (anahita-libs/timelines).
	NodeMediumTimelineType = libs.NodeMediumTimelineEntityType
	CurationService        = libs.CurationService

	// The most posts one collection holds.
	MaxItems = 100
	// The most a profile pins to the top of its Collections tab.
	MaxPins = 6

	// How many posts one person puts in collections in an hour, every
	// attempt counted: each may tell an author. Two whole collections in
	// one sitting.
	ItemsPerHour = 200
	// The rate limit's scope, in Valkey.
	RateLimitScopeItems = "curation_items"

	// How often one person generates a timeline,
	// counted or made, in an hour: each is a feed read through.
	GatheringsPerHour = 60
	// Its scope, in Valkey.
	RateLimitScopeGather = "curation_gather"
)

// Kind is a kind of collection, each a node type of its own (docs/plans/
// collections.md, decision 23), served by the same handlers at a path of
// its own.
type Kind struct {
	// Its node type.
	Type string
	// The word for it: what the server offers, and a group's setting for
	// who may post one, name it by ("collection", "timeline").
	Name string
	// Whether its posts are in the order of their dates, each with a date
	// and a caption, rather than in the order somebody put them in.
	Dated bool
}

// Collection holds posts of any kind, in the order its editors choose.
var Collection = Kind{Type: NodeMediumCollectionType, Name: "collection"}

// Timeline holds posts of any kind, each with a date and a caption, in the
// order of their dates.
var Timeline = Kind{Type: NodeMediumTimelineType, Name: "timeline", Dated: true}
