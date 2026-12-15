package repositories

import (
	"strings"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"

	sq "github.com/Masterminds/squirrel"
)

// Access predicates decide who can see what, and they fail in the quiet
// direction: a wrong clause returns rows rather than an error. Two of them
// were wrong.
//
// These are shape tests over the generated SQL — no database — so they run in
// CI on every change. The behavioural counterpart, which needs real rows, is
// access_integration_test.go beside this file.

func testViewer(id int64) *entities.Viewer {
	v := entities.NewViewer()
	v.ID = id
	v.PersonType = "registered"
	return v
}

func generatedSQL(t *testing.T, build func(sq.SelectBuilder) sq.SelectBuilder) string {
	t.Helper()

	base := sq.Select("node.id").From("nodes AS node").
		LeftJoin("nodes AS owner ON node.owner_id = owner.id")

	query, _, err := build(base).ToSql()
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return query
}

// Blocking somebody must hide their posts wherever they appear — including
// posts they made INTO a group they do not own, where the row's owner is the
// group and only created_by names the author.
//
// The predicate previously compared block edges against node.id alone. For an
// actor listing node IS the actor so it worked; for a photo, node.id is the
// photo's id and no block edge references it, so the check could never match.
func TestContentAccessBlocksOnOwnerAndAuthor(t *testing.T) {
	queries := map[string]func(sq.SelectBuilder) sq.SelectBuilder{
		"medium": func(b sq.SelectBuilder) sq.SelectBuilder {
			return SetMediumAccessQuery(b, testViewer(1))
		},
		"feed": func(b sq.SelectBuilder) sq.SelectBuilder {
			return SetFeedAccessQuery(b, testViewer(1))
		},
		"generic": func(b sq.SelectBuilder) sq.SelectBuilder {
			return SetAccessQuery(b, testViewer(1))
		},
	}

	for name, build := range queries {
		t.Run(name, func(t *testing.T) {
			query := generatedSQL(t, build)

			blockClause := blockPredicate(t, query)
			for _, ref := range []string{"node.owner_id", "node.created_by"} {
				if !strings.Contains(blockClause, ref) {
					t.Errorf("the block check does not consider %s, so a blocked "+
						"person's posts stay visible:\n%s", ref, blockClause)
				}
			}
		})
	}
}

// An actor listing is the exception: the row IS the actor, and its created_by
// is whoever created it. Blocking a group's creator must not hide the group.
func TestActorAccessBlocksOnTheActorOnly(t *testing.T) {
	query := generatedSQL(t, func(b sq.SelectBuilder) sq.SelectBuilder {
		return SetActorAccessQuery(b, testViewer(1))
	})

	blockClause := blockPredicate(t, query)
	if strings.Contains(blockClause, "created_by") {
		t.Errorf("an actor listing blocks on created_by; blocking a group's "+
			"creator would hide the group:\n%s", blockClause)
	}
	if !strings.Contains(blockClause, "node.id") {
		t.Errorf("the actor itself is not checked:\n%s", blockClause)
	}
}

// The "only me" rule tested `LIKE 'node.actor.person.%'` while a person's type
// is node.actor.person-service.person.v1 — a hyphen after "person", not a dot.
// The pattern matched nothing, so the rule always fell through to its
// admin-edge branch and a person could not see their own private content.
func TestPersonTypePatternMatchesRealPeople(t *testing.T) {
	const realType = "node.actor.person-service.person.v1"

	queries := map[string]func(sq.SelectBuilder) sq.SelectBuilder{
		"generic": func(b sq.SelectBuilder) sq.SelectBuilder {
			return SetAccessQuery(b, testViewer(1))
		},
		"actor": func(b sq.SelectBuilder) sq.SelectBuilder {
			return SetActorAccessQuery(b, testViewer(1))
		},
		"search": func(b sq.SelectBuilder) sq.SelectBuilder {
			return SetSearchAccessQuery(b, testViewer(1))
		},
	}

	for name, build := range queries {
		t.Run(name, func(t *testing.T) {
			query := generatedSQL(t, build)

			for _, pattern := range likePatterns(query) {
				if !strings.HasPrefix(pattern, "node.actor.person") {
					continue
				}
				// The pattern must actually match a real person type.
				prefix := strings.TrimSuffix(pattern, "%")
				if !strings.HasPrefix(realType, prefix) {
					t.Errorf("LIKE %q never matches %q, so the 'only me' rule "+
						"can never identify a person", pattern, realType)
				}
			}
		})
	}
}

// A guest gets the public gate only, and still gets the block check — an
// anonymous viewer has no blocks, but the clause must not be silently dropped
// in a way that changes shape between viewer kinds.
func TestGuestSeesOnlyPublicContent(t *testing.T) {
	guest := entities.NewViewer()
	guest.ID = 0

	query := generatedSQL(t, func(b sq.SelectBuilder) sq.SelectBuilder {
		return SetMediumAccessQuery(b, guest)
	})

	for _, restricted := range []string{"followers", "leaders", "mutuals"} {
		if strings.Contains(query, restricted) {
			t.Errorf("a guest query references %q; only the public gate should "+
				"apply with no viewer:\n%s", restricted, query)
		}
	}
}

// An administrator bypasses the gates entirely, which is deliberate — but it
// must be an explicit early return, not an accident of an empty clause.
func TestAdminBypassesAccessGates(t *testing.T) {
	admin := entities.NewViewer()
	admin.ID = 7
	admin.PersonType = "administrator"

	query := generatedSQL(t, func(b sq.SelectBuilder) sq.SelectBuilder {
		return SetMediumAccessQuery(b, admin)
	})

	if strings.Contains(query, "WHERE") {
		t.Errorf("an admin query carries access predicates; the bypass is not "+
			"taking effect:\n%s", query)
	}
}

// An administrator's own blocks hold in a list of profiles: every other
// gate is passed, and somebody they blocked, or who blocked them, is still
// left out (the user, 2026-11-30).
func TestAdminListOfProfilesLeavesOutTheirBlocks(t *testing.T) {
	admin := entities.NewViewer()
	admin.ID = 7
	admin.PersonType = "administrator"

	for name, gate := range map[string]func(sq.SelectBuilder, *entities.Viewer) sq.SelectBuilder{
		"actor":   SetActorAccessQuery,
		"askable": SetActorAccessOrAskableQuery,
	} {
		query := generatedSQL(t, func(b sq.SelectBuilder) sq.SelectBuilder {
			return gate(b, admin)
		})
		if !strings.Contains(query, "NOT EXISTS") {
			t.Errorf("%s: an administrator's list of profiles leaves their blocks in:\n%s", name, query)
		}
		if strings.Contains(query, "access") {
			t.Errorf("%s: an administrator's list of profiles is held to profiles' access:\n%s", name, query)
		}
	}
}

// blockPredicate extracts the NOT EXISTS clause covering block edges.
func blockPredicate(t *testing.T, query string) string {
	t.Helper()

	i := strings.Index(query, "NOT EXISTS")
	if i < 0 {
		t.Fatalf("no block predicate in the query:\n%s", query)
	}
	end := i + 600
	if end > len(query) {
		end = len(query)
	}
	return query[i:end]
}

// likePatterns returns the literal patterns used in LIKE comparisons.
func likePatterns(query string) []string {
	var out []string
	for _, part := range strings.Split(query, "LIKE '")[1:] {
		if j := strings.Index(part, "'"); j >= 0 {
			out = append(out, part[:j])
		}
	}
	return out
}

// The block predicate spans the row, its owner and its author, so it needs
// applying once. It was applied twice — two byte-identical clauses in every
// search query, left from when there were genuinely two under two names.
func TestSearchAppliesTheBlockPredicateOnce(t *testing.T) {
	viewer := &entities.Viewer{}
	viewer.ID = 42

	query := SetSearchAccessQuery(
		sq.Select("node.id").From("nodes AS node").
			LeftJoin("nodes AS owner ON owner.id = node.owner_id"),
		viewer,
	)

	sql, args, err := query.ToSql()
	if err != nil {
		t.Fatalf("ToSql: %v", err)
	}

	// The edge type is BOUND, not interpolated, so it is counted in the args
	// rather than in the statement text.
	blockArgs := 0
	for _, arg := range args {
		if s, ok := arg.(string); ok && s == constants.EdgeBlockEntityType {
			blockArgs++
		}
	}

	// The rule that keeps out what somebody left on the profile of whoever
	// blocked them binds the same edge type, and is another rule: it is
	// counted apart, once for the row and once for a reply's root.
	leftByBlocked := strings.Count(sql, "owner_block.type = ?")
	blockArgs -= leftByBlocked
	if leftByBlocked == 0 {
		t.Errorf("what a blocked person left on the blocker's profile is not kept out:\n%s", sql)
	}

	if blockArgs == 0 {
		t.Fatalf("no block predicate at all — a blocked person's posts would "+
			"show up in search:\n%s", sql)
	}
	// Twice, and no more: once for the row itself, its owner and its
	// author, and once inside the gate on the post at the top of a reply's
	// thread, which is a different row with an owner and an author of its
	// own. A third would be the old mistake back: the same predicate over
	// the same row under another name.
	if blockArgs > 2 {
		t.Errorf("the block predicate is applied %d times; once for the row "+
			"and once for a reply's root is all there should be", blockArgs)
	}
}

// The check of who may see what is made for nearly every list, and MySQL
// parses and plans every EXISTS in it on each run, whatever the rows. Written
// out level by level, a gate asked fourteen times and the check of a few ids
// held about seventy: planning them, not reading rows, was most of the 12 ms
// the load test found it taking (roadmap row 141). The rules are the same
// with fewer; these numbers are what they need, and a change that raises
// them should be one that has to.
func TestAccessChecksStayShort(t *testing.T) {
	viewer := testViewer(1)

	gate, _, err := levelGate("owner.access", "owner", viewer).ToSql()
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if got := strings.Count(gate, "EXISTS"); got > 6 {
		t.Errorf("one access gate holds %d subqueries, want at most 6: follows "+
			"twice, followed by three times, admins once", got)
	}

	visible, _, err := visibleQuery([]int64{1}, viewer).ToSql()
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if got := strings.Count(visible, "EXISTS"); got > 36 {
		t.Errorf("the check of which ids are visible holds %d subqueries, want "+
			"at most 36: is the post gate written into it twice again?", got)
	}
}

// THE RULE THIS GUARDS (banu.io's speed plan, item 9): a visitor is nobody
// to block or be blocked by, so their lists do not look for blocks; somebody
// signed in still has both ways looked for.
func TestAVisitorIsNotCheckedForBlocks(t *testing.T) {
	visitor, args, err := relNotBlockedEitherWay(0, contentActorRefs("node")...).ToSql()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(visitor, "edges") || len(args) != 0 {
		t.Errorf("a visitor is checked for blocks: %s %v", visitor, args)
	}

	member, args, err := relNotBlockedEitherWay(5, contentActorRefs("node")...).ToSql()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(member, "NOT EXISTS") || len(args) != 3 || args[1] != int64(5) || args[2] != int64(5) {
		t.Errorf("somebody signed in is not checked both ways: %s %v", member, args)
	}
}
