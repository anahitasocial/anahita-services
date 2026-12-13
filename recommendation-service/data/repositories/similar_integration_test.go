package repositories

import (
	"fmt"
	"testing"

	"recommendation/constants"
)

// Related posts and similar profiles against a real database, as the
// signals are (see signals_integration_test.go for how to run it).
//
// THE RULE THIS GUARDS: what is found is the same for everybody, so it is
// only what anybody may read. Nothing kept to followers, nothing unpublished,
// no reply, nothing by a profile that did not choose to be discovered, and
// nothing found through a collection that is a draft.

func seedSimilar(t *testing.T) *Similar {
	t.Helper()
	db := testDB(t)

	const (
		person     = "'node.actor.person-service.person.v1','person-service'"
		note       = "'node.medium.text-service.note.v1','text-service'"
		collection = "'node.medium.curation-service.collection.v1','curation-service'"
		aPerson    = "'node.actor.person-service.person.v1'"
		aNote      = "'node.medium.text-service.note.v1'"
		aColl      = "'node.medium.curation-service.collection.v1'"
		aTag       = "'node.tag.hashtag-service.hashtag.v1'"
	)
	cite := func(from, to int) string {
		return fmt.Sprintf("('edge.medium.citation.v1',%d,%s,%d,%s,NOW())", from, aColl, to, aNote)
	}
	tag := func(post int) string {
		return fmt.Sprintf("('edge.tag.hashtag.v1',100,%s,%d,%s,NOW())", aTag, post, aNote)
	}

	for _, stmt := range []string{
		`DELETE FROM recommendation_preferences`,
		`DELETE FROM recommendation_dismissals`,
		`DELETE FROM auth_accounts`,
		`DELETE FROM edges`,
		`DELETE FROM nodes`,
		// 1 to 4 chose to be discovered; 5 did not.
		`INSERT INTO nodes (id,type,service,name,alias,access,body,enabled,discoverable,created_at,updated_at) VALUES
		 (1,` + person + `,'P1','p1','public','',1,1,NOW(),NOW()),
		 (2,` + person + `,'P2','p2','public','',1,1,NOW(),NOW()),
		 (3,` + person + `,'P3','p3','public','',1,1,NOW(),NOW()),
		 (4,` + person + `,'P4','p4','public','',1,1,NOW(),NOW()),
		 (5,` + person + `,'P5','p5','public','',1,0,NOW(),NOW()),
		 (6,'node.actor.group-service.group.v1','group-service','Lichen walks','lichen-walks','public','',1,0,NOW(),NOW()),
		 (7,'node.actor.group-service.group.v1','group-service','Moss days','moss-days','public','',1,0,NOW(),NOW()),
		 (100,'node.tag.hashtag-service.hashtag.v1','hashtag-service','lichens','lichens','public','',1,0,NOW(),NOW())`,
		`INSERT INTO auth_accounts (node_id,email,email_verified_at) VALUES
		 (1,'p1@example.org',NOW()),(2,'p2@example.org',NOW()),(3,'p3@example.org',NOW()),
		 (4,'p4@example.org',NULL),(5,'p5@example.org',NOW())`,
		`INSERT INTO nodes (id,type,service,body,access,enabled,draft,parent_id,owner_id,owner_type,created_by,created_at,updated_at) VALUES
		 (300,` + note + `,'Lichens','public',1,0,NULL,1,` + aPerson + `,1,NOW(),NOW()),
		 (301,` + note + `,'More lichens','public',1,0,NULL,2,` + aPerson + `,2,NOW(),NOW()),
		 (302,` + note + `,'For followers','followers',1,0,NULL,2,` + aPerson + `,2,NOW(),NOW()),
		 (303,` + note + `,'A reply','public',1,0,300,2,` + aPerson + `,2,NOW(),NOW()),
		 (304,` + note + `,'Hidden away','public',1,0,NULL,5,` + aPerson + `,5,NOW(),NOW()),
		 (305,` + note + `,'Unfinished','public',1,1,NULL,2,` + aPerson + `,2,NOW(),NOW()),
		 (306,` + note + `,'Only in a draft','public',1,0,NULL,3,` + aPerson + `,3,NOW(),NOW()),
		 (307,` + note + `,'Tagged alike','public',1,0,NULL,3,` + aPerson + `,3,NOW(),NOW()),
		 (308,` + note + `,'Not confirmed','public',1,0,NULL,4,` + aPerson + `,4,NOW(),NOW()),
		 (309,` + note + `,'In a group','public',1,0,NULL,6,'node.actor.group-service.group.v1',2,NOW(),NOW())`,
		`INSERT INTO nodes (id,type,service,name,body,access,enabled,draft,owner_id,owner_type,created_by,created_at,updated_at) VALUES
		 (400,` + collection + `,'Reading list','','public',1,0,2,` + aPerson + `,2,NOW(),NOW()),
		 (401,` + collection + `,'Not yet','','public',1,1,3,` + aPerson + `,3,NOW(),NOW())`,
		`INSERT INTO edges (type,node_a_id,node_a_type,node_b_id,node_b_type,created_at) VALUES ` +
			cite(400, 300) + `,` + cite(400, 301) + `,` + cite(400, 302) + `,` + cite(400, 303) + `,` +
			cite(400, 304) + `,` + cite(400, 305) + `,` + cite(400, 308) + `,` + cite(400, 309) + `,` +
			cite(401, 300) + `,` + cite(401, 306) + `,` +
			tag(300) + `,` + tag(307) + `,` +
			// 1 is an admin of both groups.
			`('edge.actor.admin.v1',1,` + aPerson + `,6,'node.actor.group-service.group.v1',NOW()),
			 ('edge.actor.admin.v1',1,` + aPerson + `,7,'node.actor.group-service.group.v1',NOW())`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v\n%s", err, stmt)
		}
	}
	return NewSimilar(db).(*Similar)
}

func TestRelatedPostsAreOnlyWhatAnybodyMayRead(t *testing.T) {
	r := seedSimilar(t)

	found, err := r.RelatedPosts(300)
	if err != nil {
		t.Fatal(err)
	}
	// 302 is for followers, 303 a reply, 304 by somebody hidden, 305 a
	// draft, 306 only in a draft collection. 308's writer never confirmed
	// their email, but a post is judged by its own audience. 309 is in a
	// group, which makes no choice to be discovered.
	if got := fmt.Sprint(idsOf(found[constants.ReasonCollectedTogether])); got != "[301 308 309]" {
		t.Errorf("collected together: %s", got)
	}
	if hit := hitFor(found[constants.ReasonCollectedTogether], 301); hit == nil || fmt.Sprint(hit.IDs) != "[400]" {
		t.Errorf("through which: %+v", hit)
	}
	// One hashtag on two posts: rare, so it counts twice.
	if hit := hitFor(found[constants.ReasonSharesHashtags], 307); hit == nil || hit.Count != 2 || fmt.Sprint(hit.IDs) != "[100]" {
		t.Errorf("shares hashtags: %+v", hit)
	}
}

func TestSimilarProfilesAreOnlyThoseWhoChoseToBeFound(t *testing.T) {
	r := seedSimilar(t)

	found, err := r.SimilarProfiles(1, constants.KindPerson)
	if err != nil {
		t.Fatal(err)
	}
	// 2's post is in the same collection; 5 chose not to be found, and 4
	// never confirmed their email. Not 1 themselves.
	if got := fmt.Sprint(idsOf(found[constants.ReasonCollectedWith])); got != "[2]" {
		t.Errorf("collected with: %s", got)
	}
	if got := fmt.Sprint(idsOf(found[constants.ReasonPostsAboutTheSame])); got != "[3]" {
		t.Errorf("posts about the same: %s", got)
	}
}

func TestSimilarGroupsShareTheirAdmins(t *testing.T) {
	r := seedSimilar(t)

	found, err := r.SimilarProfiles(6, constants.KindGroup)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(idsOf(found[constants.ReasonSameAdmins])); got != "[7]" {
		t.Errorf("same admins: %s", got)
	}
}

func TestWhatTheViewerTurnedDownIsHidden(t *testing.T) {
	r := seedSimilar(t)
	if _, err := r.db.Exec(`INSERT INTO recommendation_dismissals (person_id, actor_id, created_at) VALUES (1, 2, NOW())`); err != nil {
		t.Fatal(err)
	}

	hidden, err := r.Hidden(1, []int64{2, 3})
	if err != nil {
		t.Fatal(err)
	}
	if !hidden[2] || hidden[3] {
		t.Errorf("hidden %v, want 2 alone", hidden)
	}
	// Turned down by 1, not by 3.
	if hidden, _ = r.Hidden(3, []int64{2}); hidden[2] {
		t.Errorf("hidden from 3 too: %v", hidden)
	}
}

func TestKindOf(t *testing.T) {
	if KindOf(constants.GroupType) != constants.KindGroup || KindOf("node.medium.text-service.note.v1") != "" {
		t.Error("kinds")
	}
}
