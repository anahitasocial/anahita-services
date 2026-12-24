package ap

import (
	"strings"
	"testing"
)

const testGroup = "https://photos.example/groups/street"

// A post in a group names the group at the end of its words, in every
// language, so that Mastodon, which knows no groups, shows where it was
// posted.
func TestAPostInAGroupNamesItInItsWords(t *testing.T) {
	n := &Note{Content: "<p>A red patio</p>", ContentMap: map[string]string{"en": "<p>A red patio</p>"}}
	n.InGroup(testGroup, "@street@photos.example")

	want := `<p>A red patio</p><p><span class="h-card"><a href="https://photos.example/groups/street" class="u-url mention">@<span>street</span></a></span></p>`
	if n.Content != want {
		t.Errorf("content:\n got %s\nwant %s", n.Content, want)
	}
	if n.ContentMap["en"] != want {
		t.Errorf("content in English:\n got %s\nwant %s", n.ContentMap["en"], want)
	}
	if n.Audience != testGroup || len(n.To) != 1 || n.To[0] != testGroup {
		t.Errorf("addressed: audience %q, to %v", n.Audience, n.To)
	}
	if len(n.Tag) != 1 || n.Tag[0].Href != testGroup || n.Tag[0].Name != "@street@photos.example" {
		t.Errorf("tags: %+v", n.Tag)
	}
}

// Words that name the group already are left as they are.
func TestAPostThatNamesItsGroupIsNotChanged(t *testing.T) {
	words := `<p>For <span class="h-card"><a href="https://photos.example/groups/street" class="u-url mention">@<span>street</span></a></span></p>`
	n := &Note{Content: words, Tag: []Tag{{Type: "Mention", Href: testGroup, Name: "@street@photos.example"}}}
	n.InGroup(testGroup, "@street@photos.example")

	if n.Content != words {
		t.Errorf("content changed: %s", n.Content)
	}
	if len(n.Tag) != 1 {
		t.Errorf("tags: %+v", n.Tag)
	}
}

// A reply in a group's thread has the group in cc, and its words are left
// as they are.
func TestAReplyInAGroupKeepsItsWords(t *testing.T) {
	n := &Note{Content: "<p>Lovely</p>", InReplyTo: "https://photos.example/p/1"}
	n.InGroup(testGroup, "@street@photos.example")

	if n.Content != "<p>Lovely</p>" {
		t.Errorf("content changed: %s", n.Content)
	}
	if len(n.Cc) != 1 || n.Cc[0] != testGroup {
		t.Errorf("cc: %v", n.Cc)
	}
	if strings.Contains(n.Content, "mention") || len(n.Tag) != 0 {
		t.Errorf("mentioned: %+v", n.Tag)
	}
}
