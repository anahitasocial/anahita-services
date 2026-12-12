package repositories

import (
	"strings"
	"testing"

	sq "github.com/Masterminds/squirrel"
)

// Explore, for somebody signed in, leaves out the viewer, whoever they
// follow or asked to follow, whoever they muted and every profile on a
// server they blocked; a visitor's list is as it was.
func TestUnfollowedLeavesOutTheViewerAndWhoTheyFollow(t *testing.T) {
	query := generatedSQL(t, func(b sq.SelectBuilder) sq.SelectBuilder {
		return setUnfollowedQuery(b, 5)
	})
	for _, want := range []string{"node.id <> ?", "NOT EXISTS", "followed.node_a_id = ?", "followed.node_b_id = node.id", "m.node_b_id = node.id", "person_domain_blocks"} {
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

// A person's Administering tab, and the places Add to collection offers:
// the actors an admin edge runs to from them (the user, 2026-12-12).
func TestAdministeredByKeepsWhatAPersonLooksAfter(t *testing.T) {
	query := generatedSQL(t, func(b sq.SelectBuilder) sq.SelectBuilder {
		return setAdministeredByQuery(b, 7)
	})
	for _, want := range []string{"EXISTS", "admin.type = ?", "admin.node_a_id = ?", "admin.node_b_id = node.id"} {
		if !strings.Contains(query, want) {
			t.Errorf("the query lacks %q:\n%s", want, query)
		}
	}
	if strings.Contains(query, "NOT EXISTS") {
		t.Errorf("the query leaves out what it should keep:\n%s", query)
	}
}
