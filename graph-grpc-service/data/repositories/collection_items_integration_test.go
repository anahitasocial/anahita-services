package repositories

import (
	"testing"

	"anahita-libs/constants"
	"anahita-libs/proto/graphpb"
)

// A collection's items against a real database (roadmap row 66).
//
//	ACCESS_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./data/repositories/ -run TestACollection
//
// THE RULE THIS GUARDS. A collection's posts are citation edges from it,
// read in the order somebody put them in (the arranged ordering: the
// edge's ordering, then the edge's id), and each is shown, and counted,
// only to somebody who could see that post anyway: a followers-only post
// in a public collection to the author's followers, an only-me post to its
// author, and a post by somebody blocked to nobody who blocked them.
func TestACollectionShowsItsPostsInOrderAsEachMaySeeThem(t *testing.T) {
	db := accessTestDB(t)
	graph := NewGraphRepo(db)

	const (
		naomi, holden, amos = 1, 2, 3
		public, followers   = 101, 102
		onlyMe, amosPost    = 103, 104
		tied                = 105
		collection          = 200
	)
	const person = "'node.actor.person-service.person.v1','person-service'"
	const personType = "'node.actor.person-service.person.v1'"
	const note = "'node.medium.text-service.note.v1','text-service'"
	const noteType = "'node.medium.text-service.note.v1'"
	const collectionType = "'" + constants.NodeMediumCollectionEntityType + "'"

	for _, stmt := range []string{
		`DELETE FROM edges`,
		`DELETE FROM nodes`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
		 (1,` + person + `,'Naomi','naomi','public',1,NOW(),NOW()),
		 (2,` + person + `,'Holden','holden','public',1,NOW(),NOW()),
		 (3,` + person + `,'Amos','amos','public',1,NOW(),NOW())`,
		`INSERT INTO nodes (id,type,service,name,body,alias,access,enabled,owner_id,owner_type,created_by,created_at,updated_at) VALUES
		 (101,` + note + `,'','public','n101','public',1,1,` + personType + `,1,NOW(),NOW()),
		 (102,` + note + `,'','for followers','n102','followers',1,1,` + personType + `,1,NOW(),NOW()),
		 (103,` + note + `,'','only me','n103','myself',1,1,` + personType + `,1,NOW(),NOW()),
		 (104,` + note + `,'','by amos','n104','public',1,3,` + personType + `,3,NOW(),NOW()),
		 (105,` + note + `,'','tied','n105','public',1,1,` + personType + `,1,NOW(),NOW()),
		 (200,` + collectionType + `,'anthology-service','Walks','','c200','public',1,1,` + personType + `,1,NOW(),NOW())`,
		// Put in out of the order of their ids; 105 ties with 101 and,
		// put in after it, comes after it.
		`INSERT INTO edges (type,node_a_id,node_a_type,node_b_id,node_b_type,ordering,created_at) VALUES
		 ('edge.medium.citation.v1',200,` + collectionType + `,104,` + noteType + `,1,NOW()),
		 ('edge.medium.citation.v1',200,` + collectionType + `,101,` + noteType + `,2,NOW()),
		 ('edge.medium.citation.v1',200,` + collectionType + `,105,` + noteType + `,2,NOW()),
		 ('edge.medium.citation.v1',200,` + collectionType + `,102,` + noteType + `,3,NOW()),
		 ('edge.medium.citation.v1',200,` + collectionType + `,103,` + noteType + `,4,NOW())`,
		`INSERT INTO edges (type,node_a_id,node_a_type,node_b_id,node_b_type,created_at) VALUES
		 ('edge.actor.follow.v1',2,` + personType + `,1,` + personType + `,NOW()),
		 ('edge.actor.block.v1',2,` + personType + `,3,` + personType + `,NOW())`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v\n%s", err, stmt)
		}
	}

	for _, each := range []struct {
		name   string
		viewer int64
		want   []int64
	}{
		{"somebody signed out", 0, []int64{amosPost, public, tied}},
		{"Amos, who does not follow Naomi", amos, []int64{amosPost, public, tied}},
		{"Holden, who follows Naomi and blocked Amos", holden, []int64{public, tied, followers}},
		{"Naomi, whose collection it is", naomi, []int64{amosPost, public, tied, followers, onlyMe}},
	} {
		req := &graphpb.BrowseNeighboursRequest{
			NodeId:      collection,
			EdgeTypes:   []string{constants.EdgeMediumCitationType},
			Direction:   constants.GraphQueryDirectionOutbound,
			Ordering:    constants.OrderingArranged,
			AccessCheck: true,
			Limit:       20,
		}
		nodes, err := graph.BrowseNeighbours(req, replyViewer(each.viewer))
		if err != nil {
			t.Fatalf("%s: browse: %v", each.name, err)
		}
		got := []int64{}
		for _, node := range nodes {
			got = append(got, node.ID)
		}
		if !sameOrder(got, each.want...) {
			t.Errorf("%s: shown %v; want %v", each.name, got, each.want)
		}
		total, err := graph.CountNeighbours(req, replyViewer(each.viewer))
		if err != nil || int(total) != len(each.want) {
			t.Errorf("%s: counted %d (%v); want %d", each.name, total, err, len(each.want))
		}
	}

	t.Run("a page from an offset takes up where the one before ended", func(t *testing.T) {
		req := &graphpb.BrowseNeighboursRequest{
			NodeId:    collection,
			EdgeTypes: []string{constants.EdgeMediumCitationType},
			Direction: constants.GraphQueryDirectionOutbound,
			Ordering:  constants.OrderingArranged,
			Limit:     2,
			Offset:    2,
		}
		nodes, err := graph.BrowseNeighbours(req, replyViewer(naomi))
		if err != nil {
			t.Fatal(err)
		}
		got := []int64{}
		for _, node := range nodes {
			got = append(got, node.ID)
		}
		if !sameOrder(got, tied, followers) {
			t.Errorf("the second page is %v; want [%d %d]", got, tied, followers)
		}
	})
}
