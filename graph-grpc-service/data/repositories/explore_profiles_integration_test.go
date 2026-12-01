package repositories

import (
	"testing"

	"graph/requests"
)

// Explore lists the profiles filled in enough to show somebody deciding
// whether to join (the user, 2026-11-30): a profile photo, and a bio or a
// cover photo; and, for a profile here, at least so many followers. One
// from another server is asked for no count.
//
//	ACCESS_TEST_DSN="root:@tcp(127.0.0.1:13309)/anahita?parseTime=true" \
//	  go test ./data/repositories/ -run TestExploreProfiles -v
func TestExploreProfiles(t *testing.T) {
	db := accessTestDB(t)

	const (
		person = "node.actor.person-service.person.v1"
		remote = "node.actor.activitypub-service.person.v1"
	)
	for _, stmt := range []string{
		`DELETE FROM edges`,
		`DELETE FROM nodes`,
		// Naomi: photo, bio, 3 followers. Amos: photo and cover, 5. Alex:
		// photo and bio, 2. Bobbie: bio and cover, no photo, 9. Chrisjen:
		// photo alone, 7. Holden, from elsewhere: photo and bio, nobody
		// here following. Drummer, from elsewhere: no photo.
		`INSERT INTO nodes (id,type,service,name,alias,body,avatar_filename,cover_filename,follower_count,uri,access,enabled,created_at,updated_at) VALUES
		 (1,'` + person + `','person-service','Naomi','naomi','Engineer','n.jpg','',3,NULL,'public',1,NOW(),NOW()),
		 (2,'` + person + `','person-service','Amos','amos','','a.jpg','a-cover.jpg',5,NULL,'public',1,NOW(),NOW()),
		 (3,'` + person + `','person-service','Alex','alex','Pilot','x.jpg','',2,NULL,'public',1,NOW(),NOW()),
		 (4,'` + person + `','person-service','Bobbie','bobbie','Marine','','b-cover.jpg',9,NULL,'public',1,NOW(),NOW()),
		 (5,'` + person + `','person-service','Chrisjen','chrisjen','','c.jpg','',7,NULL,'public',1,NOW(),NOW()),
		 (6,'` + remote + `','activitypub-service','Holden','holden','Captain','h.jpg','',0,'https://ceres.example/users/holden','public',1,NOW(),NOW()),
		 (7,'` + remote + `','activitypub-service','Drummer','drummer','Captain','','',0,'https://ceres.example/users/drummer','public',1,NOW(),NOW())`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v\n%s", err, stmt)
		}
	}

	nodes := NewNodesRepo(db)
	list := func(min uint32) map[int64]bool {
		t.Helper()
		req := &requests.NodeBrowseRequest{
			Types:               []string{person, remote},
			Limit:               20,
			Enabled:             true,
			Viewer:              replyViewer(0),
			Explore:             true,
			ExploreMinFollowers: min,
		}
		found, err := nodes.Browse(req)
		got := nodeIDs(t, found, err)

		total, err := nodes.Count(&requests.NodeCountRequest{
			Types:               req.Types,
			Enabled:             true,
			Viewer:              req.Viewer,
			Explore:             true,
			ExploreMinFollowers: min,
		})
		if err != nil || int(total) != len(got) {
			t.Errorf("counted %d (%v), listed %d", total, err, len(got))
		}
		return got
	}

	if got := list(3); !sameSet(got, 1, 2, 6) {
		t.Errorf("at 3 followers: %v, want Naomi, Amos and Holden", sortedIDs(got))
	}
	if got := list(0); !sameSet(got, 1, 2, 3, 6) {
		t.Errorf("at none: %v, want Alex too", sortedIDs(got))
	}
}
