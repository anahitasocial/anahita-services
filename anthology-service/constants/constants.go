package constants

import (
	libs "anahita-libs/constants"
)

const (
	// A collection: posts of any kind, gathered and put in order
	// (docs/collections.md).
	NodeMediumCollectionType = libs.NodeMediumCollectionEntityType
	// An album: photo posts alone, read as their pictures.
	NodeMediumAlbumType = libs.NodeMediumAlbumEntityType
	AnthologyService    = libs.AnthologyService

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

// Kind is a kind of collection, each a node type of its own (docs/plans/
// collections.md, decision 23), served by the same handlers at a path of
// its own: what it is, the word for it, and what it may hold.
type Kind struct {
	// Its node type.
	Type string
	// The word for it: what the server offers, and a group's setting for
	// who may post one, name it by ("collection", "album").
	Name string
	// The types of post it holds; none, any but a reply and a collection
	// of any kind.
	Holds []string
}

// Collection holds posts of any kind.
var Collection = Kind{Type: NodeMediumCollectionType, Name: "collection"}

// Album holds photo posts alone.
var Album = Kind{Type: NodeMediumAlbumType, Name: "album", Holds: []string{libs.NodeMediumPhotoEntityType}}

// Kinds is every kind of collection.
var Kinds = []Kind{Collection, Album}

// IsCollection says whether a type is a collection of any kind, which no
// collection holds.
func IsCollection(nodeType string) bool {
	for _, kind := range Kinds {
		if kind.Type == nodeType {
			return true
		}
	}
	return false
}

// MayHold says whether a kind of collection may hold a post of this type.
func (k Kind) MayHold(nodeType string) bool {
	if IsCollection(nodeType) {
		return false
	}
	if len(k.Holds) == 0 {
		return true
	}
	for _, each := range k.Holds {
		if each == nodeType {
			return true
		}
	}
	return false
}
