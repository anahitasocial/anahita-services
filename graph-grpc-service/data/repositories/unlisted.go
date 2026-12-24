package repositories

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"

	sq "github.com/Masterminds/squirrel"
)

// Unlisted posts (roadmap row 229 of anahita-web; docs/federation.md,
// "Posts coming in"). A post from another server its author addressed to
// everybody only in `cc` is kept with `unlisted` set. It is left out of
// where posts are found (custom feeds, Explore's Posts tab among them, a
// hashtag's and a location's posts, search) for anybody who follows
// neither its author nor the profile it is on, and for visitors, as a
// limited server's are. Somebody's home page, the author's profile, the
// post opened by its address and its thread are untouched.

// unlistedCondition keeps a row, aliased `node`, unless it is unlisted and
// the viewer follows neither who wrote it nor whose profile it is on.
func unlistedCondition(viewer *entities.Viewer) sq.Sqlizer {
	if viewer == nil || viewer.ID <= 0 {
		return sq.Expr("node.unlisted = 0")
	}
	return sq.Expr(`(node.unlisted = 0 OR EXISTS (
          SELECT 1 FROM edges unlisted_followed
          WHERE unlisted_followed.type = ?
            AND unlisted_followed.node_a_id = ?
            AND unlisted_followed.node_b_id IN (COALESCE(node.owner_id, 0), COALESCE(node.created_by, 0))
        ))`, constants.EdgeFollowEntityType, viewer.ID)
}

// SetUnlistedQuery leaves an unlisted post out of a list where posts are
// found, unless the viewer follows its author or its profile. The row is
// aliased `node`.
func SetUnlistedQuery(sb sq.SelectBuilder, viewer *entities.Viewer) sq.SelectBuilder {
	return sb.Where(unlistedCondition(viewer))
}

// setUnlistedNeighboursQuery applies it to a hashtag's or a location's
// posts, and to no other list of neighbours.
func setUnlistedNeighboursQuery(query sq.SelectBuilder, edgeTypes []string, viewer *entities.Viewer) sq.SelectBuilder {
	if !isTagEdges(edgeTypes) {
		return query
	}
	return SetUnlistedQuery(query, viewer)
}

// gatheredCondition is what a timeline may gather (roadmap row 229 of
// anahita-web): not an unlisted post, nor a post by somebody on another
// server who did not choose to be discovered, as Explore and a feed of
// Discoverable only leave out. A timeline is read by others, so the
// maker's follows change nothing. A post put in by hand is the maker's
// choice, and is not asked about.
const gatheredCondition = `node.unlisted = 0
  AND NOT EXISTS (
    SELECT 1
    FROM nodes AS gathered_author
    WHERE gathered_author.id = node.created_by
      AND gathered_author.origin_domain IS NOT NULL
      AND gathered_author.discoverable = 0
  )`

// setGatheredQuery leaves out of a timeline's gathering what may not be
// gathered. The row is aliased `node`.
func setGatheredQuery(sb sq.SelectBuilder) sq.SelectBuilder {
	return sb.Where(gatheredCondition)
}
