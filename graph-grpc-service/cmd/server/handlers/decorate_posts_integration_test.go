package handlers

import (
	"database/sql"
	"os"
	"strings"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"graph/data/repositories"

	_ "github.com/go-sql-driver/mysql"
)

// What the viewer did with each post of a list, said by decoratePosts for
// every list of posts, against a real database.
//
//	ACCESS_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./cmd/server/handlers/ -run TestAFoundPost -v
//
// WHAT THIS GUARDS (the user, 2026-12-08): a post in a list says
// whether the viewer liked, reposted and saved it, as a feed's posts do, so
// that the row under it shows Like and Repost as they are; it says so to
// the viewer alone, of their own doing, and a signed-out viewer is told
// nothing. A repost's marks are on the post it reposts.
func TestAFoundPostSaysWhatTheViewerDidWithIt(t *testing.T) {
	dsn := os.Getenv("ACCESS_TEST_DSN")
	if dsn == "" {
		t.Skip("set ACCESS_TEST_DSN to run against MySQL")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const (
		person = "'node.actor.person-service.person.v1','person-service'"
		note   = "'node.medium.text-service.note.v1','text-service'"
	)
	for _, stmt := range []string{
		`DELETE FROM edges`,
		`DELETE FROM nodes`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
		 (1,` + person + `,'Moss','moss','public',1,NOW(),NOW()),
		 (2,` + person + `,'Roy','roy','public',1,NOW(),NOW()),
		 (100,` + note + `,'','n100','public',1,NOW(),NOW()),
		 (101,` + note + `,'','n101','public',1,NOW(),NOW()),
		 (102,` + note + `,'','n102','public',1,NOW(),NOW()),
		 (103,` + note + `,'','n103','public',1,NOW(),NOW())`,
		// Moss reposted 101; Roy reposted 103.
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,parent_id,created_by,created_at,updated_at) VALUES
		 (200,'node.base.repost-service.repost.v1','repost-service','','r200','public',1,101,1,NOW(),NOW()),
		 (201,'node.base.repost-service.repost.v1','repost-service','','r201','public',1,103,2,NOW(),NOW())`,
		// Moss liked 100 and saved 102; Roy liked 103.
		`INSERT INTO edges (type,node_a_id,node_a_type,node_b_id,node_b_type,created_at) VALUES
		 ('edge.base.voteup.v1',1,'node.actor.person-service.person.v1',100,'node.medium.text-service.note.v1',NOW()),
		 ('edge.base.bookmark.v1',1,'node.actor.person-service.person.v1',102,'node.medium.text-service.note.v1',NOW()),
		 ('edge.base.voteup.v1',2,'node.actor.person-service.person.v1',103,'node.medium.text-service.note.v1',NOW())`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v\n%s", err, stmt)
		}
	}

	env := &Env{Repos: repositories.NewRepositories(db)}
	list := func() []*entities.AnahitaNode {
		nodes := []*entities.AnahitaNode{}
		for _, id := range []int64{2, 100, 101, 102, 103} {
			node := entities.NewAnahitaNode()
			node.ID = id
			node.Type = "node.medium.text-service.note.v1"
			if id == 2 {
				node.Type = "node.actor.person-service.person.v1"
			}
			nodes = append(nodes, node)
		}
		return nodes
	}

	type marks struct{ liked, reposted, saved bool }
	want := map[int64]marks{
		2:   {},
		100: {liked: true},
		101: {reposted: true},
		102: {saved: true},
		103: {},
	}

	nodes := list()
	decoratePosts(env, 1, nodes, includes{})
	for _, node := range nodes {
		got := marks{node.IsLikedByViewer, node.IsRepostedByViewer, node.IsSavedByViewer}
		if got != want[node.ID] {
			t.Errorf("for Moss, %d is %+v; want %+v", node.ID, got, want[node.ID])
		}
	}

	nodes = list()
	decoratePosts(env, 0, nodes, includes{})
	for _, node := range nodes {
		if node.IsLikedByViewer || node.IsRepostedByViewer || node.IsSavedByViewer {
			t.Errorf("signed out, %d is marked", node.ID)
		}
	}

	// A repost shows the post it reposts, which carries the marks: 200 is
	// Moss's repost of 101.
	repost := entities.NewAnahitaNode()
	repost.ID = 200
	repost.Type = constants.NodeBaseRepostType
	repost.Parent = entities.NewAnahitaNode()
	repost.Parent.ID = 101
	repost.Parent.Type = "node.medium.text-service.note.v1"
	decoratePosts(env, 1, []*entities.AnahitaNode{repost}, includes{})
	if !repost.Parent.IsRepostedByViewer || repost.IsRepostedByViewer {
		t.Errorf("a repost's post is reposted %v, the repost itself %v; want the post alone",
			repost.Parent.IsRepostedByViewer, repost.IsRepostedByViewer)
	}
}

// A list's tags, against a real database.
//
//	ACCESS_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./cmd/server/handlers/ -run TestAListsTags -v
//
// WHAT THIS GUARDS (roadmap row 204 of anahita-web): a post's tags are read
// only when asked for; each post gets its own, in the order they were tied,
// a disabled tag left out; a mention is a profile here, elsewhere in the
// fediverse or on Bluesky, found by its handle, and a name that is nobody
// is left out; a post with none says so, with empty lists; and a repost's
// tags are those of the post it reposts.
func TestAListsTagsAreReadWhenAskedFor(t *testing.T) {
	dsn := os.Getenv("ACCESS_TEST_DSN")
	if dsn == "" {
		t.Skip("set ACCESS_TEST_DSN to run against MySQL")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const (
		person   = "'node.actor.person-service.person.v1','person-service'"
		remote   = "'node.actor.activitypub-service.person.v1','activitypub-service'"
		bluesky  = "'node.actor.atproto-service.person.v1','atproto-service'"
		note     = "'node.medium.text-service.note.v1','text-service'"
		hashtag  = "'" + constants.NodeBaseHashtagEntityType + "','hashtag-service'"
		location = "'" + constants.NodeBaseLocationEntityType + "','location-service'"
	)
	for _, stmt := range []string{
		`DELETE FROM edges`,
		`DELETE FROM nodes`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
		 (1,` + person + `,'Moss','moss','public',1,NOW(),NOW()),
		 (2,` + remote + `,'Worf','worf@ds9.example','public',1,NOW(),NOW()),
		 (3,` + bluesky + `,'Amos Burton','amos.bsky.social','public',1,NOW(),NOW()),
		 (10,` + hashtag + `,'rocinante','rocinante','public',1,NOW(),NOW()),
		 (11,` + hashtag + `,'ceres','ceres','public',1,NOW(),NOW()),
		 (12,` + hashtag + `,'hidden','hidden','public',0,NOW(),NOW())`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,geo_latitude,geo_longitude,created_at,updated_at) VALUES
		 (20,` + location + `,'Tycho Station','tycho-station','public',1,10.5,-20.25,NOW(),NOW())`,
		`INSERT INTO nodes (id,type,service,name,alias,body,access,enabled,created_at,updated_at) VALUES
		 (100,` + note + `,'','n100','With @Moss, @worf@ds9.example and @amos.bsky.social, not @nobody. Again @moss.','public',1,NOW(),NOW()),
		 (101,` + note + `,'','n101','Nothing tagged','public',1,NOW(),NOW())`,
		// 100 is tagged ceres, then rocinante, then hidden, and at Tycho.
		`INSERT INTO edges (type,node_a_id,node_a_type,node_b_id,node_b_type,created_at) VALUES
		 ('` + constants.EdgeTagHashtagType + `',11,'` + constants.NodeBaseHashtagEntityType + `',100,'node.medium.text-service.note.v1',NOW()),
		 ('` + constants.EdgeTagHashtagType + `',10,'` + constants.NodeBaseHashtagEntityType + `',100,'node.medium.text-service.note.v1',NOW()),
		 ('` + constants.EdgeTagHashtagType + `',12,'` + constants.NodeBaseHashtagEntityType + `',100,'node.medium.text-service.note.v1',NOW()),
		 ('` + constants.EdgeTagLocationType + `',20,'` + constants.NodeBaseLocationEntityType + `',100,'node.medium.text-service.note.v1',NOW())`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v\n%s", err, stmt)
		}
	}

	env := &Env{Repos: repositories.NewRepositories(db)}
	read := func() []*entities.AnahitaNode {
		var nodes []*entities.AnahitaNode
		for _, id := range []int64{100, 101} {
			var node entities.AnahitaNode
			if err := db.QueryRow(`SELECT id, type, body FROM nodes WHERE id = ?`, id).
				Scan(&node.ID, &node.Type, &node.Body); err != nil {
				t.Fatal(err)
			}
			nodes = append(nodes, &node)
		}
		return nodes
	}

	nodes := read()
	decoratePosts(env, 0, nodes, includes{})
	for _, node := range nodes {
		if node.Tags != nil {
			t.Errorf("%d has tags not asked for", node.ID)
		}
	}

	nodes = read()
	decoratePosts(env, 0, nodes, includes{Tags: true})
	tagged, bare := nodes[0].Tags, nodes[1].Tags

	names := func(tags []entities.PostTag) []string {
		out := []string{}
		for _, tag := range tags {
			out = append(out, tag.Name)
		}
		return out
	}
	same := func(what string, got, want []string) {
		t.Helper()
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: %v; want %v", what, got, want)
		}
	}

	if tagged == nil {
		t.Fatal("100 has no tags")
	}
	same("hashtags", names(tagged.Hashtags), []string{"ceres", "rocinante"})
	same("locations", names(tagged.Locations), []string{"Tycho Station"})
	same("mentions", names(tagged.Mentions), []string{"Moss", "Worf", "Amos Burton"})
	if place := tagged.Locations[0]; place.Alias != "tycho-station" || place.Latitude != 10.5 || place.Longitude != -20.25 {
		t.Errorf("Tycho is %+v", place)
	}
	if handle := tagged.Mentions[1].Alias; handle != "worf@ds9.example" {
		t.Errorf("Worf's handle is %q", handle)
	}

	if bare == nil || bare.Hashtags == nil || bare.Locations == nil || bare.Mentions == nil ||
		len(bare.Hashtags)+len(bare.Locations)+len(bare.Mentions) != 0 {
		t.Errorf("101 has %+v; want three empty lists", bare)
	}

	repost := entities.NewAnahitaNode()
	repost.ID = 200
	repost.Type = constants.NodeBaseRepostType
	repost.Parent = read()[0]
	decoratePosts(env, 0, []*entities.AnahitaNode{repost}, includes{Tags: true})
	if repost.Tags != nil || repost.Parent.Tags == nil || len(repost.Parent.Tags.Hashtags) != 2 {
		t.Errorf("a repost's tags are on %+v, its post's %+v; want the post's alone", repost.Tags, repost.Parent.Tags)
	}
}
