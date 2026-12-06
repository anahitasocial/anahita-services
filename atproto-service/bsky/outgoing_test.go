package bsky

import (
	"anahita-libs/data/entities"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestWhatIsWrittenHereAsABlueskyPost(t *testing.T) {
	at := time.Date(2026, 10, 13, 6, 0, 0, 0, time.UTC)
	post := NewOutPost("Café **news**: [the story](https://example.com/a?b=1) and https://example.org/x. See #garden, not a#b\n\n> quoted\\_words", "en", at)

	// The address standing alone shown short, as Bluesky's app shows it
	// (roadmap row 144).
	want := "Café news: the story and example.org/x. See #garden, not a#b\n\nquoted_words"
	if post.Text != want {
		t.Fatalf("text %q\nwant %q", post.Text, want)
	}
	if post.Type != "app.bsky.feed.post" || post.CreatedAt != "2026-10-13T06:00:00.000Z" || len(post.Langs) != 1 || post.Langs[0] != "en" {
		t.Errorf("%+v", post)
	}

	// Each stretch is where its words are, counted in bytes.
	marked := map[string]string{}
	for _, facet := range post.Facets {
		words := post.Text[facet.Index.ByteStart:facet.Index.ByteEnd]
		for _, feature := range facet.Features {
			marked[words] = feature["uri"] + feature["tag"]
		}
	}
	for words, is := range map[string]string{
		"the story":     "https://example.com/a?b=1",
		"example.org/x": "https://example.org/x",
		"#garden":       "garden",
	} {
		if marked[words] != is {
			t.Errorf("%q marked as %q, want %q (%v)", words, marked[words], is, marked)
		}
	}
	if len(post.Facets) != 3 {
		t.Errorf("%d stretches marked", len(post.Facets))
	}
}

// A long address is shown as 23 characters, what it costs here, and leads
// to the whole of it.
func TestALongLinkIsShownShort(t *testing.T) {
	address := "https://www.example.org/2026/11/08/the-long-walk-up-to-the-ring?utm_source=anahita"
	if shown := ShortLink(address); shown != "example.org/2026/11/08…" || len([]rune(shown)) != 23 {
		t.Errorf("shown as %q", shown)
	}
	post := NewOutPost("Read "+address, "", time.Now())
	if post.Text != "Read example.org/2026/11/08…" || len(post.Facets) != 1 || post.Facets[0].Features[0]["uri"] != address {
		t.Errorf("%q %+v", post.Text, post.Facets)
	}
}

func TestOnlyTenHashtagsAreMarked(t *testing.T) {
	post := NewOutPost("#a1 #a2 #a3 #a4 #a5 #a6 #a7 #a8 #a9 #a10 #A1 #a11", "", time.Now())

	if post.Text != "#a1 #a2 #a3 #a4 #a5 #a6 #a7 #a8 #a9 #a10 #A1 #a11" {
		t.Fatalf("text %q", post.Text)
	}
	// #A1 is #a1 again, and marked; #a11 is the eleventh, and a word.
	if len(post.Facets) != 11 {
		t.Errorf("%d marked", len(post.Facets))
	}
	last := post.Facets[len(post.Facets)-1]
	if words := post.Text[last.Index.ByteStart:last.Index.ByteEnd]; words != "#A1" {
		t.Errorf("last marked %q", words)
	}
}

func TestAPostTooLongIsCut(t *testing.T) {
	long := strings.Repeat("é", 290) + " [a link at the end](https://example.com/far)"
	post := NewOutPost(long, "und", time.Now())

	if got := len([]rune(post.Text)); got != PostMax || !strings.HasSuffix(post.Text, "…") || !post.Cut {
		t.Errorf("%d letters, ending %q, cut %v", got, post.Text[len(post.Text)-8:], post.Cut)
	}
	// The link the cut ran through is words, and no language is claimed
	// that is not known.
	if len(post.Facets) != 0 || post.Langs != nil {
		t.Errorf("facets %v, langs %v", post.Facets, post.Langs)
	}

	short := NewOutPost("[all of it](https://example.com)", "", time.Now())
	if len(short.Facets) != 1 || short.Text != "all of it" || short.Cut {
		t.Errorf("%+v", short)
	}
}

func TestAPostCutEndsWithALinkToTheRest(t *testing.T) {
	address := "https://example.com/photos/90"
	label := "example.com/photos/90"

	long := NewOutPost(strings.Repeat("é", 280)+" [a link](https://example.com/far) and more words", "und", time.Now())
	long.EndWithLink(label, address)
	if got := len([]rune(long.Text)); got != PostMax || !strings.HasSuffix(long.Text, "…\n\n"+label) || !long.Cut {
		t.Errorf("%d letters: %q", got, long.Text)
	}
	if len(long.Facets) != 1 || long.Text[long.Facets[0].Index.ByteStart:long.Facets[0].Index.ByteEnd] != label ||
		long.Facets[0].Features[0]["uri"] != address {
		t.Errorf("facets %+v", long.Facets)
	}

	// Short enough already: its words and links are kept as they were.
	short := NewOutPost("See [this](https://example.com/a)", "und", time.Now())
	short.EndWithLink(label, address)
	if short.Text != "See this\n\n"+label || len(short.Facets) != 2 || short.Cut {
		t.Errorf("%q %+v", short.Text, short.Facets)
	}
	if end := short.Facets[1].Index; short.Text[end.ByteStart:end.ByteEnd] != label {
		t.Errorf("the link marks %q", short.Text[end.ByteStart:end.ByteEnd])
	}

	// No words: the link alone.
	empty := NewOutPost("", "und", time.Now())
	empty.EndWithLink(label, address)
	if empty.Text != label || empty.Facets[0].Index.ByteStart != 0 {
		t.Errorf("%q %+v", empty.Text, empty.Facets)
	}
}

func TestNamesOfRecordsSortAsTheyWereMade(t *testing.T) {
	before := ""
	for i := 0; i < 200; i++ {
		name := NewTID()
		if len(name) != 13 || !ValidRkey(name) || name <= before {
			t.Fatalf("%q after %q", name, before)
		}
		before = name
	}
}

// A post's content warning goes to Bluesky as a self-label, which has its
// pictures blurred there for those who asked to be warned (roadmap row 122),
// and as Bluesky reads its own posts' labels.
func TestAWarningGoesAsASelfLabel(t *testing.T) {
	post := NewOutPost("Fresh coffee", "en", time.Time{})
	post.WithLabel("graphic-media")
	sent, _ := json.Marshal(post)
	if !strings.Contains(string(sent), `"labels":{"$type":"com.atproto.label.defs#selfLabels","values":[{"val":"graphic-media"}]}`) {
		t.Errorf("labels: %s", sent)
	}
	read := &Post{}
	if err := json.Unmarshal(sent, read); err != nil || !read.IsSensitive() {
		t.Errorf("not read back as one to warn of: %v", err)
	}

	plain := NewOutPost("Fresh coffee", "en", time.Time{})
	plain.WithLabel("")
	if sent, _ := json.Marshal(plain); strings.Contains(string(sent), "labels") {
		t.Errorf("no warning, but: %s", sent)
	}
}

// Names are marked as who they are on Bluesky: an account by its DID, a
// page for somebody it has none for, and nothing for nobody it knows; a
// name in a link stays the link's (roadmap row 199).
func TestNamesAreMarkedAsWhoTheyAreOnBluesky(t *testing.T) {
	post := NewOutPost("Hi @worf.bsky.social, @rastin, @alice@mastodon.social and @nobody, see [@worf](https://example.org/w) #trek", "", time.Time{})
	post.WithMentions(func(m entities.Mention) Mentioned {
		switch {
		case m.IsBluesky() && m.User == "worf.bsky.social":
			return Mentioned{DID: "did:plc:worf"}
		case m.Host == "" && m.User == "rastin":
			return Mentioned{DID: "did:plc:rastin"}
		case m.Host == "mastodon.social":
			return Mentioned{Page: "https://example.org/@alice@mastodon.social"}
		}
		return Mentioned{}
	})

	var got []string
	last := -1
	for _, facet := range post.Facets {
		if facet.Index.ByteStart < last {
			t.Errorf("facets out of order: %+v", post.Facets)
		}
		last = facet.Index.ByteStart
		words := post.Text[facet.Index.ByteStart:facet.Index.ByteEnd]
		feature := facet.Features[0]
		got = append(got, words+" "+feature["did"]+feature["uri"]+feature["tag"])
	}
	want := []string{
		"@worf.bsky.social did:plc:worf",
		"@rastin did:plc:rastin",
		"@alice@mastodon.social https://example.org/@alice@mastodon.social",
		"@worf https://example.org/w",
		"#trek trek",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
