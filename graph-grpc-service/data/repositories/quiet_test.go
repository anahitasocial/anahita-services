package repositories

import (
	"strings"
	"testing"

	sq "github.com/Masterminds/squirrel"
)

// A photo put up into an album (roadmap row 66) is in no feed, for anybody,
// the administrators included, but its profile's Photos tab still lists it.
func TestAFeedLeavesOutQuietPosts(t *testing.T) {
	admin := testViewer(1)
	admin.PersonType = "super-administrator"
	for _, viewer := range []string{"registered", "admin"} {
		v := testViewer(7)
		if viewer == "admin" {
			v = admin
		}
		query := generatedSQL(t, func(sb sq.SelectBuilder) sq.SelectBuilder {
			return SetFeedAccessQuery(sb, v)
		})
		if !strings.Contains(query, "node.quiet = ?") {
			t.Fatalf("a feed for a %s viewer does not leave out quiet posts:\n%s", viewer, query)
		}
	}
}

func TestAProfilesListKeepsQuietPosts(t *testing.T) {
	query := generatedSQL(t, func(sb sq.SelectBuilder) sq.SelectBuilder {
		return listedAsAsked(sb, false, false, testViewer(7))
	})
	if strings.Contains(query, "quiet") {
		t.Fatalf("a profile's list leaves out quiet posts:\n%s", query)
	}
}
