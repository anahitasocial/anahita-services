package repositories

import (
	"testing"

	"anahita-libs/constants"
	"graph/requests"
)

// Draft collections in a profile's list, against a real database (roadmap
// row 66, decisions 49 and 51).
//
//	ACCESS_TEST_DSN="root@tcp(127.0.0.1:13309)/fresh?parseTime=true" \
//	  go test ./data/repositories/ -run TestDraftCollections
//
// THE RULE THIS GUARDS. A draft is seen by whoever made it, and nobody
// else, until it is published. A profile's list of collections leaves every
// draft out, its maker's own too; asked for drafts (`drafts=1`), the list is
// the viewer's own drafts and nothing else, so that a group's admins do not
// see each other's, and somebody signed out sees none. Counted as listed.
func TestDraftCollectionsAreTheirMakersAlone(t *testing.T) {
	db := accessTestDB(t)
	nodes := NewNodesRepo(db)

	const (
		naomi, holden, amos = 1, 2, 3
		tycho               = 10
	)
	const person = "'node.actor.person-service.person.v1','person-service'"
	const personType = "'node.actor.person-service.person.v1'"
	const group = "'node.actor.group-service.group.v1','group-service'"
	const groupType = "'node.actor.group-service.group.v1'"
	const collection = "'" + constants.NodeMediumCollectionEntityType + "','curation-service'"

	for _, stmt := range []string{
		`DELETE FROM edges`,
		`DELETE FROM nodes`,
		`INSERT INTO nodes (id,type,service,name,alias,access,enabled,created_at,updated_at) VALUES
		 (1,` + person + `,'Naomi','naomi','public',1,NOW(),NOW()),
		 (2,` + person + `,'Holden','holden','public',1,NOW(),NOW()),
		 (3,` + person + `,'Amos','amos','public',1,NOW(),NOW()),
		 (10,` + group + `,'Tycho Station','tycho','public',1,NOW(),NOW())`,
		`INSERT INTO nodes (id,type,service,name,body,alias,access,enabled,draft,owner_id,owner_type,created_by,created_at,updated_at) VALUES
		 (200,` + collection + `,'Published','','c200','public',1,0,1,` + personType + `,1,NOW(),NOW()),
		 (201,` + collection + `,'Naomi''s draft','','c201','public',1,1,1,` + personType + `,1,NOW(),NOW()),
		 (210,` + collection + `,'Tycho, published','','c210','public',1,0,10,` + groupType + `,1,NOW(),NOW()),
		 (211,` + collection + `,'Tycho, Naomi''s draft','','c211','public',1,1,10,` + groupType + `,1,NOW(),NOW()),
		 (212,` + collection + `,'Tycho, Holden''s draft','','c212','public',1,1,10,` + groupType + `,2,NOW(),NOW())`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("seed: %v\n%s", err, stmt)
		}
	}

	types := []string{constants.NodeMediumCollectionEntityType}
	for _, each := range []struct {
		name   string
		owner  int64
		viewer int64
		drafts bool
		want   []int64
	}{
		{"Naomi's list, to Naomi", naomi, naomi, false, []int64{200}},
		{"Naomi's list, to Amos", naomi, amos, false, []int64{200}},
		{"Naomi's list, signed out", naomi, 0, false, []int64{200}},
		{"Naomi's drafts, to Naomi", naomi, naomi, true, []int64{201}},
		{"Naomi's drafts, to Amos", naomi, amos, true, []int64{}},
		{"Naomi's drafts, signed out", naomi, 0, true, []int64{}},
		{"Tycho's list, to Holden", tycho, holden, false, []int64{210}},
		{"Tycho's drafts, to Naomi", tycho, naomi, true, []int64{211}},
		{"Tycho's drafts, to Holden", tycho, holden, true, []int64{212}},
		{"Tycho's drafts, to Amos", tycho, amos, true, []int64{}},
	} {
		found, err := nodes.Browse(&requests.NodeBrowseRequest{
			Types:    types,
			OwnerIDs: []int64{each.owner},
			Enabled:  true,
			Drafts:   each.drafts,
			Viewer:   replyViewer(each.viewer),
			Limit:    20,
		})
		got := nodeIDs(t, found, err)
		if len(got) != len(each.want) {
			t.Errorf("%s: listed %v; want %v", each.name, got, each.want)
		}
		for _, id := range each.want {
			if !got[id] {
				t.Errorf("%s: listed %v; want %v", each.name, got, each.want)
			}
		}

		total, err := nodes.Count(&requests.NodeCountRequest{
			Types:    types,
			OwnerIDs: []int64{each.owner},
			Enabled:  true,
			Drafts:   each.drafts,
			Viewer:   replyViewer(each.viewer),
		})
		if err != nil || int(total) != len(each.want) {
			t.Errorf("%s: counted %d (%v); want %d", each.name, total, err, len(each.want))
		}
	}
}
