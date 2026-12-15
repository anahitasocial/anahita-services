package wordfilters

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"anahita-libs/data/entities"
)

var now = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)

func filter(id int64, action string, words ...entities.FilterWord) entities.WordFilter {
	return entities.WordFilter{
		ID: id, Name: "Filter", Action: action, Words: words,
		Places: []string{entities.FilterPlaceFeeds}, Posts: []int64{},
	}
}

func word(text string) entities.FilterWord  { return entities.FilterWord{Text: text} }
func whole(text string) entities.FilterWord { return entities.FilterWord{Text: text, WholeWord: true} }

func matched(set *Set, text string) []string {
	words := []string{}
	for _, m := range set.Match(1, text) {
		words = append(words, m.Words...)
	}
	return words
}

// THE RULE THIS GUARDS: a word anywhere is found inside other words; a
// whole word only standing alone, in any script; case does not count, and
// accents do.
func TestWordsAndWholeWords(t *testing.T) {
	anywhere := For([]entities.WordFilter{filter(1, entities.FilterActionWarn, word("cat"))}, entities.FilterPlaceFeeds, now)
	alone := For([]entities.WordFilter{filter(1, entities.FilterActionWarn, whole("cat"))}, entities.FilterPlaceFeeds, now)

	cases := []struct {
		text            string
		anywhere, alone bool
	}{
		{"A cat on Ceres", true, true},
		{"CAT!", true, true},
		{"cats of Tycho Station", true, false},
		{"education", true, false},
		{"(cat)", true, true},
		{"cat_food", true, false},
	}
	for _, c := range cases {
		if got := len(anywhere.Match(1, c.text)) > 0; got != c.anywhere {
			t.Errorf("anywhere %q: %v", c.text, got)
		}
		if got := len(alone.Match(1, c.text)) > 0; got != c.alone {
			t.Errorf("whole word %q: %v", c.text, got)
		}
	}

	// Letters of any script count as letters.
	russian := For([]entities.WordFilter{filter(1, entities.FilterActionWarn, whole("кот"))}, entities.FilterPlaceFeeds, now)
	if len(russian.Match(1, "Кот дома")) == 0 || len(russian.Match(1, "котёнок")) != 0 {
		t.Error("a whole word in Cyrillic")
	}
	// Accents count: "resume" is not "résumé".
	if len(anywhere.Match(1, "")) != 0 {
		t.Error("nothing matched an empty text")
	}
	accent := For([]entities.WordFilter{filter(1, entities.FilterActionWarn, whole("resume"))}, entities.FilterPlaceFeeds, now)
	if len(accent.Match(1, "my résumé")) != 0 || len(accent.Match(1, "Resume play")) == 0 {
		t.Error("accents")
	}
}

// THE RULE THIS GUARDS: a word that starts or ends with a sign is found as
// written at that end, and signs in a word are not read as a pattern.
func TestSignsAndPhrases(t *testing.T) {
	set := For([]entities.WordFilter{filter(1, entities.FilterActionWarn, whole("#spoilers"), whole("C++"), whole("the expanse"), word("a.b"))}, entities.FilterPlaceFeeds, now)
	cases := map[string]string{
		"no#spoilers here":           "#spoilers",
		"learning C++ today":         "C++",
		"Watching The Expanse again": "the expanse",
		"a.b":                        "a.b",
	}
	for text, want := range cases {
		if got := matched(set, text); len(got) != 1 || got[0] != want {
			t.Errorf("%q: %v, not %q", text, got, want)
		}
	}
	if got := matched(set, "axb and the expanses"); len(got) != 0 {
		t.Errorf("a pattern read into a word, or a phrase inside a word: %v", got)
	}
}

// THE RULE THIS GUARDS: a filter applies only where it is set to, until it
// ends; a post added to it is matched whatever it says; hide wins.
func TestPlacesEndsPostsAndHide(t *testing.T) {
	ended := now.Add(-time.Minute)
	later := now.Add(time.Hour)
	warn := filter(1, entities.FilterActionWarn, word("ceres"))
	hide := filter(2, entities.FilterActionHide, word("tycho"))
	hide.EndsAt = &later
	gone := filter(3, entities.FilterActionHide, word("ceres"))
	gone.EndsAt = &ended
	posts := filter(4, entities.FilterActionBlur)
	posts.Posts = []int64{42}
	elsewhere := filter(5, entities.FilterActionHide, word("ceres"))
	elsewhere.Places = []string{entities.FilterPlaceThreads}

	set := For([]entities.WordFilter{warn, hide, gone, posts, elsewhere}, entities.FilterPlaceFeeds, now)
	found := set.Match(42, "From Ceres to Tycho")
	if len(found) != 3 || found[0].ID != 1 || found[1].ID != 2 || found[2].ID != 4 {
		t.Fatalf("matched %+v", found)
	}
	if len(found[2].Words) != 0 || found[0].Words[0] != "ceres" {
		t.Errorf("words %+v", found)
	}
	if !Hides(found) || Hides(found[:1]) {
		t.Error("hide wins, and only hide hides")
	}
	if For([]entities.WordFilter{gone}, entities.FilterPlaceFeeds, now) != nil {
		t.Error("an ended filter still applies")
	}
	if For([]entities.WordFilter{warn}, entities.FilterPlaceNotifications, now) != nil {
		t.Error("a filter applies where it is not set to")
	}
	var none *Set
	if none.Match(42, "Ceres") != nil {
		t.Error("no filters matched")
	}
}

// THE RULE THIS GUARDS: only the first 2,500 characters of a post are
// read, and its title, warning, link preview and pictures' descriptions
// are read with its body.
func TestWhatOfAPostIsRead(t *testing.T) {
	set := For([]entities.WordFilter{filter(1, entities.FilterActionWarn, word("ceres"))}, entities.FilterPlaceFeeds, now)
	if len(set.Match(1, strings.Repeat("é", entities.FilterTextLongest)+"ceres")) != 0 {
		t.Error("read past 2,500 characters")
	}
	if len(set.Match(1, strings.Repeat("é", entities.FilterTextLongest-5)+"ceres")) == 0 {
		t.Error("did not read up to 2,500 characters")
	}

	meta, _ := json.Marshal(map[string]any{"link_preview": map[string]string{"url": "https://example.org", "title": "Ceres news", "description": "the Belt"}})
	post := &entities.AnahitaNode{Name: "Title", Body: "Body", WarningText: "Warned", Meta: meta}
	text := Text(post, []string{"a picture of Eros"})
	for _, want := range []string{"Title", "Body", "Warned", "Ceres news", "the Belt", "a picture of Eros"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q not read in %q", want, text)
		}
	}
}

// THE RULE THIS GUARDS: a filter saved before Feeds, which names home or
// public, is read as naming Feeds, once.
func TestFormerPlacesAreFeeds(t *testing.T) {
	got := entities.CleanFilterPlaces([]string{"home", "notifications", "public", "threads"})
	want := []string{entities.FilterPlaceFeeds, entities.FilterPlaceNotifications, entities.FilterPlaceThreads}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("cleaned %v, want %v", got, want)
	}
	f := &entities.WordFilter{Name: "A", Action: "hide", Words: []entities.FilterWord{{Text: "ab"}}, Places: []string{"public"}}
	if wrong := entities.CleanWordFilter(f); wrong != "" || len(f.Places) != 1 || f.Places[0] != entities.FilterPlaceFeeds {
		t.Errorf("former place: %q %v", wrong, f.Places)
	}
}

// THE RULE THIS GUARDS: what a request gives is trimmed and checked, with
// Pixelfed's limits.
func TestCleanWordFilter(t *testing.T) {
	f := &entities.WordFilter{Name: "  Spoilers ", Action: "hide",
		Words:  []entities.FilterWord{{Text: " the   expanse "}, {Text: "The Expanse"}},
		Places: []string{"feeds", "feeds", "threads"}}
	if wrong := entities.CleanWordFilter(f); wrong != "" {
		t.Fatal(wrong)
	}
	if f.Name != "Spoilers" || len(f.Words) != 1 || f.Words[0].Text != "the expanse" || len(f.Places) != 2 || f.Posts == nil {
		t.Errorf("cleaned %+v", f)
	}

	wrongs := []entities.WordFilter{
		{Name: "", Action: "hide", Words: []entities.FilterWord{{Text: "ab"}}, Places: []string{"feeds"}},
		{Name: "A", Action: "fold", Words: []entities.FilterWord{{Text: "ab"}}, Places: []string{"feeds"}},
		{Name: "A", Action: "hide", Words: []entities.FilterWord{{Text: "a"}}, Places: []string{"feeds"}},
		{Name: "A", Action: "hide", Words: []entities.FilterWord{{Text: strings.Repeat("a", 41)}}, Places: []string{"feeds"}},
		{Name: "A", Action: "hide", Words: []entities.FilterWord{{Text: "ab"}}, Places: []string{}},
		{Name: "A", Action: "hide", Words: []entities.FilterWord{{Text: "ab"}}, Places: []string{"inbox"}},
		{Name: "A", Action: "hide", Places: []string{"feeds"}},
	}
	for i := range wrongs {
		if entities.CleanWordFilter(&wrongs[i]) == "" {
			t.Errorf("%d taken: %+v", i, wrongs[i])
		}
	}
	many := &entities.WordFilter{Name: "A", Action: "hide", Places: []string{"feeds"}}
	for i := 0; i < 11; i++ {
		many.Words = append(many.Words, entities.FilterWord{Text: strings.Repeat("a", 2+i)})
	}
	if entities.CleanWordFilter(many) == "" {
		t.Error("eleven words taken")
	}
}
