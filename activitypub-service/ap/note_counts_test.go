package ap

import (
	"encoding/json"
	"strings"
	"testing"

	"anahita-libs/data/entities"
	"anahita-libs/federation"
	"anahita-libs/site"
)

// A post says how many like it and how many reposted it, as Mastodon
// reads a post's likes and shares: counts alone, with no context of their
// own inside the post, and never who.
func TestANoteSaysItsCounts(t *testing.T) {
	a := Addresses{Site: site.Addresses{Domain: "example.org", WebURL: "https://example.org", APIURL: "https://api.example.org"}}
	post := &entities.AnahitaNode{UUID: "218f3b80-4c96-49b1-8c6b-ec4098e3856a", Body: "Hello", LikesCount: 3, RepostCount: 2}
	author := &entities.AnahitaNode{UUID: "0b5d8c8e-6a8f-4c1e-9a52-6d3c1f0f2a11"}

	raw, err := json.Marshal(NewNote(a, post, author, federation.Links{}))
	if err != nil {
		t.Fatal(err)
	}
	var sent struct {
		Likes, Shares map[string]any
	}
	if err := json.Unmarshal(raw, &sent); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]struct {
		got   map[string]any
		total float64
	}{"likes": {sent.Likes, 3}, "shares": {sent.Shares, 2}} {
		if want.got["totalItems"] != want.total || want.got["type"] != "Collection" {
			t.Errorf("%s: %v", name, want.got)
		}
		if id, _ := want.got["id"].(string); !strings.HasSuffix(id, "/ap/notes/"+post.UUID+"/"+name) {
			t.Errorf("%s: id %q", name, id)
		}
		if _, ok := want.got["@context"]; ok {
			t.Errorf("%s: has a context of its own", name)
		}
		if len(want.got) != 3 {
			t.Errorf("%s: says more than its count: %v", name, want.got)
		}
	}
}
