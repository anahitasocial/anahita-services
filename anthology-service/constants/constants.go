package constants

import (
	libs "anahita-libs/constants"
)

const (
	// A collection: posts of any kind, gathered and put in order
	// (docs/collections.md).
	NodeMediumCollectionType = libs.NodeMediumCollectionEntityType
	AnthologyService         = libs.AnthologyService

	// The most posts one collection holds.
	MaxItems = 100
	// The most a profile pins to the top of its Collections tab.
	MaxPins = 6

	// How many posts one person puts in collections in an hour, every
	// attempt counted: each may tell an author. Two whole collections in
	// one sitting.
	ItemsPerHour = 200
	// The rate limit's scope, in Valkey.
	RateLimitScopeItems = "anthology_items"
)
