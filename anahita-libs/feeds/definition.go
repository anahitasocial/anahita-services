// Package feeds holds what a custom feed is made of: the definition somebody
// builds in the editor, and the rules it has to keep.
//
// A definition is data and never query text. feed-service checks it when it
// is saved, and graph-grpc-service reads it again with the same code before
// building a query from it, so nothing reaches the database that was not
// read into the fields below.
package feeds

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"unicode/utf8"

	"anahita-libs/constants"
	"anahita-libs/posts"
)

// The node a custom feed is kept as, with its definition in the node's meta.
const (
	NodeType = "node.feed.feed-service.generator.v1"
	Service  = "feed-service"
	// From a person to a feed they keep among the tabs of their home page,
	// with its place among them in the edge's meta. Keeping somebody else's
	// feed there is how a feed is followed.
	EdgePinType = "edge.feed.pin.v1"
)

// Limits. Constants: a feed is cheap to make and is read often.
const (
	// A feed of a region, or of every newsroom, is made of many of each
	// (the user, 2026-11-01). Actors, hashtags and locations are found by
	// index. A keyword is two LIKEs read through every post that does not
	// match: 40 cost about 2 seconds over 94,000 short posts when almost
	// none match, growing with both. A site far bigger needs an index
	// before it needs more of them.
	MaxActors    = 100
	MaxHashtags  = 40
	MaxKeywords  = 40
	MaxLocations = 40
	// How far around a point, in kilometres.
	MinRadiusKm = 1
	MaxRadiusKm = 500
	// The most reactions from others a post may be asked to have.
	MaxMinReactions = 1000
	// A keyword's length, in characters.
	MinKeywordLength = 2
	MaxKeywordLength = 50
	// How many feeds one person may own, and keep on their home page. The
	// same number, so that every feed somebody makes has a place there:
	// the feeds on the home page are the ones listed in the menu.
	MaxOwned  = 10
	MaxPinned = 10
	// Posts in a page of a feed.
	PageSize = 20
	MaxPage  = 40
)

// How what a post matches lets it in (roadmap row 149): all, every kind
// that is asked for, as feeds always were; or any, one of them. A
// definition that says nothing is all, so a feed saved before keeps its
// meaning.
const (
	MatchAll = "all"
	MatchAny = "any"
)

// Newest first, the one order there is. The key is kept in the definition so
// that another order is a value added here, and not a change of shape.
const OrderNewest = "newest"

// Definition is what a custom feed shows.
//
// Sources are added together: posts from whoever the feed's owner follows,
// and from the profiles named. With neither, the feed looks at the whole
// site, which it may only do through a hashtag, a keyword or a place.
//
// Filters narrow that, each kind in turn; inside a list, any one will do.
// With Match any, the sources, the hashtags, the keywords, the locations
// and the area are one list instead, and a post matching one is in: posts
// from Naomi, or anything tagged #ceres. The kinds of post and profile,
// the language and where it was written narrow either way. What is
// excluded is left out whatever else is true.
type Definition struct {
	Sources Sources `json:"sources"`
	Filters Filters `json:"filters"`
	Exclude Exclude `json:"exclude"`
	// Replies are left out unless asked for: they are read in their
	// thread.
	IncludeReplies bool   `json:"include_replies"`
	Order          string `json:"order"`
	// MatchAny, or nothing for all: whether a post must match every kind
	// of source and filter asked for, or one of them.
	Match string `json:"match,omitempty"`
}

type Sources struct {
	// Whoever the owner of the feed follows: people, groups and events.
	Following bool `json:"following"`
	// Profiles chosen by hand, of any kind.
	Actors []int64 `json:"actors"`
}

type Filters struct {
	// The kinds of profile a post is on: person, group, event. Empty for
	// any.
	ActorTypes []string `json:"actor_types"`
	// The kinds of post: note, article, topic, photo. Empty for every
	// kind.
	MediaTypes []string `json:"media_types"`
	Hashtags   []string `json:"hashtags_any"`
	Keywords   []string `json:"keywords_any"`
	Locations  []int64  `json:"locations_any"`
	// The language a post was written in, as its author said: "en", "fr".
	Language string `json:"language"`
	// Posts tied to a place within a distance of a point, or carrying a
	// location of their own there (the user, 2026-10-17: "a near me feed,
	// and set the radius"). Nil for anywhere.
	Near *Near `json:"near,omitempty"`
	// Where a post was written: "" anywhere, "here" on this installation,
	// "elsewhere" on another server, on the fediverse or Bluesky.
	Origin string `json:"origin,omitempty"`
	// Posts with at least this many reactions from people other than
	// their author: likes, replies and reposts (anahita-web roadmap row
	// 185, Explore's Posts tab). Not ranked by them: a post passes or not,
	// and stands where its date puts it. 0 for any.
	MinReactions int `json:"min_reactions,omitempty"`
	// Posts by people who chose to be discovered (Settings › Fediverse),
	// by their author, wherever they were posted.
	DiscoverableOnly bool `json:"discoverable_only,omitempty"`
	// Posts written by any of these profiles, wherever they were posted:
	// "every time I had a coffee", by me alone (the user, 2026-12-16). It
	// narrows whatever Match says, as the kinds of post do. Empty for
	// anybody.
	Authors []int64 `json:"authors,omitempty"`
}

// Near is a point and how far around it, in kilometres.
//
// Live, the point is wherever whoever reads the feed is, sent with each
// page they read and kept nowhere (the user, 2026-10-17: "read the location
// live rather than recording the point"): a feed of what is near me, for
// whoever reads it. Its point is kept empty, and set for one reading only
// (AtPoint).
type Near struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	RadiusKm  int     `json:"radius_km"`
	Live      bool    `json:"live,omitempty"`
}

// Where a post was written.
const (
	OriginHere      = "here"
	OriginElsewhere = "elsewhere"
)

type Exclude struct {
	Hashtags []string `json:"hashtags"`
	Keywords []string `json:"keywords"`
	Actors   []int64  `json:"actors"`
	// Posts by the feed's owner, and by or on profiles they follow or
	// asked to follow: what they have not found yet, as Explore's Posts
	// tab is read for whoever reads it (anahita-web roadmap row 185).
	Following bool `json:"following,omitempty"`
}

// The words a definition uses for kinds of post, and the types they stand
// for (anahita-libs/posts); and those for kinds of profile, below.
var mediaTypes = func() map[string]string {
	types := map[string]string{}
	for _, kind := range posts.Kinds {
		types[kind.Name] = kind.Type
	}
	return types
}()

var mediaOrder = []string{"note", "article", "topic", "photo", "video", "audio", "collection", "timeline"}

// A person is somebody here or on another server: a feed kept to posts on
// people's profiles has the posts of people followed on Mastodon and
// Bluesky too. A group is one here or on another server (roadmap row 73).
var actorTypes = map[string][]string{
	"person": {
		constants.NodeActorPersonEntityType,
		constants.NodeActorActivityPubPersonEntityType,
		constants.NodeActorATProtoPersonEntityType,
	},
	"group": {
		constants.NodeActorGroupEntityType,
		constants.NodeActorActivityPubGroupEntityType,
	},
	"event":   {constants.NodeActorEventEntityType},
	"channel": {constants.NodeActorChannelEntityType},
}

// Why a definition was refused, as a word the web app has wording for.
type Refusal string

func (r Refusal) Error() string { return string(r) }

const (
	RefusedMalformed     Refusal = "malformed"
	RefusedUnknownField  Refusal = "unknown_field"
	RefusedTooBroad      Refusal = "too_broad"
	RefusedTooManyActors Refusal = "too_many_actors"
	RefusedTooManyTags   Refusal = "too_many_hashtags"
	RefusedTooManyWords  Refusal = "too_many_keywords"
	RefusedTooManyPlaces Refusal = "too_many_locations"
	RefusedKeywordLength Refusal = "keyword_length"
	RefusedHashtag       Refusal = "invalid_hashtag"
	RefusedMediaType     Refusal = "unknown_media_type"
	RefusedActorType     Refusal = "unknown_actor_type"
	RefusedActor         Refusal = "invalid_actor"
	RefusedLocation      Refusal = "invalid_location"
	RefusedLanguage      Refusal = "invalid_language"
	RefusedOrder         Refusal = "unknown_order"
	RefusedMatch         Refusal = "unknown_match"
	RefusedNear          Refusal = "invalid_near"
	RefusedOrigin        Refusal = "unknown_origin"
	RefusedMinReactions  Refusal = "invalid_min_reactions"
)

// AsRefusal reports the reason in err, when it is one of the above.
func AsRefusal(err error) (Refusal, bool) {
	var refusal Refusal
	if errors.As(err, &refusal) {
		return refusal, true
	}

	return "", false
}

// Parse reads a definition from JSON, tidies it and checks it. A key it does
// not know is refused, so a definition never carries anything this code did
// not read.
func Parse(raw []byte) (*Definition, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, RefusedMalformed
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	def := &Definition{}
	if err := decoder.Decode(def); err != nil {
		if strings.Contains(err.Error(), "unknown field") {
			return nil, RefusedUnknownField
		}
		return nil, RefusedMalformed
	}
	// One value, and nothing after it.
	if decoder.More() {
		return nil, RefusedMalformed
	}

	if err := def.Check(); err != nil {
		return nil, err
	}

	return def, nil
}

// Check tidies a definition and says whether it may be kept: lists without
// repeats or blanks, hashtags as they are stored, and every limit held.
func (d *Definition) Check() error {
	var err error

	d.Sources.Actors = uniqueIDs(d.Sources.Actors)
	d.Exclude.Actors = uniqueIDs(d.Exclude.Actors)
	d.Filters.Authors = uniqueIDs(d.Filters.Authors)
	d.Filters.Locations = uniqueIDs(d.Filters.Locations)

	for _, id := range append(append(append([]int64{}, d.Sources.Actors...), d.Exclude.Actors...), d.Filters.Authors...) {
		if id <= 0 {
			return RefusedActor
		}
	}
	for _, id := range d.Filters.Locations {
		if id <= 0 {
			return RefusedLocation
		}
	}

	if d.Filters.Hashtags, err = cleanHashtags(d.Filters.Hashtags); err != nil {
		return err
	}
	if d.Exclude.Hashtags, err = cleanHashtags(d.Exclude.Hashtags); err != nil {
		return err
	}
	if d.Filters.Keywords, err = cleanKeywords(d.Filters.Keywords); err != nil {
		return err
	}
	if d.Exclude.Keywords, err = cleanKeywords(d.Exclude.Keywords); err != nil {
		return err
	}

	d.Filters.MediaTypes = uniqueWords(d.Filters.MediaTypes)
	for _, kind := range d.Filters.MediaTypes {
		if _, ok := mediaTypes[kind]; !ok {
			return RefusedMediaType
		}
	}
	// A channel was a website until roadmap row 147: a definition that
	// says website is read, and kept, as channel.
	for i, kind := range d.Filters.ActorTypes {
		if kind == "website" {
			d.Filters.ActorTypes[i] = "channel"
		}
	}
	d.Filters.ActorTypes = uniqueWords(d.Filters.ActorTypes)
	for _, kind := range d.Filters.ActorTypes {
		if _, ok := actorTypes[kind]; !ok {
			return RefusedActorType
		}
	}

	d.Filters.Language = strings.ToLower(strings.TrimSpace(d.Filters.Language))
	if !validLanguage(d.Filters.Language) {
		return RefusedLanguage
	}

	if near := d.Filters.Near; near != nil {
		if near.Latitude < -90 || near.Latitude > 90 || near.Longitude < -180 || near.Longitude > 180 ||
			near.RadiusKm < MinRadiusKm || near.RadiusKm > MaxRadiusKm {
			return RefusedNear
		}
	}
	d.Filters.Origin = strings.ToLower(strings.TrimSpace(d.Filters.Origin))
	switch d.Filters.Origin {
	case "", OriginHere, OriginElsewhere:
	default:
		return RefusedOrigin
	}

	if d.Filters.MinReactions < 0 || d.Filters.MinReactions > MaxMinReactions {
		return RefusedMinReactions
	}

	if d.Order == "" {
		d.Order = OrderNewest
	}
	if d.Order != OrderNewest {
		return RefusedOrder
	}

	// All is kept as nothing at all: a definition reads as it did before
	// row 149, to a service that has not yet heard of any.
	d.Match = strings.ToLower(strings.TrimSpace(d.Match))
	switch d.Match {
	case "", MatchAll:
		d.Match = ""
	case MatchAny:
	default:
		return RefusedMatch
	}

	switch {
	case len(d.Sources.Actors) > MaxActors, len(d.Exclude.Actors) > MaxActors, len(d.Filters.Authors) > MaxActors:
		return RefusedTooManyActors
	case len(d.Filters.Hashtags) > MaxHashtags, len(d.Exclude.Hashtags) > MaxHashtags:
		return RefusedTooManyTags
	case len(d.Filters.Keywords) > MaxKeywords, len(d.Exclude.Keywords) > MaxKeywords:
		return RefusedTooManyWords
	case len(d.Filters.Locations) > MaxLocations:
		return RefusedTooManyPlaces
	}

	// The whole site is looked at only through a hashtag, a keyword, a
	// place or an area, or as what was written here: the site's own
	// timeline (roadmap row 175); or as what people who chose to be
	// discovered wrote, here or elsewhere, as Explore's Posts are (anahita-web
	// roadmap row 185). A feed of everything from everywhere, or of every
	// photo, is not one.
	discovered := d.Filters.DiscoverableOnly
	if !d.HasSources() && !d.Narrows() && d.Filters.Origin != OriginHere && !discovered {
		return RefusedTooBroad
	}

	return nil
}

// ForgetPoint takes the point out of an area that is wherever its reader
// is: what is kept of a live feed is its radius.
func (d *Definition) ForgetPoint() {
	if near := d.Filters.Near; near != nil && near.Live {
		near.Latitude, near.Longitude = 0, 0
	}
}

// NeedsPoint says whether the feed's area is wherever its reader is, and
// no point was given for this reading.
func (d *Definition) NeedsPoint() bool {
	near := d.Filters.Near
	return near != nil && near.Live && near.Latitude == 0 && near.Longitude == 0
}

// AtPoint is the feed read around a point: where its reader is, for a live
// one, rounded to three decimals, about a hundred metres. A fixed area keeps
// its own. False for a point that is not one.
func (d *Definition) AtPoint(latitude, longitude float64) bool {
	near := d.Filters.Near
	if near == nil || !near.Live {
		return true
	}
	if latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 {
		return false
	}
	near.Latitude = math.Round(latitude*1000) / 1000
	near.Longitude = math.Round(longitude*1000) / 1000
	return true
}

// MatchesAny reports whether a post matching one source or filter is in.
func (d *Definition) MatchesAny() bool {
	return d.Match == MatchAny
}

// HasSources reports whether the feed names where its posts come from.
func (d *Definition) HasSources() bool {
	return d.Sources.Following || len(d.Sources.Actors) > 0
}

// Narrows reports whether the feed asks for a hashtag, a keyword, a place,
// an area or who wrote its posts.
func (d *Definition) Narrows() bool {
	return len(d.Filters.Hashtags) > 0 || len(d.Filters.Keywords) > 0 || len(d.Filters.Locations) > 0 ||
		d.Filters.Near != nil || len(d.Filters.Authors) > 0
}

// MediaEntityTypes is the types of post the feed shows: the ones chosen, or
// every kind when none was.
func (d *Definition) MediaEntityTypes() []string {
	kinds := d.Filters.MediaTypes
	if len(kinds) == 0 {
		kinds = mediaOrder
	}

	types := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		types = append(types, mediaTypes[kind])
	}

	return types
}

// ActorEntityTypes is the types of profile the feed is kept to, or nothing
// for any.
func (d *Definition) ActorEntityTypes() []string {
	types := make([]string, 0, len(d.Filters.ActorTypes))
	for _, kind := range d.Filters.ActorTypes {
		types = append(types, actorTypes[kind]...)
	}

	return types
}

// JSON is the definition as it is stored and sent, with every list present.
func (d *Definition) JSON() []byte {
	out := *d
	out.Sources.Actors = orEmptyIDs(out.Sources.Actors)
	out.Exclude.Actors = orEmptyIDs(out.Exclude.Actors)
	out.Filters.Locations = orEmptyIDs(out.Filters.Locations)
	out.Filters.Hashtags = orEmptyWords(out.Filters.Hashtags)
	out.Filters.Keywords = orEmptyWords(out.Filters.Keywords)
	out.Filters.MediaTypes = orEmptyWords(out.Filters.MediaTypes)
	out.Filters.ActorTypes = orEmptyWords(out.Filters.ActorTypes)
	out.Exclude.Hashtags = orEmptyWords(out.Exclude.Hashtags)
	out.Exclude.Keywords = orEmptyWords(out.Exclude.Keywords)

	raw, _ := json.Marshal(out)

	return raw
}

// A hashtag as its node's alias holds it: no "#", lower case. Letters,
// digits and "_" of any script, as the pattern that finds them in a post
// allows.
func cleanHashtags(tags []string) ([]string, error) {
	cleaned := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(tag), "#"))
		if tag == "" {
			continue
		}
		if utf8.RuneCountInString(tag) > 100 || strings.ContainsAny(tag, " \t\n#,%") {
			return nil, RefusedHashtag
		}
		cleaned = append(cleaned, tag)
	}

	return uniqueWords(cleaned), nil
}

func cleanKeywords(words []string) ([]string, error) {
	cleaned := make([]string, 0, len(words))
	for _, word := range words {
		word = strings.Join(strings.Fields(word), " ")
		if word == "" {
			continue
		}
		if length := utf8.RuneCountInString(word); length < MinKeywordLength || length > MaxKeywordLength {
			return nil, RefusedKeywordLength
		}
		cleaned = append(cleaned, word)
	}

	return uniqueWords(cleaned), nil
}

// "en", "fr", or with a region: "pt-br". Empty for any.
func validLanguage(tag string) bool {
	if tag == "" {
		return true
	}
	if len(tag) > 12 {
		return false
	}
	for _, r := range tag {
		if !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r != '-' {
			return false
		}
	}

	return true
}

func uniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	unique := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}

	return unique
}

func uniqueWords(words []string) []string {
	seen := make(map[string]bool, len(words))
	unique := make([]string, 0, len(words))
	for _, word := range words {
		key := strings.ToLower(word)
		if !seen[key] {
			seen[key] = true
			unique = append(unique, word)
		}
	}

	return unique
}

func orEmptyIDs(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

func orEmptyWords(words []string) []string {
	if words == nil {
		return []string{}
	}
	return words
}

// Explore is the feed of Explore's Posts tab (anahita-web roadmap row 185):
// what was written here and on other servers, in one list (the user,
// 2026-11-30), by people who chose to be discovered, with at least
// minReactions reactions from others that this server knows of, and
// without replies. Read with its reader as its owner, it leaves out their
// own posts and what they follow; a visitor follows nobody. Newest first,
// as every feed is: a post passes or not, and is never ranked.
func Explore(minReactions int) *Definition {
	minReactions = max(0, min(minReactions, MaxMinReactions))

	return &Definition{
		Filters: Filters{
			MinReactions:     minReactions,
			DiscoverableOnly: true,
		},
		Exclude: Exclude{Following: true},
		Order:   OrderNewest,
	}
}
