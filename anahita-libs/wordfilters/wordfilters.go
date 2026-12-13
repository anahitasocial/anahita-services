// Package wordfilters matches posts against a person's word filters
// (roadmap row 211 of anahita-web, docs/plans/word-filters.md), the same
// way wherever posts are read: graph-grpc-service for lists of posts,
// notification-service for what notifications are about.
//
// Each filter that applies in a place is made into one pattern, as
// Mastodon and Pixelfed do: Go's regexp, which runs in time linear in the
// text, so that neither a long post nor a strange word can slow a server
// down. Case does not count; accents do, as on Mastodon.
package wordfilters

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"anahita-libs/data/entities"
	"anahita-libs/linkpreviews"
)

// Set is the filters of one person that apply in one place now, ready to
// match. A nil Set matches nothing.
type Set struct {
	filters []compiled
}

type compiled struct {
	filter  entities.WordFilter
	pattern *regexp.Regexp
	// The word each of the pattern's groups is, by group.
	words []string
	posts map[int64]bool
}

// For is the filters that apply in a place at a time, nil when there are
// none.
func For(filters []entities.WordFilter, place string, now time.Time) *Set {
	set := &Set{}
	for _, filter := range filters {
		if filter.Ended(now) || !filter.AppliesIn(place) {
			continue
		}
		c := compiled{filter: filter, posts: map[int64]bool{}}
		for _, id := range filter.Posts {
			c.posts[id] = true
		}
		c.pattern, c.words = pattern(filter.Words)
		set.filters = append(set.filters, c)
	}
	if len(set.filters) == 0 {
		return nil
	}
	return set
}

// pattern is one expression for a filter's words, each word a group of
// its own so that the one found can be named, or nil for a filter of posts
// alone.
func pattern(words []entities.FilterWord) (*regexp.Regexp, []string) {
	if len(words) == 0 {
		return nil, nil
	}
	parts := make([]string, 0, len(words))
	named := make([]string, 0, len(words))
	for _, word := range words {
		parts = append(parts, wordPattern(word))
		named = append(named, word.Text)
	}
	return regexp.MustCompile(`(?i)` + strings.Join(parts, "|")), named
}

// Neither a letter nor a digit, in any script: what a whole word has
// before and after it.
const (
	notWordChar = `[^\p{L}\p{N}_]`
	wordStart   = `(?:^|` + notWordChar + `)`
	wordEnd     = `(?:$|` + notWordChar + `)`
)

// wordPattern is one word as an expression, in a group. A whole word has
// no letter or digit just before or after it, at an end where it starts or
// ends with one: "#spoilers" is found after any letter, as written, and
// "C++" before one.
func wordPattern(word entities.FilterWord) string {
	quoted := `(` + regexp.QuoteMeta(word.Text) + `)`
	if !word.WholeWord {
		return quoted
	}
	first, _ := utf8.DecodeRuneInString(word.Text)
	last, _ := utf8.DecodeLastRuneInString(word.Text)
	if isWordChar(first) {
		quoted = wordStart + quoted
	}
	if isWordChar(last) {
		quoted += wordEnd
	}
	return `(?:` + quoted + `)`
}

func isWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_'
}

// Match is the filters a post matches, by its id and its text, in the
// order they were made: each with the first of its words the post has, or
// none when the post was added to it. Nil when none does.
func (s *Set) Match(postID int64, text string) []entities.FilterMatch {
	if s == nil {
		return nil
	}
	text = clip(text)

	var matches []entities.FilterMatch
	for _, c := range s.filters {
		match := entities.FilterMatch{
			ID: c.filter.ID, Name: c.filter.Name, Action: c.filter.Action, Words: []string{},
		}
		found := c.posts[postID]
		if c.pattern != nil {
			if groups := c.pattern.FindStringSubmatchIndex(text); groups != nil {
				found = true
				for i, word := range c.words {
					if groups[2*(i+1)] >= 0 {
						match.Words = append(match.Words, word)
						break
					}
				}
			}
		}
		if found {
			matches = append(matches, match)
		}
	}
	return matches
}

// clip is the part of a text that is matched: its first characters, as
// many as entities.FilterTextLongest.
func clip(text string) string {
	if len(text) <= entities.FilterTextLongest {
		return text
	}
	count := 0
	for i := range text {
		if count == entities.FilterTextLongest {
			return text[:i]
		}
		count++
	}
	return text
}

// Hides says whether a post with these matches is left out: whether any of
// them hides. Hide wins over Warn, which wins over Blur.
func Hides(matches []entities.FilterMatch) bool {
	for _, match := range matches {
		if match.Action == entities.FilterActionHide {
			return true
		}
	}
	return false
}

// Text is what of a post is matched: its title, its body, the words of an
// Other warning, its link preview's title and description, and its
// pictures' descriptions, as Mastodon matches a post's text, warning and
// media descriptions.
func Text(post *entities.AnahitaNode, altTexts []string) string {
	if post == nil {
		return ""
	}
	parts := []string{post.Name, post.Body, post.WarningText}
	if preview := linkpreviews.FromMeta(post.Meta); preview != nil {
		parts = append(parts, preview.Title, preview.Description)
	}
	parts = append(parts, altTexts...)

	kept := parts[:0]
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, "\n")
}
