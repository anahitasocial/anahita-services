package repositories

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/proto/graphpb"
	"context"
	"database/sql"
	"strings"
	"time"

	"graph/ranking"

	sq "github.com/Masterminds/squirrel"
)

func NewGraphRepo(db *sql.DB) GraphRepoInterface {
	return &graphRepo{
		db:        db,
		dbTimeout: constants.DBTimeout,
		ranking:   ranking.FromEnv(),
	}
}

type graphRepo struct {
	db        *sql.DB
	dbTimeout time.Duration
	// The weights Most relevant is ordered by, as search's (package ranking).
	ranking *ranking.Source
}

// BrowseNeighbours returns a paginated list of 1-hop neighbors for a given node.
//
// This method:
//   - supports filtering by edge types and direction (IN, OUT, BOTH)
//   - supports limit + offset pagination
//   - performs permission checks based on the viewer
//
// Use this for building lists of related nodes, such as friends, followers,
// group members, etc.
func (r *graphRepo) BrowseNeighbours(req *graphpb.BrowseNeighboursRequest, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	query := GetBaseSelectQuery()

	// Add joins based on direction
	switch req.Direction {
	case constants.GraphQueryDirectionInbound:
		query = query.LeftJoin(
			"edges AS edge ON edge.node_a_id = node.id",
		).Where(sq.Eq{"edge.node_b_id": req.NodeId})
	case constants.GraphQueryDirectionOutbound:
		query = query.LeftJoin(
			"edges AS edge ON edge.node_b_id = node.id",
		).Where(sq.Eq{"edge.node_a_id": req.NodeId})
	case constants.GraphQueryDirectionBoth:
		query = query.LeftJoin(
			"edges AS edge ON (edge.node_a_id = node.id OR edge.node_b_id = node.id)",
		).Where(sq.Or{
			sq.Eq{"edge.node_a_id": req.NodeId},
			sq.Eq{"edge.node_b_id": req.NodeId},
		})
	default:
		query = query.LeftJoin(
			"edges AS edge ON edge.node_a_id = node.id",
		).Where(sq.Eq{"edge.node_b_id": req.NodeId})
	}

	// Filter by edge types if provided
	if len(req.EdgeTypes) > 0 {
		query = query.Where(sq.Eq{"edge.type": req.EdgeTypes})
	}

	query = setNeighbourSearchQuery(query, req.Search)
	query = setFollowedByQuery(query, req.FollowedBy)
	query = setNotFollowingQuery(query, req.NotFollowing)
	if req.NodeType != "" {
		query = query.Where(sq.Eq{"node.type": req.NodeType})
	}
	query = setEdgeMetaQuery(query, req.EdgeMeta, req.EdgeMetaNot)

	// ALWAYS, not `if req.AccessCheck` — see the note in nodes.go. The flag is
	// a protobuf bool that arrives false unless a caller sets it, and none do.
	//
	// This is what let a restricted actor into a followers list: browsing
	// socialgraph/:id/leaders returned an admins-only profile to a logged-out
	// visitor, at offset 100 where a first-page check did not see it.
	//
	// The gate was commented out rather than wrong, and the reason is visible
	// in the count query below: the gate then used, since removed, read
	// owner.access, which the count query had no alias for. The browse query does —
	// GetBaseSelectQuery joins it — so only the count needed the join added.
	query = setNeighbourAccessQuery(query, viewer, req.EdgeTypes)
	query = setLiveNeighboursQuery(query, req.EdgeTypes, viewer)
	query = setLastingMutesQuery(query, req.EdgeTypes)
	query = setMutedNeighboursQuery(query, req.EdgeTypes, viewer)
	query = setLimitedNeighboursQuery(query, req.EdgeTypes, viewer)
	query = setUnlistedNeighboursQuery(query, req.EdgeTypes, viewer)
	// A hashtag's or a place's posts are a listing (listed.go).
	query = listedQuery(query)
	query = setBlockedLikersQuery(query, req.EdgeTypes, req.Direction)

	// Add ordering
	if req.Ordering == constants.OrderingConnected {
		// By when the connection was made: who followed most lately, not
		// who joined the site most lately. Newest first unless the oldest
		// are asked for. The oldest edges of all have no date, and an
		// order by date puts them at the old end either way.
		if req.OrderingDir == constants.DirAsc {
			query = query.OrderBy("edge.created_at ASC", "edge.id ASC")
		} else {
			query = query.OrderBy("edge.created_at DESC", "edge.id DESC")
		}
	} else if req.Ordering == constants.OrderingArranged {
		// In the order somebody put them in: a collection's items. The last
		// first when asked: a timeline read newest first.
		if req.OrderingDir == constants.DirDesc {
			query = query.OrderBy("edge.ordering DESC", "edge.id DESC")
		} else {
			query = query.OrderBy("edge.ordering ASC", "edge.id ASC")
		}
	} else if req.Ordering != "" {
		if req.Ordering == constants.OrderingPopular {
			query = query.OrderBy("(node.repost_count + node.comment_count + node.vote_up_count + node.subscriber_count + node.follower_count + node.citation_count) DESC")
		} else if req.Ordering == constants.OrderingRecent {
			query = query.OrderBy("node.created_at DESC")
		} else if req.Ordering == constants.OrderingRelevant {
			// What people have found useful lately, as search's Most
			// relevant ranks it, with the viewer's own leanings; the newest
			// first among equals.
			weights := r.ranking.Weights()
			if viewer != nil && viewer.ID > 0 {
				if steps, err := readPreferences(r.db, r.dbTimeout, viewer.ID); err == nil && len(steps) > 0 {
					weights = weights.Adjusted(steps)
				}
			}
			query = query.OrderByClause(sq.ConcatExpr(Standing(weights, viewer), " DESC")).
				OrderBy("node.created_at DESC", "node.id DESC")
		} else if column := safeOrderColumn(req.Ordering); column != "" {
			// Checked here as well as at the API boundary: ORDER BY is
			// concatenated, and gRPC callers never passed through that
			// boundary. See ordering.go.
			if req.OrderingDir == constants.DirAsc {
				query = query.OrderBy(column + " ASC")
			} else {
				query = query.OrderBy(column + " DESC")
			}
		}
	}

	query = query.Limit(pageLimit(req.Limit)).Offset(req.Offset)

	return FetchNodes(r.db, query)
}

// CountNeighbours returns the total number of 1-hop neighbors that match
func (r *graphRepo) CountNeighbours(req *graphpb.BrowseNeighboursRequest, viewer *entities.Viewer) (uint64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	// Get total count first - use a subquery to count distinct node IDs
	query := sq.Select("COUNT(DISTINCT node.id)").From("nodes AS node")

	// Add the same joins and where conditions as the main query
	switch req.Direction {
	case constants.GraphQueryDirectionInbound:
		query = query.LeftJoin(
			"edges AS edge ON edge.node_a_id = node.id",
		).Where(sq.Eq{"edge.node_b_id": req.NodeId})
	case constants.GraphQueryDirectionOutbound:
		query = query.LeftJoin(
			"edges AS edge ON edge.node_b_id = node.id",
		).Where(sq.Eq{"edge.node_a_id": req.NodeId})
	case constants.GraphQueryDirectionBoth:
		query = query.LeftJoin(
			"edges AS edge ON (edge.node_a_id = node.id OR edge.node_b_id = node.id)",
		).Where(sq.Or{
			sq.Eq{"edge.node_a_id": req.NodeId},
			sq.Eq{"edge.node_b_id": req.NodeId},
		})
	default:
		query = query.LeftJoin(
			"edges AS edge ON edge.node_a_id = node.id",
		).Where(sq.Eq{"edge.node_b_id": req.NodeId})
	}

	// Filter by edge types if provided
	if len(req.EdgeTypes) > 0 {
		query = query.Where(sq.Eq{"edge.type": req.EdgeTypes[0]})
	}

	// The same narrowing as the list, or the total is of a different list.
	query = setNeighbourSearchQuery(query, req.Search)
	query = setFollowedByQuery(query, req.FollowedBy)
	query = setNotFollowingQuery(query, req.NotFollowing)
	if req.NodeType != "" {
		query = query.Where(sq.Eq{"node.type": req.NodeType})
	}
	query = setEdgeMetaQuery(query, req.EdgeMeta, req.EdgeMetaNot)

	// countQuery = countQuery.Where(sq.Eq{"node.enabled": req.Enabled})

	// The owner join exists only so the gate below can read owner.access. The
	// browse query gets it from GetBaseSelectQuery; this one is built by hand
	// and had no owner alias, which is why the gate could not simply be
	// uncommented here.
	//
	// A LEFT JOIN, so a node without an owner still counts — an actor has
	// none, and the gate treats a NULL owner as passing.
	query = query.LeftJoin("nodes AS owner ON owner.id = node.owner_id")
	query = setNeighbourAccessQuery(query, viewer, req.EdgeTypes)
	query = setLiveNeighboursQuery(query, req.EdgeTypes, viewer)
	query = setLastingMutesQuery(query, req.EdgeTypes)
	query = setMutedNeighboursQuery(query, req.EdgeTypes, viewer)
	query = setLimitedNeighboursQuery(query, req.EdgeTypes, viewer)
	query = setUnlistedNeighboursQuery(query, req.EdgeTypes, viewer)
	// A hashtag's or a place's posts are a listing (listed.go).
	query = listedQuery(query)
	query = setBlockedLikersQuery(query, req.EdgeTypes, req.Direction)

	countSql, countArgs, err := query.ToSql()
	if err != nil {
		return 0, err
	}

	// log.Println("Count SQL:", countSql, "Args:", countArgs) // Debug log for count query

	var total uint64
	err = r.db.QueryRowContext(ctx, countSql, countArgs...).Scan(&total)
	if err != nil {
		return 0, err
	}

	return total, nil
}

// BrowseConnectionNodes returns the 1-hop neighbors connected by a single edge type.
//
// This mirrors BrowseNeighbours but is specialized for a single edge type.
// It is useful for scenarios like fetching friends, followers, or members
// of a specific group.
func (r *graphRepo) BrowseConnectionNodes(req *graphpb.BrowseConnectionNodesRequest, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	req2 := &graphpb.BrowseNeighboursRequest{
		NodeId:       req.NodeId,
		EdgeTypes:    []string{req.EdgeType},
		Direction:    req.Direction,
		Limit:        req.Limit,
		Offset:       req.Offset,
		AccessCheck:  req.AccessCheck,
		Ordering:     req.Ordering,
		OrderingDir:  req.OrderingDir,
		Search:       req.Search,
		FollowedBy:   req.FollowedBy,
		EdgeMeta:     req.EdgeMeta,
		EdgeMetaNot:  req.EdgeMetaNot,
		NotFollowing: req.NotFollowing,
		NodeType:     req.NodeType,
	}
	return r.BrowseNeighbours(req2, viewer)
}

// setLiveNeighboursQuery is what a list of neighbours keeps of the deleted
// and the disabled (the user, 2026-10-18).
//
// A profile scheduled for deletion (deleted, not yet purged) stays in a list
// of profiles (who somebody follows, who follows them, a group's followers,
// who is going) for those with an edge to it, its followers and its
// administrators, who see it labelled with the days left, and find their way
// back to restore it, and for super administrators, who see every one; for
// anybody else it has gone, as a deletion "disappears at once"
// (docs/account-lifecycle.md). Any kind of profile. A disabled one,
// which "cannot be used or seen", leaves every list. An archived one stays:
// its archive is readable. In a list of posts the deleted are left out,
// and those turned off: held, an administrator having deleted them (roadmap
// row 158 of anahita-web).
func setLiveNeighboursQuery(query sq.SelectBuilder, edgeTypes []string, viewer *entities.Viewer) sq.SelectBuilder {
	if !isActorEdges(edgeTypes) {
		return query.Where("node.deleted_at IS NULL AND node.enabled = 1")
	}

	live := sq.Expr("(node.deleted_at IS NULL AND node.enabled = 1)")
	if viewer == nil || viewer.ID <= 0 {
		return query.Where(live)
	}
	if viewer.IsSuperAdmin() {
		return query.Where(sq.Or{
			live,
			sq.Expr("(node.deleted_at IS NOT NULL AND node.purged_at IS NULL)"),
		})
	}
	return query.Where(sq.Or{
		live,
		sq.Expr(`(node.deleted_at IS NOT NULL
          AND node.purged_at IS NULL
          AND EXISTS (
            SELECT 1 FROM edges mine
            WHERE mine.node_a_id = ?
              AND mine.node_b_id = node.id
              AND mine.type IN (?, ?)
          ))`,
			viewer.ID, constants.EdgeFollowEntityType, constants.EdgeActorAdminEntityType),
	})
}

// setNeighbourSearchQuery keeps the neighbours whose name or alias holds what
// was typed: a follower found by name. Nothing typed keeps them all.
func setNeighbourSearchQuery(query sq.SelectBuilder, search string) sq.SelectBuilder {
	search = sanitizeSearchString(search)
	if search == "" {
		return query
	}

	likePattern := "%" + search + "%"

	return query.Where(sq.Or{
		sq.Like{"node.name": likePattern},
		sq.Like{"node.alias": likePattern},
	})
}

// setFollowedByQuery keeps the neighbours that one actor follows. Asked of
// a list of actors, it gives a person's Following tab, here and on other
// servers alike (the user, 2026-12-12).
//
// Asked of a profile's followers, it gives who that actor and the profile
// have in common: the people the actor follows who follow the profile. It is
// done in the query so that the whole of it is found, paged and counted.
// It used to be worked out by comparing one page of each side, which missed
// everybody past the first page of either.
func setFollowedByQuery(query sq.SelectBuilder, actorID int64) sq.SelectBuilder {
	if actorID <= 0 {
		return query
	}

	return query.Where(sq.Expr(`
        EXISTS (
          SELECT 1 FROM edges common
          WHERE common.type = ?
            AND common.node_a_id = ?
            AND common.node_b_id = node.id
        )`,
		constants.EdgeFollowEntityType, actorID,
	))
}

// setNotFollowingQuery keeps the neighbours who neither follow one actor nor
// have asked to: of the viewer's followers, the ones who could still be
// invited to a group or an event. In the query, so that a page is whole and
// the count is right.
func setNotFollowingQuery(query sq.SelectBuilder, actorID int64) sq.SelectBuilder {
	if actorID <= 0 {
		return query
	}

	return query.Where(sq.Expr(`
        NOT EXISTS (
          SELECT 1 FROM edges already
          WHERE already.type IN (?, ?)
            AND already.node_a_id = node.id
            AND already.node_b_id = ?
        )`,
		constants.EdgeFollowEntityType, constants.EdgeFollowRequestEntityType, actorID,
	))
}

// setAdministeredByQuery keeps the actors a person is an admin of: a
// person's Administering tab, and the places Add to collection offers (the
// user, 2026-12-12). An admin edge runs from the admin (a) to what they look
// after (b).
func setAdministeredByQuery(query sq.SelectBuilder, personID int64) sq.SelectBuilder {
	return query.Where(sq.Expr(administeredByCondition, constants.EdgeActorAdminEntityType, personID))
}

// administeredByCondition is setAdministeredByQuery's condition.
const administeredByCondition = `
EXISTS (
  SELECT 1
  FROM edges admin
  WHERE admin.type = ?
    AND admin.node_a_id = ?
    AND admin.node_b_id = node.id
)`

// setFollowedHereIfRemoteQuery keeps every actor of this server, and one
// from another server only when somebody here follows it: the list of
// groups, where those from elsewhere are the ones people here chose (the
// user, 2026-12-12).
func setFollowedHereIfRemoteQuery(query sq.SelectBuilder) sq.SelectBuilder {
	return query.Where(sq.Expr(followedHereIfRemoteCondition, constants.EdgeFollowEntityType))
}

// followedHereIfRemoteCondition is setFollowedHereIfRemoteQuery's
// condition.
const followedHereIfRemoteCondition = `
(
  COALESCE(node.uri, '') = ''
  OR EXISTS (
    SELECT 1
    FROM edges followed_here
    WHERE followed_here.type = ?
      AND followed_here.node_b_id = node.id
  )
)`

// localFirst orders the actors of this server before those from others.
const localFirst = "(COALESCE(node.uri, '') <> '') ASC"

// mixesLocalAndRemote says whether a list asks for actors of this server
// and of others together: a type from the ActivityPub or the AT Protocol
// service is one from another server.
func mixesLocalAndRemote(types []string) bool {
	local, remote := false, false
	for _, each := range types {
		if strings.Contains(each, ".activitypub-service.") || strings.Contains(each, ".atproto-service.") {
			remote = true
		} else {
			local = true
		}
	}
	return local && remote
}

// setUnfollowedQuery leaves out the viewer, whoever they follow or asked to
// follow, whoever they muted, and every profile on a server they blocked
// for themselves: Explore shows somebody signed in what they have not found
// yet, and nothing they turned away (the user, 2026-11-30). A follow runs
// from follower (a) to followed (b). Other lists of profiles keep the muted
// and those on a blocked server, to be found again (mutedCondition).
// Nothing for a visitor.
func setUnfollowedQuery(query sq.SelectBuilder, viewerID int64) sq.SelectBuilder {
	if viewerID <= 0 {
		return query
	}

	return query.Where(sq.And{
		sq.NotEq{"node.id": viewerID},
		sq.Expr(`
        NOT EXISTS (
          SELECT 1 FROM edges followed
          WHERE followed.type IN (?, ?)
            AND followed.node_a_id = ?
            AND followed.node_b_id = node.id
        )`,
			constants.EdgeFollowEntityType, constants.EdgeFollowRequestEntityType, viewerID,
		),
		sq.Expr(`
        NOT EXISTS (
          SELECT 1 FROM edges m
          WHERE `+muteEdgeLasting+`
            AND m.node_b_id = node.id
        )`, constants.EdgeMuteEntityType, viewerID),
		sq.Expr(`
        NOT EXISTS (
          SELECT 1 FROM person_domain_blocks b
          WHERE b.person_id = ?
            AND `+onBlockedServer("node.origin_domain")+`
        )`, viewerID),
	})
}

// setEdgeMetaQuery keeps the neighbours whose edge says exactly this in its
// meta, or the ones whose edge does not.
//
// An answer to an event is kept whole in the follow edge's meta, so the
// people going are the edges that say so, and the ones who said maybe are
// every other follow, an edge with nothing in it included.
func setEdgeMetaQuery(query sq.SelectBuilder, is string, isNot string) sq.SelectBuilder {
	if is != "" {
		query = query.Where(sq.Eq{"edge.meta": is})
	}
	if isNot != "" {
		query = query.Where(sq.Or{
			sq.Expr("edge.meta IS NULL"),
			sq.NotEq{"edge.meta": isNot},
		})
	}

	return query
}

// CountConnectionNodes returns the total number of 1-hop neighbors connected by a single edge type.
//
// This mirrors CountNeighbours but is specialized for a single edge type.
// It is useful for scenarios like counting friends, followers, or members
// of a specific group.
func (r *graphRepo) CountConnectionNodes(req *graphpb.BrowseConnectionNodesRequest, viewer *entities.Viewer) (uint64, error) {
	req2 := &graphpb.BrowseNeighboursRequest{
		NodeId:       req.NodeId,
		EdgeTypes:    []string{req.EdgeType},
		Direction:    req.Direction,
		AccessCheck:  req.AccessCheck,
		Search:       req.Search,
		FollowedBy:   req.FollowedBy,
		EdgeMeta:     req.EdgeMeta,
		EdgeMetaNot:  req.EdgeMetaNot,
		NotFollowing: req.NotFollowing,
		NodeType:     req.NodeType,
	}
	return r.CountNeighbours(req2, viewer)
}

// BrowseOrderedByDegree returns nodes ordered by their degree (number of connections).
//
// This method:
//   - supports filtering by node type
//   - supports filtering by edge types and direction
//   - supports limit + offset pagination
//   - performs permission checks based on the viewer
//
// Use this for discovery features, popular nodes, or highly connected entities.
func (r *graphRepo) BrowseOrderedByDegree(req *graphpb.BrowseOrderedByDegreeRequest, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	// ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	// defer cancel()

	query := GetBaseSelectQuery()

	// Add degree count to the base query
	query = query.Join("edges AS edge ON " + r.buildDegreeJoinCondition(req.Direction)).
		GroupBy("node.id").
		OrderBy("COUNT(edge.id) DESC")

	query = query.Limit(pageLimit(req.Limit)).Offset(req.Offset)

	// Node type filter
	if req.NodeType != "" {
		query = query.Where(sq.Eq{"node.type": req.NodeType})
	}

	// Edge type filter (if provided)
	if len(req.EdgeTypes) > 0 {
		query = query.Where(sq.Eq{"edge.type": req.EdgeTypes})
	}

	// Apply viewer access permissions
	if req.AccessCheck {
		query = SetAccessQuery(query, viewer)
	}

	return FetchNodes(r.db, query)
}

// ReadNeighbourhoods retrieves the full 1-hop neighborhood for a set of nodes.
//
// This method:
//   - supports filtering by edge types and direction
//   - returns all connected nodes and edges in a structured format
//   - performs permission checks based on the viewer
//
// Use this for visualizing local graph structures, ego networks,
// or detailed relationship views.
func (r *graphRepo) ReadNeighbourhoods(req *graphpb.ReadNeighbourhoodRequest, viewer *entities.Viewer) (*graphpb.ReadNeighbourhoodResponse, error) {
	// Implementation goes here
	return &graphpb.ReadNeighbourhoodResponse{}, nil
}

// Traverse performs multi-hop traversals starting from a set of nodes.
//
// This method:
//   - supports filtering by edge types and direction at each hop
//   - allows specifying max depth and traversal strategies (BFS, DFS)
//   - performs permission checks based on the viewer
//
// Use this for recommendations, pathfinding, or exploring extended
// relationships in the graph.
func (r *graphRepo) Traverse(req *graphpb.TraverseRequest, viewer *entities.Viewer) (*graphpb.TraverseResponse, error) {
	// Implementation goes here
	return &graphpb.TraverseResponse{}, nil
}

// ReadShortestPath finds the shortest path between two nodes.
//
// This method:
//   - supports filtering by edge types and direction
//   - returns the sequence of nodes and edges forming the shortest path
//   - performs permission checks based on the viewer
//
// Use this for connection discovery, relationship insights,
// or path analysis within the graph.
func (r *graphRepo) ReadShortestPath(req *graphpb.ReadShortestPathRequest, viewer *entities.Viewer) (*graphpb.ReadShortestPathResponse, error) {
	// Implementation goes here
	return &graphpb.ReadShortestPathResponse{}, nil
}

// Trending returns the tags, hashtags or locations, that the most profiles
// used in a window of time that ends now: the profiles that wrote a public
// post carrying it in that time, or were tagged with it then, each once.
// The edge types say which tag; the direction is not read, a tag being
// node_a of its edges.
func (r *graphRepo) Trending(req *graphpb.TrendingRequest, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	// ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	// defer cancel()

	cutoff := trendingCutoff(req.TimeWindow)

	// See trendingUse and trendingProfile. Ties go to the tag on more
	// items. The tag is node_a of its edges.
	query := GetBaseSelectQuery()

	query = query.
		Join("edges AS edge ON edge.node_a_id = node.id").
		Join("nodes AS tagged ON tagged.id = edge.node_b_id").
		LeftJoin("nodes AS tagged_owner ON tagged_owner.id = tagged.owner_id").
		Where(sq.Expr(trendingUse, cutoff, cutoff, cutoff)).
		Where("node.deleted_at IS NULL").
		GroupBy("node.id").
		OrderBy(
			"COUNT(DISTINCT "+trendingProfile+") DESC",
			"COUNT(DISTINCT tagged.id) DESC",
			"node.id DESC",
		)

	// A limited server's uses do not count: its posts reach only those
	// who follow it (roadmap row 210).
	if names := limitedNames(); len(names) > 0 {
		limited, args := onLimitedServer("tagged", names)
		query = query.Where(sq.Expr("NOT "+limited, args...))
	}

	// Optional filters
	if req.NodeType != "" {
		query = query.Where(sq.Eq{"node.type": req.NodeType})
	}
	if len(req.EdgeTypes) > 0 {
		query = query.Where(sq.Eq{"edge.type": req.EdgeTypes})
	}

	// Apply access checks if supported by viewer
	if req.AccessCheck {
		query = SetAccessQuery(query, viewer)
	}

	// Limit
	if req.Limit <= 0 {
		req.Limit = constants.DefaultPageSize
	}
	query = query.Limit(pageLimit(req.Limit))

	return FetchNodes(r.db, query)
}

// trendingCutoff is when a trending window begins.
func trendingCutoff(window string) time.Time {
	var cutoff time.Time
	now := time.Now()
	switch window {
	case constants.TimeWindow1h:
		cutoff = now.Add(-1 * time.Hour)
	case constants.TimeWindow6h:
		cutoff = now.Add(-6 * time.Hour)
	case constants.TimeWindow24h:
		cutoff = now.Add(-24 * time.Hour)
	case constants.TimeWindowDaily:
		cutoff = now.AddDate(0, 0, -1)
	case constants.TimeWindowWeekly:
		cutoff = now.AddDate(0, 0, -7)
	case constants.TimeWindowMonthly:
		cutoff = now.AddDate(0, -1, 0)
	case constants.TimeWindowYearly:
		cutoff = now.AddDate(-1, 0, 0)
	default:
		cutoff = now.Add(-24 * time.Hour) // fallback to 24h
	}
	return cutoff
}

// trendingUse is a use of a tag that counts towards its trending, of the
// items tagged with it as `tagged` by `edge`: a public post written in the
// window, on a profile anybody may see; or a public profile (a person, a
// group, an event, a channel) tagged with it in the window. A post is dated
// by when it was written, not when it came here, so that a profile's older
// posts fetched when it is followed do not trend that day; and only what
// anybody may see counts, so that what trends says nothing of what is kept
// from view (the user, 2026-10-17). Not an unlisted post, whose author
// asked that it be left out of where posts are found (roadmap row 229).
//
// The edge's own date comes first, though a post counts by when it was
// written: a post's tag is never older than the post, so every use that
// counts was tagged in the window too, and the index on the edges' type and
// date then reads only the window's tags. Without it, the OR below hides
// the window from the planner, which read every public post (0.31 s on
// banu.io, 2026-12-13; 0.08 s with it). Takes the window's start three
// times.
const trendingUse = `edge.created_at > ?
  AND tagged.enabled = 1
  AND tagged.deleted_at IS NULL
  AND tagged.access = 'public'
  AND tagged.unlisted = 0
  AND (tagged_owner.id IS NULL OR tagged_owner.access IS NULL OR tagged_owner.access = 'public')
  AND (
    (tagged.type LIKE 'node.medium.%' AND tagged.draft = 0 AND tagged.created_at > ?)
    OR (tagged.type LIKE 'node.actor.%' AND edge.created_at > ?)
  )`

// trendingProfile is the profile a use of a tag counts for: a post's
// writer, or the profile tagged. Each profile is counted once, however many
// of its posts carry the tag, so that one profile cannot make a tag trend;
// and every kind of profile counts, people, groups, events and channels,
// here and elsewhere (the user, 2026-10-18).
const trendingProfile = `CASE WHEN tagged.type LIKE 'node.medium.%' THEN tagged.created_by ELSE tagged.id END`

// The profiles that used each of some tags since a time, each once, as
// Trending counts them.
var trendingProfiles = `
SELECT edge.node_a_id,
       COUNT(DISTINCT ` + trendingProfile + `)
FROM edges AS edge
JOIN nodes AS tagged ON tagged.id = edge.node_b_id
LEFT JOIN nodes AS tagged_owner ON tagged_owner.id = tagged.owner_id
WHERE edge.node_a_id IN ({{ids}})
  AND edge.type IN ({{types}})
  AND ` + trendingUse + `
  {{limited}}
GROUP BY edge.node_a_id`

func (r *graphRepo) TrendingProfiles(req *graphpb.TrendingRequest, ids []int64) (map[int64]uint64, error) {
	profiles := map[int64]uint64{}
	if len(ids) == 0 || len(req.EdgeTypes) == 0 {
		return profiles, nil
	}
	args := []any{}
	for _, id := range ids {
		args = append(args, id)
	}
	for _, each := range req.EdgeTypes {
		args = append(args, each)
	}
	cutoff := trendingCutoff(req.TimeWindow)
	args = append(args, cutoff, cutoff, cutoff)
	// Not a limited server's uses, as Trending counts them.
	limited := ""
	if names := limitedNames(); len(names) > 0 {
		condition, limitedArgs := onLimitedServer("tagged", names)
		limited = "AND NOT " + condition
		args = append(args, limitedArgs...)
	}
	query := strings.NewReplacer(
		"{{ids}}", placeholders(len(ids)),
		"{{types}}", placeholders(len(req.EdgeTypes)),
		"{{limited}}", limited,
	).Replace(trendingProfiles)

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var count uint64
		if err := rows.Scan(&id, &count); err != nil {
			return nil, err
		}
		profiles[id] = count
	}
	return profiles, rows.Err()
}

// setBlockedLikersQuery leaves out, of the people who like something, those
// its owner or its writer has blocked: a block takes out of sight, for every
// reader, what the blocked person left on what is the blocker's. Their like
// is kept, and comes back if the block is lifted.
func setBlockedLikersQuery(query sq.SelectBuilder, edgeTypes []string, direction string) sq.SelectBuilder {
	if len(edgeTypes) != 1 || edgeTypes[0] != constants.EdgeBaseLikeEntityType {
		return query
	}
	if direction != "" && direction != constants.GraphQueryDirectionInbound {
		return query
	}
	return query.Where(sq.Expr(`NOT EXISTS (
  SELECT 1
  FROM edges AS liker_block
  JOIN nodes AS liked
    ON liked.id = edge.node_b_id
  WHERE liker_block.type = ?
    AND liker_block.node_b_id = node.id
    AND liker_block.node_a_id IN (liked.owner_id, liked.created_by)
)`, constants.EdgeBlockEntityType))
}

// Filled in, as Explore lists profiles (the user, 2026-11-30): a profile
// photo, and a bio or a cover photo; and, for a profile here, at least so
// many followers. A profile from another server is asked for no count, since
// only its followers here are known.
const exploreFilledIn = `(
	node.avatar_filename <> ''
	AND (node.body <> '' OR node.cover_filename <> '')
	AND (COALESCE(node.uri, '') <> '' OR node.follower_count >= ?)
)`

// An event, as Explore lists them: a picture, its profile or cover photo,
// and a description.
const exploreEventFilledIn = `(
	(node.avatar_filename <> '' OR node.cover_filename <> '')
	AND node.body <> ''
)`

// setExploreProfilesQuery keeps the profiles filled in enough to show
// somebody deciding whether to join.
func setExploreProfilesQuery(query sq.SelectBuilder, minFollowers uint32) sq.SelectBuilder {
	return query.Where(exploreFilledIn, minFollowers)
}
