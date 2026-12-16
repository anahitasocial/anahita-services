package bsky

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// The note that was cut on Bluesky, with a link back (the user,
// 2026-12-16): 433 letters, which go as three parts, each a sentence, as
// the web app splits them.
const privacyNote = "Did you know that Anahita's privacy levels rest on two questions: is the viewer signed in, and how are they connected to you? A post, profile, collection or timeline can be visible to everyone, to people signed in to your server, to your followers, to people you follow, to mutual followers, or to you alone. The idea of “Local-only content” has been part of the design since Anahita was first written in PHP, more than 15 years ago."

func shownLength(markdown string) int {
	return utf8.RuneCountInString(NewOutPost(markdown, "", time.Time{}).Text)
}

// THE RULE THIS GUARDS (anahita-web roadmap row 224): a note too long for
// one post is split into parts that each fit, with nothing lost, at the
// end of a sentence where there is one.
func TestALongNoteIsSplitIntoPartsThatFit(t *testing.T) {
	parts := SplitWords(privacyNote, PostMax)
	if len(parts) != 3 {
		t.Fatalf("%d parts: %q", len(parts), parts)
	}
	for i, part := range parts {
		if n := shownLength(part); n > PostMax {
			t.Errorf("part %d is %d letters", i+1, n)
		}
	}
	if !strings.HasSuffix(parts[0], "to you?") || !strings.HasSuffix(parts[1], "alone.") {
		t.Errorf("the first part does not end at a sentence: %q", parts[0])
	}
	if strings.Join(parts, " ") != privacyNote {
		t.Errorf("words were lost or changed:\n%q", parts)
	}
}

func TestWordsThatFitAreOnePart(t *testing.T) {
	parts := SplitWords("  The beans are up  ", PostMax)
	if len(parts) != 1 || parts[0] != "The beans are up" {
		t.Errorf("got %q", parts)
	}
	if parts := SplitWords("", PostMax); len(parts) != 0 {
		t.Errorf("nothing made %q", parts)
	}
}

// A paragraph is where a split goes first, a link is never split, and the
// first part leaves room for what follows it.
func TestASplitKeepsParagraphsLinksAndRoom(t *testing.T) {
	first := strings.Repeat("Rocinante leaves Ceres. ", 6)
	second := strings.Repeat("Tycho station waits. ", 12)
	words := first + "\n\n" + second + " https://example.com/" + strings.Repeat("a", 40) + " #Expanse"
	parts := SplitWords(words, 250)
	if len(parts) < 2 || parts[0] != strings.TrimSpace(first) {
		t.Fatalf("the first part is not the first paragraph: %q", parts)
	}
	if n := shownLength(parts[0]); n > 250 {
		t.Errorf("the first part is %d letters, past the room left", n)
	}
	joined := strings.Join(parts, "|")
	if !strings.Contains(joined, "https://example.com/"+strings.Repeat("a", 40)) || !strings.Contains(joined, "#Expanse") {
		t.Errorf("a link or a hashtag was split: %q", parts)
	}
}

// Links count as Bluesky shows them, short: a note longer than 300 typed
// may fit as it is sent.
func TestLinksCountAsTheyAreShown(t *testing.T) {
	words := strings.Repeat("Moss ", 50) + "https://example.com/" + strings.Repeat("b", 80)
	if parts := SplitWords(words, PostMax); len(parts) != 1 {
		t.Errorf("a note that fits as it is shown was split: %q", parts)
	}
}

// A word longer than a whole post is cut where it must be, and nothing is
// lost.
func TestAWordLongerThanAPostIsCut(t *testing.T) {
	words := strings.Repeat("x", 700)
	parts := SplitWords(words, PostMax)
	if len(parts) != 3 || strings.Join(parts, "") != words {
		t.Fatalf("got %d parts", len(parts))
	}
	for _, part := range parts {
		if n := shownLength(part); n > PostMax {
			t.Errorf("a part is %d letters", n)
		}
	}
}
