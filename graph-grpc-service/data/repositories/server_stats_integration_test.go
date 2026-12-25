package repositories

import "testing"

// WHAT THIS GUARDS (roadmap row 233 of anahita-web): the server's numbers
// count each kind of profile here and elsewhere, live ones alone; events
// coming up, not cancelled; people active here and elsewhere; and the last
// 30 days, nothing older. Run as the other access tests are
// (ACCESS_TEST_DSN; see access_integration_test.go).
//
//	1 Amos, 2 Naomi here; 3 Julie, deleted; 4 Drummer, disabled, who
//	visited this month. 5 Clarissa visited this month too.
//	10 Avasarala on the fediverse, 11 Bobbie on Bluesky, 12 Fred deleted.
//	20 Rocinante here, 21 Tycho Station on the fediverse.
//	30 Ceres open day here, coming up; 31 its cancelled twin; 32 one past;
//	33 Ganymede talk on the fediverse, coming up.
//	40 Avasarala's note this month; 41 Bobbie's, two months ago.
func TestServerStats(t *testing.T) {
	db := accessTestDB(t)
	for _, stmt := range []string{
		`DELETE FROM edges`,
		`DELETE FROM events`,
		`DELETE FROM activitypub_objects`,
		`DELETE FROM atproto_sent`,
		`DELETE FROM nodes`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,deleted_at,last_visited_at,starts_at,created_by,created_at,updated_at) VALUES
		 (1,'node.actor.person-service.person.v1','person-service','Amos','amos','public',1,NULL,NULL,NULL,NULL,UTC_TIMESTAMP(),UTC_TIMESTAMP()),
		 (2,'node.actor.person-service.person.v1','person-service','Naomi','naomi','public',1,NULL,UTC_TIMESTAMP() - INTERVAL 40 DAY,NULL,NULL,UTC_TIMESTAMP() - INTERVAL 90 DAY,UTC_TIMESTAMP()),
		 (3,'node.actor.person-service.person.v1','person-service','Julie','julie','public',1,UTC_TIMESTAMP(),NULL,NULL,NULL,UTC_TIMESTAMP() - INTERVAL 90 DAY,UTC_TIMESTAMP()),
		 (4,'node.actor.person-service.person.v1','person-service','Drummer','drummer','public',0,NULL,UTC_TIMESTAMP(),NULL,NULL,UTC_TIMESTAMP() - INTERVAL 90 DAY,UTC_TIMESTAMP()),
		 (5,'node.actor.person-service.person.v1','person-service','Clarissa','clarissa','public',1,NULL,UTC_TIMESTAMP(),NULL,NULL,UTC_TIMESTAMP() - INTERVAL 90 DAY,UTC_TIMESTAMP()),
		 (10,'node.actor.activitypub-service.person.v1','activitypub-service','Avasarala','avasarala@social.example','public',1,NULL,NULL,NULL,NULL,UTC_TIMESTAMP() - INTERVAL 90 DAY,UTC_TIMESTAMP()),
		 (11,'node.actor.atproto-service.person.v1','atproto-service','Bobbie','bobbie.bsky.example','public',1,NULL,NULL,NULL,NULL,UTC_TIMESTAMP() - INTERVAL 90 DAY,UTC_TIMESTAMP()),
		 (12,'node.actor.activitypub-service.person.v1','activitypub-service','Fred','fred@social.example','public',1,UTC_TIMESTAMP(),NULL,NULL,NULL,UTC_TIMESTAMP() - INTERVAL 90 DAY,UTC_TIMESTAMP()),
		 (20,'node.actor.group-service.group.v1','group-service','Rocinante','rocinante','public',1,NULL,NULL,NULL,1,UTC_TIMESTAMP() - INTERVAL 90 DAY,UTC_TIMESTAMP()),
		 (21,'node.actor.activitypub-service.group.v1','activitypub-service','Tycho Station','tycho@social.example','public',1,NULL,NULL,NULL,NULL,UTC_TIMESTAMP() - INTERVAL 90 DAY,UTC_TIMESTAMP()),
		 (30,'node.actor.actor-service.event.v1','actor-service','Ceres open day','ceres-open-day','public',1,NULL,NULL,UTC_TIMESTAMP() + INTERVAL 5 DAY,1,UTC_TIMESTAMP() - INTERVAL 90 DAY,UTC_TIMESTAMP()),
		 (31,'node.actor.actor-service.event.v1','actor-service','Ceres open day','ceres-open-day-2','public',1,NULL,NULL,UTC_TIMESTAMP() + INTERVAL 5 DAY,1,UTC_TIMESTAMP() - INTERVAL 90 DAY,UTC_TIMESTAMP()),
		 (32,'node.actor.actor-service.event.v1','actor-service','Eros drill','eros-drill','public',1,NULL,NULL,UTC_TIMESTAMP() - INTERVAL 5 DAY,1,UTC_TIMESTAMP() - INTERVAL 90 DAY,UTC_TIMESTAMP()),
		 (33,'node.actor.activitypub-service.event.v1','activitypub-service','Ganymede talk','ganymede@social.example','public',1,NULL,NULL,UTC_TIMESTAMP() + INTERVAL 2 DAY,NULL,UTC_TIMESTAMP() - INTERVAL 90 DAY,UTC_TIMESTAMP()),
		 (40,'node.medium.text-service.note.v1','text-service','','','public',1,NULL,NULL,NULL,10,UTC_TIMESTAMP() - INTERVAL 3 DAY,UTC_TIMESTAMP()),
		 (41,'node.medium.text-service.note.v1','text-service','','','public',1,NULL,NULL,NULL,11,UTC_TIMESTAMP() - INTERVAL 60 DAY,UTC_TIMESTAMP())`,
		`INSERT INTO events (node_id, cancelled_at) VALUES (30, NULL), (31, UTC_TIMESTAMP()), (32, NULL)`,
		`INSERT INTO edges (type,node_a_id,node_a_type,node_b_id,node_b_type,created_at) VALUES
		 ('edge.actor.follow.v1',1,'node.actor.person-service.person.v1',10,'node.actor.activitypub-service.person.v1',UTC_TIMESTAMP()),
		 ('edge.actor.follow.v1',2,'node.actor.person-service.person.v1',11,'node.actor.atproto-service.person.v1',UTC_TIMESTAMP() - INTERVAL 60 DAY)`,
		`INSERT INTO activitypub_objects (node_id, uuid, actor_id, kind, created_at) VALUES
		 (40, 'a0000000-0000-0000-0000-000000000040', 1, 'note', UTC_TIMESTAMP()),
		 (41, 'a0000000-0000-0000-0000-000000000041', 1, 'note', UTC_TIMESTAMP() - INTERVAL 60 DAY)`,
		`INSERT INTO atproto_sent (kind, person_id, local_id, did, rkey, created_at) VALUES
		 ('post', 1, 40, 'did:plc:amos', 'r1', UTC_TIMESTAMP())`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v\n%s", err, stmt)
		}
	}

	s, err := NewServerStatsRepo(db).Count()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name      string
		got, want uint64
	}{
		{"people here (not deleted, not disabled)", s.PeopleLocal, 3},
		{"people on the fediverse (not deleted)", s.PeopleFediverse, 1},
		{"people on Bluesky", s.PeopleBluesky, 1},
		{"groups here", s.GroupsLocal, 1},
		{"groups on the fediverse", s.GroupsFediverse, 1},
		{"events here", s.EventsLocal, 3},
		{"events on the fediverse", s.EventsFediverse, 1},
		{"events coming up here (not cancelled, not past)", s.EventsComingUpLocal, 1},
		{"events coming up on the fediverse", s.EventsComingUpFediverse, 1},
		{"active here (visited, enabled)", s.ActiveMonthLocal, 1},
		{"active elsewhere (a post this month)", s.ActiveMonthElsewhere, 1},
		{"nodes", s.Nodes, 16},
		{"edges", s.Edges, 2},
		{"items this month: Amos and note 40, one follow", s.LastMonthItems, 3},
		{"sent to the fediverse this month", s.LastMonthFediverse, 1},
		{"written to Bluesky this month", s.LastMonthBluesky, 1},
	} {
		if c.got != c.want {
			t.Errorf("%s: %d, want %d", c.name, c.got, c.want)
		}
	}
	if s.CountedAt.IsZero() {
		t.Error("not said when it was counted")
	}
}
