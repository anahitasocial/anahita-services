package handlers

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"anahita-libs/proto/graphpb"
	"graph/data/repositories"

	an_handlers "anahita-libs/handlers"

	_ "github.com/go-sql-driver/mysql"
)

// A group here with rules, asked to be followed, against a real database.
//
//	ACCESS_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./cmd/server/handlers/ -run TestSomebodyElsewhereAsks -v
//
// WHAT THIS GUARDS (roadmap row 73): somebody on another server, who cannot
// agree to rules here, asks to follow a group that has them, and the
// request waits for its admins. Following it outright still needs the rules
// agreed, and so does asking, for somebody here.
func TestSomebodyElsewhereAsksToFollowAGroupWithRules(t *testing.T) {
	dsn := os.Getenv("ACCESS_TEST_DSN")
	if dsn == "" {
		t.Skip("set ACCESS_TEST_DSN to run against MySQL")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	for _, stmt := range []string{
		`DELETE FROM edges`,
		`DELETE FROM profile_rules`,
		`DELETE FROM nodes`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
		 (1,'node.actor.person-service.person.v1','person-service','Kira','kira','public',1,NOW(),NOW()),
		 (2,'node.actor.group-service.group.v1','group-service','Bajor','bajor','public',1,NOW(),NOW())`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,uri,origin_domain,created_at,updated_at) VALUES
		 (3,'node.actor.activitypub-service.person.v1','activitypub-service','Amos','amos@ceres.example','public',1,'https://ceres.example/users/amos','ceres.example',NOW(),NOW())`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v\n%s", err, stmt)
		}
	}
	repos := repositories.NewRepositories(db)
	if _, err := repos.ProfileRules.Edit(2, []repositories.ProfileRule{{Title: "Be kind"}}); err != nil {
		t.Fatal(err)
	}
	h := &socialgraphFollowGrpcHandler{env: &Env{Repos: repos}}

	add := func(source int64, request bool) error {
		_, err := h.Add(context.Background(), &graphpb.SocialgraphFollowAddRequest{
			Source: &graphpb.Source{Id: source}, Target: &graphpb.Target{Id: 2},
			Viewer: &graphpb.Viewer{Id: source}, IsFollowRequest: request,
		})
		return err
	}

	if err := add(3, true); err != nil {
		t.Errorf("amos, elsewhere, asking: %v", err)
	}
	if err := add(3, false); !an_handlers.IsRulesNotAgreed(err) {
		t.Errorf("amos, elsewhere, following outright: %v; want the rules agreed first", err)
	}
	if err := add(1, true); !an_handlers.IsRulesNotAgreed(err) {
		t.Errorf("kira, here, asking: %v; want the rules agreed first", err)
	}

	var waiting int
	if err := db.QueryRow(`SELECT COUNT(*) FROM edges WHERE type = 'edge.actor.follow-request.v1' AND node_a_id = 3 AND node_b_id = 2`).Scan(&waiting); err != nil || waiting != 1 {
		t.Errorf("amos's request: %d (%v)", waiting, err)
	}
}
