package repositories

import (
	"strings"

	"anahita-libs/constants"
	"anahita-libs/data/entities"

	sq "github.com/Masterminds/squirrel"
)

// SetAccessQuery returns the access query for media repository
func SetAccessQuery(sb sq.SelectBuilder, viewer *entities.Viewer) sq.SelectBuilder {
	if viewer.IsAdmin() {
		return sb
	}

	// Hard deny if blocked either way
	sb = sb.Where(relNotBlockedEitherWay(viewer.ID, contentActorRefs("node")...))

	// A reply is judged by the post at the top of its thread, not by its own
	// owner and audience (see postOrReply): a hashtag's or a location's page
	// goes through here, and a reply that carried one was never shown on it.
	// The gate that judged replies so had stopped being used, and this one
	// had not been told (roadmap row 170).
	return sb.Where(postOrReply(sq.And{
		accessGate("owner.access", viewer),
		accessGate("node.access", viewer),
	}, viewer))
}

// levelGate admits the viewer to one access column, judged by the viewer's
// relation to the profile aliased `subject`: `owner` for a post, which is
// measured against the profile it is on, `node` for a profile, measured
// against itself.
//
// The levels, and who passes each:
//
//	public, registered  anybody, anybody signed in
//	myself              a person themselves; a group's or event's admins
//	followers           who follows the subject, or whom it follows
//	leaders             whom the subject follows
//	mutuals             both at once
//	admins              the subject's admins
//
// The subject's admins pass every level but public and registered, which
// everybody passes already.
//
// Written so that each relation is asked as few times as it can be: follows
// twice, followed by three times, admins once. Every EXISTS here is parsed
// and planned on each run, and the gate is in a check that the graph makes
// for nearly every list (roadmap row 141): written out level by level, as it
// was, it asked fourteen times, and the planning, not the rows, was most of
// the time MySQL spent on the check.
func levelGate(column, subject string, viewer *entities.Viewer) sq.Sqlizer {
	in := func(level string) sq.Sqlizer {
		return sq.Expr("FIND_IN_SET(?, "+column+")", level)
	}

	gate := sq.Or{
		sq.Expr(column + " IS NULL"),
		in(constants.AnahitaAccessPublic),
	}

	vID := viewer.ID
	if vID == 0 {
		return gate
	}

	follows := relViewerFollows(subject, vID)
	followedBy := relFollowsViewer(subject, vID)
	person := sq.Like{subject + ".type": personTypePattern}

	return append(gate,
		in(constants.AnahitaAccessRegistered),
		sq.And{in(constants.AnahitaAccessMyself), person, sq.Eq{subject + ".id": vID}},
		sq.And{in(constants.AnahitaAccessFollowers), sq.Or{follows, followedBy}},
		sq.And{in(constants.AnahitaAccessLeaders), followedBy},
		sq.And{in(constants.AnahitaAccessMutuals), follows, followedBy},
		sq.And{
			sq.Or{
				sq.And{in(constants.AnahitaAccessMyself), sq.NotLike{subject + ".type": personTypePattern}},
				in(constants.AnahitaAccessFollowers),
				in(constants.AnahitaAccessLeaders),
				in(constants.AnahitaAccessMutuals),
				in(constants.AnahitaAccessAdmins),
			},
			relViewerAdmins(subject, vID),
		},
	)
}

// personTypePattern matches a person's type, whatever its version. The
// "myself" level means the person themselves only for a person; for a group
// or an event, it means its admins.
const personTypePattern = "node.actor.person-service.person.%"

// relViewerAdmins is whether the viewer is an admin of the subject.
func relViewerAdmins(subject string, viewerID int64) sq.Sqlizer {
	return sq.Expr(`
        EXISTS (
          SELECT 1 FROM edges e
          WHERE e.type = ?
            AND e.node_a_id = ?
            AND e.node_b_id = `+subject+`.id
        )`,
		constants.EdgeActorAdminEntityType, viewerID,
	)
}

// relViewerFollows is whether the viewer follows the subject.
func relViewerFollows(subject string, viewerID int64) sq.Sqlizer {
	return sq.Expr(`
        EXISTS (
          SELECT 1 FROM edges e
          WHERE e.type = ?
            AND e.node_a_id = ?
            AND e.node_b_id = `+subject+`.id
        )`,
		constants.EdgeFollowEntityType, viewerID,
	)
}

// relFollowsViewer is whether the subject follows the viewer.
func relFollowsViewer(subject string, viewerID int64) sq.Sqlizer {
	return sq.Expr(`
        EXISTS (
          SELECT 1 FROM edges e
          WHERE e.type = ?
            AND e.node_a_id = `+subject+`.id
            AND e.node_b_id = ?
        )`,
		constants.EdgeFollowEntityType, viewerID,
	)
}

// relNotBlockedEitherWay hides a row when the viewer has blocked, or been
// blocked by, ANY of the actors the row belongs to.
//
// actorRefs are SQL expressions on the row that yield an actor id. Callers
// pass every actor the row is attributable to, because blocking somebody means
// not seeing their posts anywhere — not merely not seeing their profile:
//
//	content:  node.owner_id (the actor it was posted to)
//	          node.created_by (who wrote it — the one that matters when
//	          somebody posts into a group they do not own)
//	          node.id (harmless, and correct when the row IS an actor)
//	actors:   node.id alone. An actor's created_by is whoever created it, and
//	          blocking a group's creator should not hide the group.
//
// It used to take no arguments and compare against node.id only. In an actor
// listing node IS the actor so that worked, but in media, feed, search and
// polymorphic queries node is the content item — a photo, an article — and no
// block edge ever references a photo's id. The predicate could not match, so
// blocking hid the person and left every one of their posts visible.
//
// Blocks are symmetric here: A blocking B hides B from A AND A from B.
//
// COALESCE rather than relying on NULL semantics inside IN: a NULL owner_id
// makes the whole IN comparison NULL rather than false, which happens to give
// the right answer but only by way of three-valued logic nobody should have to
// re-derive when reading this.
//
// On cost: this is correlated, but each branch pins the viewer with an
// equality — indexed by uc_edge on (type, node_a_id, ...) one way and by the
// node_b_id index the other — so it probes the viewer's own block list, which
// is small, rather than scanning edges per row.
//
// A visitor (viewer 0) is nobody to block or be blocked by: no block names
// id 0, so the check is left out, where it cost one probe of the block
// list for each row and each actor (about 5,000 for a profile's feed of
// 1,629 posts on banu.io, half of the query; its speed plan, item 9).
func relNotBlockedEitherWay(viewerID int64, actorRefs ...string) sq.Sqlizer {
	if viewerID <= 0 {
		return sq.Expr("1 = 1")
	}
	if len(actorRefs) == 0 {
		actorRefs = []string{"node.id"}
	}

	refs := make([]string, 0, len(actorRefs))
	for _, ref := range actorRefs {
		refs = append(refs, "COALESCE("+ref+", 0)")
	}
	list := strings.Join(refs, ", ")

	return sq.Expr(`
        NOT EXISTS (
          SELECT 1 FROM edges e
          WHERE e.type = ?
            AND (
               (e.node_a_id = ? AND e.node_b_id IN (`+list+`))
            OR (e.node_b_id = ? AND e.node_a_id IN (`+list+`))
            )
        )`,
		constants.EdgeBlockEntityType, viewerID, viewerID,
	)
}

// contentActorRefs are the actors a content row is attributable to.
func contentActorRefs(alias string) []string {
	return []string{alias + ".id", alias + ".owner_id", alias + ".created_by"}
}
