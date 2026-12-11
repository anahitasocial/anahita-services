package repositories

import (
	"path/filepath"
	"slices"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/proto/graphpb"

	"graph/ranking"
)

// THE RULE THIS GUARDS: the counts of the search page's tabs, read at
// once, are the totals a search of each tab gives.
//
//	ACCESS_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./data/repositories/ -run 'TestSearchCounts|TestSearchFindsAHandle' -v
func TestSearchCountsAreEachTabsTotal(t *testing.T) {
	seedRankingFixture(t)
	repo := NewSearchRepo(accessTestDB(t))

	for _, words := range []string{"coffee", "rastin", "nothing at all"} {
		counts, err := repo.Counts(&graphpb.SearchCountRequest{Keywords: words}, feedViewer(1))
		if err != nil {
			t.Fatalf("counts %q: %v", words, err)
		}
		for _, scope := range []string{
			constants.SearchScopeAll,
			constants.SearchScopeActor,
			constants.SearchScopePosts,
			constants.SearchScopeMedium,
			constants.SearchScopeFeed,
		} {
			total, err := repo.Count(&graphpb.SearchCountRequest{Keywords: words, Scope: scope}, feedViewer(1))
			if err != nil {
				t.Fatalf("count %q in %s: %v", words, scope, err)
			}
			if counts[scope] != total {
				t.Errorf("%q in %s: counted %d at once, %d alone", words, scope, counts[scope], total)
			}
		}
	}

	counts, _ := repo.Counts(&graphpb.SearchCountRequest{Keywords: "coffee"}, feedViewer(1))
	if counts[constants.SearchScopeAll] == 0 || counts[constants.SearchScopePosts] == 0 || counts[constants.SearchScopeActor] == 0 {
		t.Errorf("coffee: want profiles and posts found, got %v", counts)
	}
}

// THE RULE THIS GUARDS: a handle is found by any part of it, as before
// it had a full-text index: a part that is a stopword ("is"), one with
// its server, one typed with an @ before it, and a single letter; and
// one written as a handle is looked for among handles alone.
func TestSearchFindsAHandleByAnyPart(t *testing.T) {
	browse := seedRankingFixture(t)
	db := accessTestDB(t)
	if _, err := db.Exec(`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
		 (40,'node.actor.person-service.person.v1','person-service','Someone','isabel','public',1,NOW(),NOW()),
		 (41,'node.actor.activitypub-service.person.v1','activitypub-service','Amos','amos@social.example','public',1,NOW(),NOW())`); err != nil {
		t.Fatal(err)
	}

	for words, want := range map[string]int64{
		"isa":                  40,
		"is":                   40,
		"sabe":                 40,
		"social.example":       41,
		"@amos@social.example": 41,
		"mos@soc":              41,
		"rastin.ex":            14,
		"@rastin":              14,
		"cafcoffeec":           13,
		"y":                    3,
	} {
		if found := browse("actors", words, 1); !slices.Contains(found, want) {
			t.Errorf("%q: want %d found, got %v", words, want, found)
		}
	}
	// Written as a handle, only handles: a post that says @isabel is
	// found by isabel, not by @isabel.
	if _, err := db.Exec(`INSERT INTO nodes (id,type,service,body,access,enabled,owner_id,owner_type,created_by,created_at,updated_at) VALUES
		 (42,'node.medium.text-service.note.v1','text-service','Coffee with @isabel','public',1,3,'node.actor.person-service.person.v1',3,NOW(),NOW())`); err != nil {
		t.Fatal(err)
	}
	if found := browse("all", "@isabel", 1); !slices.Contains(found, 40) || slices.Contains(found, 42) {
		t.Errorf("@isabel: want 40 and not the post 42, got %v", found)
	}
	if found := browse("all", "isabel", 1); !slices.Contains(found, 40) || !slices.Contains(found, 42) {
		t.Errorf("isabel: want 40 and the post 42, got %v", found)
	}
	if found := browse("actors", "zzq", 1); len(found) != 0 {
		t.Errorf("zzq: want nothing, got %v", found)
	}

	repo := NewSearchRepo(db).(*SearchRepo)
	repo.ranking = ranking.NewSource(filepath.Join(t.TempDir(), "none.json"))
	total, err := repo.Count(&graphpb.SearchCountRequest{Keywords: "isa", Scope: "actors"}, feedViewer(1))
	if err != nil || total != 1 {
		t.Errorf("isa: want 1 counted, got %d (%v)", total, err)
	}
}
