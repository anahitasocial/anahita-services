package repositories

import (
	"testing"

	"anahita-libs/constants"
	"anahita-libs/proto/graphpb"
)

// Who can be invited to a group, against a real database.
//
//	ACCESS_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./data/repositories/ -run TestInviteCandidates -v
//
// WHAT THIS GUARDS (roadmap row 183 of anahita-web). Of somebody's
// followers, the ones who could be invited to a group: people with an
// account here (not a profile from the fediverse or Bluesky, whom an
// invitation cannot reach) who neither follow the group nor have asked to.
// The total says the same as the list.
func TestInviteCandidatesAreFollowersHereWhoDoNotFollowYet(t *testing.T) {
	db := accessTestDB(t)
	graph := NewGraphRepo(db)

	const person = "'node.actor.person-service.person.v1','person-service'"
	const remote = "'node.actor.activitypub-service.person.v1','activitypub-service'"
	const group = "'node.actor.actor-service.group.v1','actor-service'"
	const personType = "'node.actor.person-service.person.v1'"
	const remoteType = "'node.actor.activitypub-service.person.v1'"
	const groupType = "'node.actor.actor-service.group.v1'"

	for _, stmt := range []string{
		`DELETE FROM edges`,
		`DELETE FROM nodes`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
		 (1,` + person + `,'Naomi','naomi','public',1,NOW(),NOW()),
		 (2,` + person + `,'Amos','amos','public',1,NOW(),NOW()),
		 (3,` + person + `,'Alex','alex','public',1,NOW(),NOW()),
		 (4,` + remote + `,'Bobbie','bobbie@mars.example','public',1,NOW(),NOW()),
		 (5,` + person + `,'Clarissa','clarissa','public',1,NOW(),NOW()),
		 (10,` + group + `,'Rocinante','rocinante','public',1,NOW(),NOW())`,
		`INSERT INTO edges (type,node_a_id,node_a_type,node_b_id,node_b_type,created_at) VALUES
		 ('edge.actor.follow.v1',2,` + personType + `,1,` + personType + `,NOW()),
		 ('edge.actor.follow.v1',3,` + personType + `,1,` + personType + `,NOW()),
		 ('edge.actor.follow.v1',4,` + remoteType + `,1,` + personType + `,NOW()),
		 ('edge.actor.follow.v1',5,` + personType + `,1,` + personType + `,NOW()),
		 ('edge.actor.follow.v1',3,` + personType + `,10,` + groupType + `,NOW()),
		 ('edge.actor.follow-request.v1',5,` + personType + `,10,` + groupType + `,NOW())`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v\n%s", err, stmt)
		}
	}

	req := &graphpb.BrowseNeighboursRequest{
		NodeId:       1,
		EdgeTypes:    []string{constants.EdgeFollowEntityType},
		Direction:    constants.GraphQueryDirectionInbound,
		Limit:        20,
		NotFollowing: 10,
		NodeType:     constants.NodeActorPersonEntityType,
	}
	nodes, err := graph.BrowseNeighbours(req, replyViewer(1))
	got := sortedIDs(nodeIDs(t, nodes, err))
	if len(got) != 1 || got[0] != 2 {
		t.Errorf("could be invited: %v; want only Amos, [2]", got)
	}
	total, err := graph.CountNeighbours(req, replyViewer(1))
	if err != nil || total != 1 {
		t.Errorf("counted %d (%v); want 1", total, err)
	}

	// Without the filters, every follower, from here or not.
	req.NotFollowing, req.NodeType = 0, ""
	nodes, err = graph.BrowseNeighbours(req, replyViewer(1))
	if got := sortedIDs(nodeIDs(t, nodes, err)); len(got) != 4 {
		t.Errorf("every follower: %v", got)
	}
}
