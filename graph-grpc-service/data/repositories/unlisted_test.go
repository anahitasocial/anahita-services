package repositories

import (
	"anahita-libs/data/entities"
	"strings"
	"testing"

	sq "github.com/Masterminds/squirrel"
)

// An unlisted post is left out for a visitor, and for somebody signed in
// unless they follow who wrote it or whose profile it is on (roadmap row
// 229 of anahita-web).
func TestAnUnlistedPostIsLeftOut(t *testing.T) {
	sqlText, args, err := SetUnlistedQuery(sq.Select("node.id").From("nodes AS node"), &entities.Viewer{ID: 5}).ToSql()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"node.unlisted = 0 OR EXISTS", "unlisted_followed.node_a_id = ?",
		"IN (COALESCE(node.owner_id, 0), COALESCE(node.created_by, 0))"} {
		if !strings.Contains(sqlText, want) {
			t.Errorf("the query lacks %q:\n%s", want, sqlText)
		}
	}
	if len(args) != 2 || args[1] != int64(5) {
		t.Errorf("args %v", args)
	}

	visitor, _, _ := SetUnlistedQuery(sq.Select("node.id").From("nodes AS node"), nil).ToSql()
	if !strings.Contains(visitor, "node.unlisted = 0") || strings.Contains(visitor, "unlisted_followed") {
		t.Errorf("a visitor's query:\n%s", visitor)
	}
}

// Only a hashtag's and a location's posts, of the lists of neighbours.
func TestUnlistedNeighboursAreTagsAlone(t *testing.T) {
	followers := generatedSQL(t, func(b sq.SelectBuilder) sq.SelectBuilder {
		return setUnlistedNeighboursQuery(b, []string{"edge.actor.follow.v1"}, nil)
	})
	if strings.Contains(followers, "unlisted") {
		t.Errorf("a list of followers is narrowed:\n%s", followers)
	}
}

// A timeline gathers neither an unlisted post nor one by somebody on
// another server who did not choose to be discovered, whoever its maker
// follows: nothing of the viewer is asked.
func TestAGatheringLeavesOutWhatAskedToBe(t *testing.T) {
	sqlText, args, err := setGatheredQuery(sq.Select("node.id").From("nodes AS node")).ToSql()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"node.unlisted = 0", "gathered_author.id = node.created_by",
		"gathered_author.origin_domain IS NOT NULL", "gathered_author.discoverable = 0"} {
		if !strings.Contains(sqlText, want) {
			t.Errorf("the query lacks %q:\n%s", want, sqlText)
		}
	}
	if len(args) != 0 {
		t.Errorf("args %v", args)
	}
}
