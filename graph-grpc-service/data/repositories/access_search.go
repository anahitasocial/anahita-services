package repositories

import (
	"anahita-libs/data/entities"
	"anahita-libs/feeds"

	sq "github.com/Masterminds/squirrel"
)

// SetSearchAccessQuery returns the access query for media repository
func SetSearchAccessQuery(sb sq.SelectBuilder, viewer *entities.Viewer) sq.SelectBuilder {
	// Nothing that is in a media library only, for anybody (listed.go).
	sb = listedQuery(sb)

	if viewer.IsAdmin() {
		return sb
	}

	vID := viewer.ID

	// Common relation shortcuts for "owner" and "node".
	//
	// ONE block predicate, not two. These were previously separate names for
	// byte-identical expressions: the helper had lost its alias parameter, so
	// "notBlocked" and "notBlocked" both compiled to the same
	// node.id comparison and the query carried it twice.
	//
	// The single predicate below covers the owner and the author as well as
	// the row itself, which is what the two names were reaching for.
	notBlocked := relNotBlockedEitherWay(vID, contentActorRefs("node")...)

	// Hard deny on blocks. ONCE — contentActorRefs already spans the row, its
	// owner and its author, which is what "applied to both owner and node"
	// was reaching for. Applying it twice put a byte-identical predicate in
	// every search query, left over from when there really were two of them
	// under two names.
	sb = sb.Where(notBlocked)

	// The owner's access measured against the owner, and the row's own
	// against the row: right for a profile, which is its own owner here.
	ownerGate := levelGate("owner.access", "owner", viewer)
	nodeGate := levelGate("node.access", "node", viewer)

	// A post is judged by its owner and its own audience. A reply has no
	// audience of its own and is owned by its author, so it is judged by the
	// post at the top of its thread and by nothing else.
	// A custom feed is judged as a post is, by its own audience measured
	// against its owner: "followers" is the people who follow whoever made
	// it. The gate above measures a node's audience against the node
	// itself, which is right for a profile and would hide every shared
	// feed, a feed having no followers of its own.
	//
	// Blocks were dealt with above, for every row, and are not asked about
	// again here.
	isFeed := sq.Eq{"node.type": feeds.NodeType}
	var feedGate sq.Sqlizer = sq.And{
		accessGate("owner.access", viewer),
		accessGate("node.access", viewer),
	}
	if vID != 0 {
		feedGate = sq.Or{sq.Eq{"node.owner_id": vID}, feedGate}
	}

	sb = sb.Where(sq.Or{
		sq.And{sq.NotEq{"node.type": feeds.NodeType}, postOrReply(sq.And{ownerGate, nodeGate}, viewer)},
		sq.And{isFeed, feedGate},
	})

	return sb
}
