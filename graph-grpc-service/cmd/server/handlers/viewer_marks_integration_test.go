package handlers

import (
	"database/sql"
	"os"
	"testing"

	"anahita-libs/data/entities"
	"graph/data/repositories"

	_ "github.com/go-sql-driver/mysql"
)

// What the viewer did with each post of a list found by search or tagged
// with a hashtag or a location, against a real database.
//
//	ACCESS_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./cmd/server/handlers/ -run TestAFoundPost -v
//
// WHAT THIS GUARDS (the user, 2026-12-08): a post in such a list says
// whether the viewer liked, reposted and saved it, as a feed's posts do, so
// that the row under it shows Like and Repost as they are; it says so to
// the viewer alone, of their own doing, and a signed-out viewer is told
// nothing.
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
	markViewerState(env, 1, nodes)
	for _, node := range nodes {
		got := marks{node.IsLikedByViewer, node.IsRepostedByViewer, node.IsSavedByViewer}
		if got != want[node.ID] {
			t.Errorf("for Moss, %d is %+v; want %+v", node.ID, got, want[node.ID])
		}
	}

	nodes = list()
	markViewerState(env, 0, nodes)
	for _, node := range nodes {
		if node.IsLikedByViewer || node.IsRepostedByViewer || node.IsSavedByViewer {
			t.Errorf("signed out, %d is marked", node.ID)
		}
	}
}
