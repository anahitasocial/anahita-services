package bsky

import (
	"encoding/json"
	"testing"
	"time"
)

func readPost(t *testing.T, record string) *Post {
	t.Helper()
	post := &Post{}
	if err := json.Unmarshal([]byte(record), post); err != nil {
		t.Fatal(err)
	}
	return post
}

// What Bluesky lets change in a post, and what it does not
// (atproto, packages/bsky, post-edit.ts).
func TestAPostsChangeIsAllowedAsBlueskyAllowsIt(t *testing.T) {
	was := readPost(t, `{"$type":"app.bsky.feed.post","text":"Rocinante docks at Tycho","createdAt":"2026-12-16T05:00:00Z",
		"langs":["en"],"labels":{"values":[{"val":"nudity"}]},
		"facets":[{"index":{"byteStart":0,"byteEnd":9},"features":[{"$type":"app.bsky.richtext.facet#tag","tag":"rocinante"}]}],
		"embed":{"$type":"app.bsky.embed.images","images":[{"alt":"The ship","image":{"$type":"blob","ref":{"$link":"bafkrei1"},"mimeType":"image/jpeg","size":10}}]}}`)
	fixed, labels := was.Fixed(), was.LabelValues()
	if fixed == "" {
		t.Fatal("no fingerprint")
	}

	cases := []struct {
		what   string
		record string
		want   bool
	}{
		{"its words, languages, a facet's place and alt text", `{"$type":"app.bsky.feed.post","text":"The Rocinante docks at Tycho Station","createdAt":"2026-12-16T05:00:00Z",
			"langs":["en","fr"],"labels":{"values":[{"val":"nudity"},{"val":"graphic-media"}]},
			"facets":[{"index":{"byteStart":4,"byteEnd":13},"features":[{"$type":"app.bsky.richtext.facet#tag","tag":"rocinante"}]}],
			"embed":{"$type":"app.bsky.embed.images","images":[{"alt":"The ship, docked","image":{"$type":"blob","ref":{"$link":"bafkrei1"},"mimeType":"image/jpeg","size":10}}]}}`, true},
		{"a label taken away", `{"$type":"app.bsky.feed.post","text":"Rocinante docks at Tycho","createdAt":"2026-12-16T05:00:00Z",
			"langs":["en"],
			"facets":[{"index":{"byteStart":0,"byteEnd":9},"features":[{"$type":"app.bsky.richtext.facet#tag","tag":"rocinante"}]}],
			"embed":{"$type":"app.bsky.embed.images","images":[{"alt":"The ship","image":{"$type":"blob","ref":{"$link":"bafkrei1"},"mimeType":"image/jpeg","size":10}}]}}`, false},
		{"another picture", `{"$type":"app.bsky.feed.post","text":"Rocinante docks at Tycho","createdAt":"2026-12-16T05:00:00Z",
			"langs":["en"],"labels":{"values":[{"val":"nudity"}]},
			"facets":[{"index":{"byteStart":0,"byteEnd":9},"features":[{"$type":"app.bsky.richtext.facet#tag","tag":"rocinante"}]}],
			"embed":{"$type":"app.bsky.embed.images","images":[{"alt":"The ship","image":{"$type":"blob","ref":{"$link":"bafkrei2"},"mimeType":"image/jpeg","size":10}}]}}`, false},
		{"another hashtag", `{"$type":"app.bsky.feed.post","text":"Rocinante docks at Tycho","createdAt":"2026-12-16T05:00:00Z",
			"langs":["en"],"labels":{"values":[{"val":"nudity"}]},
			"facets":[{"index":{"byteStart":0,"byteEnd":9},"features":[{"$type":"app.bsky.richtext.facet#tag","tag":"tycho"}]}],
			"embed":{"$type":"app.bsky.embed.images","images":[{"alt":"The ship","image":{"$type":"blob","ref":{"$link":"bafkrei1"},"mimeType":"image/jpeg","size":10}}]}}`, false},
		{"another date", `{"$type":"app.bsky.feed.post","text":"Rocinante docks at Tycho","createdAt":"2026-12-16T05:01:00Z",
			"langs":["en"],"labels":{"values":[{"val":"nudity"}]},
			"facets":[{"index":{"byteStart":0,"byteEnd":9},"features":[{"$type":"app.bsky.richtext.facet#tag","tag":"rocinante"}]}],
			"embed":{"$type":"app.bsky.embed.images","images":[{"alt":"The ship","image":{"$type":"blob","ref":{"$link":"bafkrei1"},"mimeType":"image/jpeg","size":10}}]}}`, false},
	}
	for _, c := range cases {
		if got := EditAllowed(fixed, labels, readPost(t, c.record)); got != c.want {
			t.Errorf("%s: allowed %v, want %v", c.what, got, c.want)
		}
	}

	// Nothing known of what it was: nothing to check a change against.
	if EditAllowed("", labels, was) {
		t.Error("a change was allowed with no fingerprint to check it against")
	}
	// An empty list is the same as none.
	if readPost(t, `{"text":"a","createdAt":"x","facets":[]}`).Fixed() != readPost(t, `{"text":"b","createdAt":"x"}`).Fixed() {
		t.Error("an empty list of facets counted as a change")
	}
}

func TestAPostMayBeChangedInItsFirstFiveMinutes(t *testing.T) {
	posted := time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		after time.Duration
		want  bool
	}{{0, true}, {4 * time.Minute, true}, {5 * time.Minute, true}, {5*time.Minute + time.Second, false}, {-time.Second, false}} {
		if got := InEditWindow(posted, posted.Add(c.after)); got != c.want {
			t.Errorf("%v after: %v, want %v", c.after, got, c.want)
		}
	}
}
