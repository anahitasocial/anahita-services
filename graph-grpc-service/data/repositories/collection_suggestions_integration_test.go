package repositories

import (
	"testing"

	"anahita-libs/constants"
)

// Suggested collections against a real database (roadmap row 66, decision
// 52).
//
//	ACCESS_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./data/repositories/ -run TestSuggested
//
// THE RULE THIS GUARDS. For a post, the owner's collections that have
// something in common with it are offered, best first: most of the post's
// hashtags among their posts, then most of its author's posts, then the one
// the viewer last put a post in. Never one that holds the post already,
// one with nothing in common, one deleted or another profile's; and a
// draft only to whoever made it, so that a group's admins do not see each
// other's drafts.
func TestSuggestedCollectionsSuitThePostAndKeepDraftsToTheirMakers(t *testing.T) {
	db := accessTestDB(t)
	repo := NewCollectionSuggestionsRepo(db)

	const (
		naomi, holden, amos = 1, 2, 3
		tycho               = 10 // a group Naomi and Holden look after
		post                = 400
	)
	const person = "'node.actor.person-service.person.v1','person-service'"
	const personType = "'node.actor.person-service.person.v1'"
	const group = "'node.actor.group-service.group.v1','group-service'"
	const groupType = "'node.actor.group-service.group.v1'"
	const note = "'node.medium.text-service.note.v1','text-service'"
	const noteType = "'node.medium.text-service.note.v1'"
	const hashtag = "'node.tag.hashtag-service.hashtag.v1','hashtag-service'"
	const hashtagType = "'node.tag.hashtag-service.hashtag.v1'"
	const collection = "'" + constants.NodeMediumCollectionEntityType + "','curation-service'"
	const collectionType = "'" + constants.NodeMediumCollectionEntityType + "'"
	const cites = "'" + constants.EdgeMediumCitationType + "'"
	const tags = "'" + constants.EdgeTagHashtagType + "'"

	for _, stmt := range []string{
		`DELETE FROM edges`,
		`DELETE FROM nodes`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
		 (1,` + person + `,'Naomi','naomi','public',1,NOW(),NOW()),
		 (2,` + person + `,'Holden','holden','public',1,NOW(),NOW()),
		 (3,` + person + `,'Amos','amos','public',1,NOW(),NOW()),
		 (10,` + group + `,'Tycho Station','tycho','public',1,NOW(),NOW()),
		 (500,` + hashtag + `,'rocinante','rocinante','public',1,NOW(),NOW()),
		 (501,` + hashtag + `,'ceres','ceres','public',1,NOW(),NOW())`,
		// The post, by Amos, with two hashtags; and the posts the
		// collections hold.
		`INSERT INTO nodes (id,type,service,name,body,alias,access,enabled,owner_id,owner_type,created_by,created_at,updated_at) VALUES
		 (400,` + note + `,'','the post','n400','public',1,3,` + personType + `,3,NOW(),NOW()),
		 (301,` + note + `,'','both tags','n301','public',1,1,` + personType + `,1,NOW(),NOW()),
		 (302,` + note + `,'','by amos','n302','public',1,3,` + personType + `,3,NOW(),NOW()),
		 (303,` + note + `,'','ceres','n303','public',1,1,` + personType + `,1,NOW(),NOW()),
		 (304,` + note + `,'','rocinante','n304','public',1,1,` + personType + `,1,NOW(),NOW()),
		 (305,` + note + `,'','nothing alike','n305','public',1,1,` + personType + `,1,NOW(),NOW())`,
		`INSERT INTO nodes (id,type,service,name,body,alias,access,enabled,draft,deleted_at,owner_id,owner_type,created_by,created_at,updated_at) VALUES
		 (200,` + collection + `,'Both tags','','c200','public',1,0,NULL,1,` + personType + `,1,NOW(),NOW()),
		 (201,` + collection + `,'By Amos','','c201','public',1,0,NULL,1,` + personType + `,1,NOW(),NOW()),
		 (202,` + collection + `,'Ceres','','c202','public',1,0,NULL,1,` + personType + `,1,NOW(),NOW()),
		 (203,` + collection + `,'My draft','','c203','public',1,1,NULL,1,` + personType + `,1,NOW(),NOW()),
		 (204,` + collection + `,'Holds it','','c204','public',1,0,NULL,1,` + personType + `,1,NOW(),NOW()),
		 (205,` + collection + `,'Nothing alike','','c205','public',1,0,NULL,1,` + personType + `,1,NOW(),NOW()),
		 (206,` + collection + `,'Deleted','','c206','public',1,0,NOW(),1,` + personType + `,1,NOW(),NOW()),
		 (207,` + collection + `,'Holden''s own','','c207','public',1,0,NULL,2,` + personType + `,2,NOW(),NOW()),
		 (210,` + collection + `,'Tycho, Holden''s draft','','c210','public',1,1,NULL,10,` + groupType + `,2,NOW(),NOW()),
		 (211,` + collection + `,'Tycho, Naomi''s draft','','c211','public',1,1,NULL,10,` + groupType + `,1,NOW(),NOW())`,
		`INSERT INTO edges (type,node_a_id,node_a_type,node_b_id,node_b_type,created_at) VALUES
		 (` + tags + `,500,` + hashtagType + `,400,` + noteType + `,NOW()),
		 (` + tags + `,501,` + hashtagType + `,400,` + noteType + `,NOW()),
		 (` + tags + `,500,` + hashtagType + `,301,` + noteType + `,NOW()),
		 (` + tags + `,501,` + hashtagType + `,301,` + noteType + `,NOW()),
		 (` + tags + `,501,` + hashtagType + `,303,` + noteType + `,NOW()),
		 (` + tags + `,500,` + hashtagType + `,304,` + noteType + `,NOW())`,
		// Naomi put a post in Ceres last week and one in her draft
		// yesterday: among collections with one hashtag in common, the
		// draft comes first for her.
		`INSERT INTO edges (type,node_a_id,node_a_type,node_b_id,node_b_type,created_by,created_at) VALUES
		 (` + cites + `,200,` + collectionType + `,301,` + noteType + `,1,NOW() - INTERVAL 30 DAY),
		 (` + cites + `,201,` + collectionType + `,302,` + noteType + `,1,NOW() - INTERVAL 30 DAY),
		 (` + cites + `,202,` + collectionType + `,303,` + noteType + `,1,NOW() - INTERVAL 7 DAY),
		 (` + cites + `,203,` + collectionType + `,304,` + noteType + `,1,NOW() - INTERVAL 1 DAY),
		 (` + cites + `,204,` + collectionType + `,400,` + noteType + `,1,NOW()),
		 (` + cites + `,204,` + collectionType + `,301,` + noteType + `,1,NOW()),
		 (` + cites + `,205,` + collectionType + `,305,` + noteType + `,1,NOW()),
		 (` + cites + `,206,` + collectionType + `,301,` + noteType + `,1,NOW()),
		 (` + cites + `,207,` + collectionType + `,301,` + noteType + `,2,NOW()),
		 (` + cites + `,210,` + collectionType + `,301,` + noteType + `,2,NOW()),
		 (` + cites + `,211,` + collectionType + `,304,` + noteType + `,1,NOW())`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v\n%s", err, stmt)
		}
	}

	for _, each := range []struct {
		name          string
		owner, viewer int64
		limit         uint32
		want          []int64
	}{
		// Both hashtags; then one hashtag, the draft Naomi put a post in
		// more lately first; then the author's. Not 204, which holds it;
		// 205, with nothing alike; 206, deleted; 207, Holden's.
		{"Naomi's own", naomi, naomi, 10, []int64{200, 203, 202, 201}},
		{"no more than asked for", naomi, naomi, 3, []int64{200, 203, 202}},
		// Somebody else looking at Naomi's: her draft is not theirs.
		{"Naomi's, to Holden", naomi, holden, 10, []int64{200, 202, 201}},
		{"a group's, to Naomi, who made one of its drafts", tycho, naomi, 10, []int64{211}},
		{"a group's, to Holden, who made the other", tycho, holden, 10, []int64{210}},
		{"a group's, to Amos, who made neither", tycho, amos, 10, []int64{}},
	} {
		got, err := repo.Suggest(each.owner, post, each.viewer, "", each.limit)
		if err != nil {
			t.Fatalf("%s: %v", each.name, err)
		}
		if !sameOrder(got, each.want...) {
			t.Errorf("%s: suggested %v; want %v", each.name, got, each.want)
		}
	}

	t.Run("a post that is not there suggests nothing", func(t *testing.T) {
		got, err := repo.Suggest(naomi, 999, naomi, "", 10)
		if err != nil || len(got) != 0 {
			t.Errorf("suggested %v (%v); want nothing", got, err)
		}
	})
}
