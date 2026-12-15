package entities

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// A person's word filters (roadmap row 211 of anahita-web,
// docs/plans/word-filters.md): words and phrases that fold, blur or hide
// the posts they read, in the places they choose, until they end. As much
// as Mastodon and Pixelfed offer, with Pixelfed's limits. Theirs alone:
// nobody else is told, and nothing is sent to other servers.

// Where a filter applies.
const (
	// Every feed: Following, custom feeds, Explore, hashtag and location
	// pages, search and trending.
	FilterPlaceFeeds = "feeds"
	// The post a notification is about.
	FilterPlaceNotifications = "notifications"
	// The replies under a post.
	FilterPlaceThreads = "threads"
	// The posts on a profile's page.
	FilterPlaceProfiles = "profiles"
)

// FilterPlaces are the places, in the order the card lists them.
var FilterPlaces = []string{
	FilterPlaceFeeds,
	FilterPlaceNotifications,
	FilterPlaceThreads,
	FilterPlaceProfiles,
}

// What a filter does to a post it matches.
const (
	// Folds it to one line that opens it.
	FilterActionWarn = "warn"
	// Blurs its photos and videos.
	FilterActionBlur = "blur"
	// Leaves it out.
	FilterActionHide = "hide"
)

// FilterActions are the actions, the gentlest first.
var FilterActions = []string{FilterActionWarn, FilterActionBlur, FilterActionHide}

// FilterEnds are how long a filter may last, in seconds, Mastodon's own
// choices: 30 minutes, an hour, 6 hours, 12 hours, a day, a week. Never
// ending is none of them.
var FilterEnds = []int64{30 * 60, 60 * 60, 6 * 60 * 60, 12 * 60 * 60, 24 * 60 * 60, 7 * 24 * 60 * 60}

// Pixelfed's limits, the same here.
const (
	// WordFiltersMost is how many filters a person may have.
	WordFiltersMost = 20
	// FilterWordsMost is how many words or phrases a filter may hold.
	FilterWordsMost = 10
	// FilterWordShortest and FilterWordLongest are how long each may be,
	// in characters.
	FilterWordShortest = 2
	FilterWordLongest  = 40
	// FilterPostsMost is how many posts may be added to a filter one by
	// one.
	FilterPostsMost = 10
	// FilterNameLongest is how long a filter's name may be, in characters.
	FilterNameLongest = 100
	// FilterTextLongest is how much of a post's text is matched, in
	// characters: what comes after is not read.
	FilterTextLongest = 2500
)

// WordFilter is one filter.
type WordFilter struct {
	// Its number among its owner's filters, given when it is added.
	ID int64 `json:"id"`
	// What it is called, and what a folded post says: "Filtered: <name>".
	Name string `json:"name"`
	// The words and phrases it matches.
	Words []FilterWord `json:"words"`
	// Where it applies: one or more of FilterPlaces.
	Places []string `json:"places"`
	// What it does: one of FilterActions.
	Action string `json:"action"`
	// When it ends, or nil for never. An ended filter is kept, and matches
	// nothing until it is started again.
	EndsAt *time.Time `json:"ends_at,omitempty"`
	// Posts added to it one by one, which it matches whatever they say.
	Posts []int64 `json:"posts"`
}

// FilterWord is one word or phrase of a filter.
type FilterWord struct {
	Text string `json:"text"`
	// Matched as a whole word, with no letter or digit just before or
	// after it; otherwise anywhere, inside other words too.
	WholeWord bool `json:"whole_word"`
}

// FilterMatch is a filter that matched a post: said with the post, to the
// person whose filter it is alone.
type FilterMatch struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Action string `json:"action"`
	// The words of it the post has; none when the post was added to it.
	Words []string `json:"words"`
}

// Ended says whether a filter has ended by now.
func (f *WordFilter) Ended(now time.Time) bool {
	return f.EndsAt != nil && !f.EndsAt.After(now)
}

// AppliesIn says whether a filter applies in a place.
func (f *WordFilter) AppliesIn(place string) bool {
	return slices.Contains(f.Places, place)
}

// IsFilterPlace says whether place is one of the places.
func IsFilterPlace(place string) bool {
	return slices.Contains(FilterPlaces, place)
}

// formerPlaces are the two places Feeds took the place of on 2026-12-14:
// the home feed and custom feeds, and Explore and search. A filter saved
// before then still names them; it is read as naming Feeds, and saved so
// the next time it changes.
var formerPlaces = map[string]string{
	"home":   FilterPlaceFeeds,
	"public": FilterPlaceFeeds,
}

// CleanFilterPlaces is places as they are named now, each once, in the
// order given.
func CleanFilterPlaces(places []string) []string {
	cleaned := make([]string, 0, len(places))
	for _, place := range places {
		if now, ok := formerPlaces[place]; ok {
			place = now
		}
		if !slices.Contains(cleaned, place) {
			cleaned = append(cleaned, place)
		}
	}
	return cleaned
}

// IsFilterAction says whether action is one of the actions.
func IsFilterAction(action string) bool {
	return slices.Contains(FilterActions, action)
}

// IsFilterEnd says whether seconds is one of the lengths a filter may last.
func IsFilterEnd(seconds int64) bool {
	return slices.Contains(FilterEnds, seconds)
}

// CleanWordFilter trims a filter as a request gives it, drops a word given
// twice and a place named twice, and says what is wrong with it, or ""
// when nothing is. Its ID, end and posts are the caller's.
func CleanWordFilter(f *WordFilter) string {
	f.Name = strings.TrimSpace(f.Name)
	switch {
	case f.Name == "":
		return "a filter needs a name"
	case utf8.RuneCountInString(f.Name) > FilterNameLongest:
		return "a filter's name is 100 characters at most"
	}

	words := make([]FilterWord, 0, len(f.Words))
	seen := map[string]bool{}
	for _, word := range f.Words {
		word.Text = strings.Join(strings.Fields(word.Text), " ")
		length := utf8.RuneCountInString(word.Text)
		if length < FilterWordShortest || length > FilterWordLongest {
			return "each word or phrase is 2 to 40 characters"
		}
		if key := strings.ToLower(word.Text); !seen[key] {
			seen[key] = true
			words = append(words, word)
		}
	}
	f.Words = words
	if len(f.Words) > FilterWordsMost {
		return "a filter holds 10 words or phrases at most"
	}

	f.Places = CleanFilterPlaces(f.Places)
	for _, place := range f.Places {
		if !IsFilterPlace(place) {
			return "each place is feeds, notifications, threads or profiles"
		}
	}
	if len(f.Places) == 0 {
		return "a filter applies in one place at least"
	}

	if !IsFilterAction(f.Action) {
		return "the action is warn, blur or hide"
	}
	if f.Posts == nil {
		f.Posts = []int64{}
	}
	if len(f.Words) == 0 && len(f.Posts) == 0 {
		return "a filter needs a word or phrase"
	}
	return ""
}

// HiddenByFilter says whether one of the viewer's word filters hides a
// post where it was read, a repost by the post it repeats: marked so by
// the graph, which leaves it in the list so that the list's pages are
// counted as read, and left out when the answer is written.
func HiddenByFilter(node *AnahitaNode) bool {
	if node == nil {
		return false
	}
	matches := node.Filtered
	if node.Parent != nil && len(node.Parent.Filtered) > 0 {
		matches = append(slices.Clone(matches), node.Parent.Filtered...)
	}
	for _, match := range matches {
		if match.Action == FilterActionHide {
			return true
		}
	}
	return false
}

// ListPlace is where a list of posts of one kind is read: a profile's, or
// everybody's.
func ListPlace(ownerID int64) string {
	if ownerID > 0 {
		return FilterPlaceProfiles
	}
	return FilterPlaceFeeds
}
