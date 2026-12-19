package repositories

import (
	"anahita-libs/data/entities"
	"strings"
	"testing"

	sq "github.com/Masterminds/squirrel"
)

// limiting says these servers are limited for the rest of a test.
func limiting(t *testing.T, names ...string) {
	before := limitedServers
	limitedServers = func() []string { return names }
	t.Cleanup(func() { limitedServers = before })
}

// With no server limited, nothing is added to a list's query.
func TestNoLimitedServerChangesNothing(t *testing.T) {
	limiting(t)
	query := generatedSQL(t, func(b sq.SelectBuilder) sq.SelectBuilder {
		return SetLimitedQuery(b, &entities.Viewer{ID: 5})
	})
	if strings.Contains(query, "WHERE") {
		t.Errorf("narrowed with none limited:\n%s", query)
	}
}

// A limited server's rows are left out, a name under it too; for somebody
// signed in, unless they follow the profile, who wrote it or whose
// profile it is on.
func TestALimitedServerIsLeftOut(t *testing.T) {
	limiting(t, "loud.example")

	viewer := sq.Select("node.id").From("nodes AS node")
	viewer = SetLimitedQuery(viewer, &entities.Viewer{ID: 5})
	sqlText, args, err := viewer.ToSql()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"NOT (node.origin_domain IS NOT NULL", "IN (?)", "LIKE ?", "limited_followed.node_a_id = ?",
		"IN (node.id, COALESCE(node.owner_id, 0), COALESCE(node.created_by, 0))"} {
		if !strings.Contains(sqlText, want) {
			t.Errorf("the query lacks %q:\n%s", want, sqlText)
		}
	}
	if len(args) != 4 || args[0] != "loud.example" || args[1] != "%.loud.example" || args[3] != int64(5) {
		t.Errorf("args %v", args)
	}

	// A visitor follows nobody: left out whole.
	visitor := sq.Select("node.id").From("nodes AS node")
	sqlText, _, _ = SetLimitedQuery(visitor, nil).ToSql()
	if !strings.Contains(sqlText, "NOT (node.origin_domain IS NOT NULL") || strings.Contains(sqlText, "limited_followed") {
		t.Errorf("a visitor's query:\n%s", sqlText)
	}
}

// Only a hashtag's and a location's posts, of the lists of neighbours.
func TestLimitedNeighboursAreTagsAlone(t *testing.T) {
	limiting(t, "loud.example")
	followers := generatedSQL(t, func(b sq.SelectBuilder) sq.SelectBuilder {
		return setLimitedNeighboursQuery(b, []string{"edge.actor.follow.v1"}, nil)
	})
	if strings.Contains(followers, "WHERE") {
		t.Errorf("a list of followers is narrowed:\n%s", followers)
	}
}
