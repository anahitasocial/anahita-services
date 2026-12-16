package bsky

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// A note too long for one post on Bluesky goes there as a thread of its
// own, each part answering the one before, and is never cut with a link
// back to the rest here (anahita-web roadmap row 224). The web app splits
// a note going to Bluesky before it is posted; this is for whatever comes
// some other way, by the API or from an older page.

// SplitWords is Markdown split into the parts of a thread: each PostMax
// letters or fewer as Bluesky is sent them (NewOutPost), the first `first`
// or fewer, which leaves room for what follows it. It splits at a
// paragraph, then at the end of a sentence, then at a space, as the web
// app does (utils/threadSplit.js), and never inside a link, an address or
// a hashtag. A word longer than a whole post is cut where it must be.
// Words that fit are one part, as they are.
func SplitWords(markdown string, first int) []string {
	rest := strings.TrimSpace(strings.ReplaceAll(markdown, "\r\n", "\n"))
	limit := first
	if limit <= 0 || limit > PostMax {
		limit = PostMax
	}
	var parts []string
	for rest != "" {
		if fits(rest, limit) {
			parts = append(parts, rest)
			break
		}
		at := splitAt(rest, limit)
		if part := strings.TrimSpace(rest[:at]); part != "" {
			parts = append(parts, part)
		}
		rest = strings.TrimSpace(rest[at:])
		limit = PostMax
	}
	return parts
}

// fits says whether Markdown is `limit` letters or fewer as Bluesky is
// sent it.
func fits(markdown string, limit int) bool {
	post := NewOutPost(markdown, "", time.Time{})
	return !post.Cut && utf8.RuneCountInString(post.Text) <= limit
}

// splitAt is where the first part of `markdown` ends, a byte index: the
// last place that fits, preferring a paragraph's end, then a sentence's,
// then any space; never so early that a part is a few words when the next
// is full.
func splitAt(markdown string, limit int) int {
	// Where a link, an address or a hashtag is: not to be split.
	tokens := outToken.FindAllStringIndex(markdown, -1)
	inside := func(at int) bool {
		for _, token := range tokens {
			if token[0] < at && at < token[1] {
				return true
			}
		}
		return false
	}
	enough := limit / 3

	var paragraph, sentence, space int
	letters := 0
	for at, letter := range markdown {
		letters++
		if !unicode.IsSpace(letter) || at == 0 || inside(at) {
			continue
		}
		// Past three posts' worth, nothing further can fit.
		if letters > 3*PostMax {
			break
		}
		if !fits(markdown[:at], limit) {
			continue
		}
		space = at
		if letters < enough {
			continue
		}
		if strings.HasPrefix(markdown[at:], "\n\n") {
			paragraph = at
		}
		if endsSentence(markdown[:at]) {
			sentence = at
		}
	}
	switch {
	case paragraph > 0:
		return paragraph
	case sentence > 0:
		return sentence
	case space > 0:
		return space
	}

	// One word longer than a post: cut at the last letter that fits.
	cut := 0
	for at := range markdown {
		if at > 0 && !fits(markdown[:at], limit) {
			break
		}
		cut = at
	}
	if cut == 0 {
		_, size := utf8.DecodeRuneInString(markdown)
		return size
	}
	return cut
}

// endsSentence says whether words end a sentence, a closing quote or
// bracket after its mark included.
func endsSentence(words string) bool {
	words = strings.TrimRight(words, " \t")
	words = strings.TrimRight(words, `"')]”’»`)
	last, _ := utf8.DecodeLastRuneInString(words)
	return strings.ContainsRune(".!?…。！？", last)
}
