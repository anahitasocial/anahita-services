package repositories

import (
	"strings"
	"testing"

	sq "github.com/Masterminds/squirrel"
)

// Explore, for somebody signed in, leaves out the viewer and whoever they
// follow or asked to follow; a visitor's list is as it was.
func TestUnfollowedLeavesOutTheViewerAndWhoTheyFollow(t *testing.T) {
	query := generatedSQL(t, func(b sq.SelectBuilder) sq.SelectBuilder {
		return setUnfollowedQuery(b, 5)
	})
	for _, want := range []string{"node.id <> ?", "NOT EXISTS", "followed.node_a_id = ?", "followed.node_b_id = node.id"} {
		if !strings.Contains(query, want) {
			t.Errorf("the query lacks %q:\n%s", want, query)
		}
	}

	visitor := generatedSQL(t, func(b sq.SelectBuilder) sq.SelectBuilder {
		return setUnfollowedQuery(b, 0)
	})
	if strings.Contains(visitor, "WHERE") {
		t.Errorf("a visitor's list is narrowed:\n%s", visitor)
	}
}
