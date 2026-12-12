package repositories

import (
	"anahita-libs/data/entities"

	sq "github.com/Masterminds/squirrel"
)

// SetActorAccessQuery is the gate for a list of profiles. An administrator
// sees every profile but those blocked either way: their own blocks are
// theirs, as anybody's are (the user, 2026-11-30, who blocked a profile and
// still found it on Explore). Opening one profile is not a list, and an
// administrator still may.
func SetActorAccessQuery(sb sq.SelectBuilder, viewer *entities.Viewer) sq.SelectBuilder {
	if viewer.IsAdmin() {
		return sb.Where(relNotBlockedEitherWay(viewer.ID, "node.id"))
	}

	return sb.Where(actorAccessCondition(viewer))
}

// actorAccessCondition is the gate for a profile: nobody blocked either way,
// and the actor's own access admits the viewer. The row it judges is aliased
// `node`.
//
// A condition rather than a builder step, so FilterVisible can apply it to
// the actors in a list that also holds posts and tags.
func actorAccessCondition(viewer *entities.Viewer) sq.Sqlizer {
	// Hard deny if blocked either way.
	return sq.And{
		relNotBlockedEitherWay(viewer.ID, "node.id"),
		actorAccessGate(viewer),
	}
}

// SetActorAccessOrAskableQuery is the gate for a LIST of actors that also
// shows the ones the viewer may not see but may ask to follow.
//
// Whoever uses it has to tell the two apart afterwards (FilterVisible does)
// and send the second kind as their name and picture only. It is for the
// lists of people and of groups, and nothing else: every other listing keeps
// SetActorAccessQuery.
func SetActorAccessOrAskableQuery(sb sq.SelectBuilder, viewer *entities.Viewer) sq.SelectBuilder {
	// An administrator sees every profile but those blocked either way, as
	// in SetActorAccessQuery.
	if viewer.IsAdmin() {
		return sb.Where(relNotBlockedEitherWay(viewer.ID, "node.id"))
	}

	// Asking is for somebody signed in, so a visitor's list is unchanged.
	if viewer.ID == 0 {
		return sb.Where(actorAccessCondition(viewer))
	}

	return sb.Where(sq.And{
		relNotBlockedEitherWay(viewer.ID, "node.id"),
		sq.Or{
			actorAccessGate(viewer),
			sq.Expr("node.allow_follow_request = 1"),
		},
	})
}

// actorAccessGate is whether the actor's own access admits the viewer,
// leaving blocks aside: the same levels as a post's, measured against the
// actor itself.
func actorAccessGate(viewer *entities.Viewer) sq.Sqlizer {
	return levelGate("node.access", "node", viewer)
}
