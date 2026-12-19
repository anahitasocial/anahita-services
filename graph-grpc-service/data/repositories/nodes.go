package repositories

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"context"
	"database/sql"
	"fmt"
	"graph/requests"
	"time"

	sq "github.com/Masterminds/squirrel"
)

func NewNodesRepo(db *sql.DB) NodesRepoInterface {
	return &nodesRepo{
		db:        db,
		dbTimeout: constants.DBTimeout,
		edgesRepo: NewEdgesRepo(db).(*edgesRepo),
	}
}

type nodesRepo struct {
	db        *sql.DB
	dbTimeout time.Duration
	edgesRepo *edgesRepo
}

// ownedByFollowedQuery keeps a node whose owner the viewer follows: a
// follow edge from the viewer to the owner, as the home feed asks it.
const ownedByFollowedQuery = `EXISTS (
	SELECT 1
	FROM edges AS followed
	WHERE followed.type = ?
		AND followed.node_a_id = ?
		AND followed.node_b_id = node.owner_id
)`

// Browse retrieves a list of nodes based on the provided browse request and viewer context.
func (r *nodesRepo) Browse(req *requests.NodeBrowseRequest) ([]*entities.AnahitaNode, error) {
	query := GetBaseSelectQuery()

	if len(req.Types) > 0 {
		query = query.Where(sq.Eq{"node.type": req.Types})
	}

	if len(req.OwnerIDs) > 0 {
		query = query.Where(sq.Eq{"node.owner_id": req.OwnerIDs})
	}

	// Owned by somebody the viewer follows. A visitor follows nobody.
	if req.OwnedByFollowed {
		viewerID := int64(0)
		if req.Viewer != nil {
			viewerID = req.Viewer.ID
		}
		query = query.Where(ownedByFollowedQuery, constants.EdgeFollowEntityType, viewerID)
	}

	if len(req.ParentIDs) > 0 {
		query = query.Where(sq.Eq{"node.parent_id": req.ParentIDs})
	}

	if req.TopLevelOnly {
		query = query.Where("node.root_id IS NULL")
	}

	query = listedAsAsked(query, req.Library, req.Drafts, req.Viewer)

	req.Search = sanitizeSearchString(req.Search)
	if req.Search != "" {
		likePattern := "%" + req.Search + "%"
		// By the handle too: somebody may have no name but their handle
		// (roadmap row 103, found tagging people).
		query = query.Where(sq.Or{
			sq.Like{"node.name": likePattern},
			sq.Like{"node.alias": likePattern},
			sq.Like{"node.body": likePattern},
			sq.Like{"owner.name": likePattern},
		})
	}

	// Nearby filtering - only include nodes with valid geo coordinates
	if req.NearbyLatitude != 0 && req.NearbyLongitude != 0 {
		// Filter to only nodes with geo coordinates
		query = query.Where("node.geo_latitude IS NOT NULL")
		query = query.Where("node.geo_longitude IS NOT NULL")

		// Within NearbyRadius metres, when one is asked for.
		if req.NearbyRadius > 0 {
			distanceCalc := r.calculateDistance(req.NearbyLatitude, req.NearbyLongitude)
			// In metres, as the distance is (earthRadius).
			query = query.Where(fmt.Sprintf("%s <= ?", distanceCalc), req.NearbyRadius)
		}

		// Order by distance (closest first)
		distanceCalc := r.calculateDistance(req.NearbyLatitude, req.NearbyLongitude)
		query = query.OrderBy(fmt.Sprintf("%s ASC", distanceCalc))
	}

	query = query.Where(sq.Eq{"node.enabled": req.Enabled})

	// ALWAYS, not `if req.AccessCheck`.
	//
	// AccessCheck is a protobuf bool, so it arrives false unless a caller sets
	// it, and the handler overwrites the repository request's own `true`
	// default with whatever came over the wire. No calling service set it. A
	// privacy gate that a caller has to opt into is a gate that leaks the
	// moment somebody forgets — and everybody had.
	//
	// There is no need for an opt-out: the gate returns early for an
	// administrator, so a privileged read passes an administrator viewer
	// rather than a flag.
	if req.IncludeAskable {
		query = SetActorAccessOrAskableQuery(query, req.Viewer)
	} else {
		query = setAccessQueryForTypes(query, req.Viewer, req.Types)
	}

	if req.Featured {
		query = setFeaturedQuery(query)
	}
	if req.Discoverable {
		query = query.Where(sq.Eq{"node.discoverable": true})
	}
	if req.Unfollowed && req.Viewer != nil {
		query = setUnfollowedQuery(query, req.Viewer.ID)
	}
	if req.AdministeredBy > 0 {
		query = setAdministeredByQuery(query, req.AdministeredBy)
	}
	if req.FollowedBy > 0 {
		query = setFollowedByQuery(query, req.FollowedBy)
	}
	if req.FollowedHereIfRemote {
		query = setFollowedHereIfRemoteQuery(query)
	}
	if req.Explore {
		query = setExploreProfilesQuery(query, req.ExploreMinFollowers)
	}
	// What is not followed yet is found here: nothing of a limited server
	// (roadmap row 210).
	if req.Explore || req.Unfollowed {
		query = SetLimitedQuery(query, req.Viewer)
	}

	if req.Limit == 0 {
		req.Limit = constants.DefaultPageSize
	} else if req.Limit > constants.MaxPageSize {
		req.Limit = constants.MaxPageSize
	}

	// One profile's list is led by what is pinned to it, most recently
	// pinned first. The rest follows in whatever order was asked for, and
	// because it is one ordering over the whole list a pinned post is on
	// the first page and on no other.
	if len(req.OwnerIDs) == 1 && req.NearbyLatitude == 0 && req.NearbyLongitude == 0 {
		query = query.OrderBy("node.pinned DESC", "node.pinned_at DESC")
	}

	// A list of profiles from here and from other servers together puts
	// those here first, so that the people and groups of this server are
	// not lost among the many it has met elsewhere (the user, 2026-12-12).
	// The order asked for runs within each.
	if mixesLocalAndRemote(req.Types) && !req.Featured && req.NearbyLatitude == 0 && req.NearbyLongitude == 0 {
		query = query.OrderBy(localFirst)
	}

	if req.Ordering != "" && req.NearbyLatitude == 0 && req.NearbyLongitude == 0 {
		if req.Ordering == constants.OrderingPopular {
			query = query.OrderBy("(node.repost_count + node.comment_count + node.vote_up_count + node.subscriber_count + node.follower_count + node.citation_count) DESC")
		} else if req.Ordering == constants.OrderingRecent {
			// Two made in the same second: the later one first.
			query = query.OrderBy("node.created_at DESC", "node.id DESC")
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
	} else if req.Featured && req.NearbyLatitude == 0 && req.NearbyLongitude == 0 {
		// The featured list's own order: most recently featured first. The
		// timestamp is the flag and the order at once, which is why it is
		// not a boolean. The id breaks ties, so a page boundary is stable.
		query = query.OrderBy("node.featured_at DESC", "node.id DESC")
	}

	query = query.Limit(req.Limit).Offset(req.Offset)

	return FetchNodes(r.db, query)
}

// Count returns the total number of nodes matching the provided browse request and viewer context.
func (r *nodesRepo) Count(req *requests.NodeCountRequest) (uint64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	query := sq.Select("COUNT(*)").From(
		"nodes AS node",
	).LeftJoin(
		"nodes AS owner ON node.owner_id = owner.id",
	)

	if len(req.Types) > 0 {
		query = query.Where(sq.Eq{"node.type": req.Types})
	}

	if len(req.OwnerIDs) > 0 {
		query = query.Where(sq.Eq{"node.owner_id": req.OwnerIDs})
	}

	if len(req.ParentIDs) > 0 {
		query = query.Where(sq.Eq{"node.parent_id": req.ParentIDs})
	}

	if req.TopLevelOnly {
		query = query.Where("node.root_id IS NULL")
	}

	query = listedAsAsked(query, req.Library, req.Drafts, req.Viewer)

	req.Search = sanitizeSearchString(req.Search)
	if req.Search != "" {
		likePattern := "%" + req.Search + "%"
		// By the handle too: somebody may have no name but their handle
		// (roadmap row 103, found tagging people).
		query = query.Where(sq.Or{
			sq.Like{"node.name": likePattern},
			sq.Like{"node.alias": likePattern},
			sq.Like{"node.body": likePattern},
			sq.Like{"owner.name": likePattern},
		})
	}

	// Nearby filtering - only include nodes with valid geo coordinates
	if req.NearbyLatitude != 0 && req.NearbyLongitude != 0 {
		// Filter to only nodes with geo coordinates
		query = query.Where("node.geo_latitude IS NOT NULL")
		query = query.Where("node.geo_longitude IS NOT NULL")

		// Within NearbyRadius metres, when one is asked for.
		if req.NearbyRadius > 0 {
			distanceCalc := r.calculateDistance(req.NearbyLatitude, req.NearbyLongitude)
			// In metres, as the distance is (earthRadius).
			query = query.Where(fmt.Sprintf("%s <= ?", distanceCalc), req.NearbyRadius)
		}
	}

	query = query.Where(sq.Eq{"node.enabled": req.Enabled})

	// ALWAYS, not `if req.AccessCheck`.
	//
	// AccessCheck is a protobuf bool, so it arrives false unless a caller sets
	// it, and the handler overwrites the repository request's own `true`
	// default with whatever came over the wire. No calling service set it. A
	// privacy gate that a caller has to opt into is a gate that leaks the
	// moment somebody forgets — and everybody had.
	//
	// There is no need for an opt-out: the gate returns early for an
	// administrator, so a privileged read passes an administrator viewer
	// rather than a flag.
	if req.IncludeAskable {
		query = SetActorAccessOrAskableQuery(query, req.Viewer)
	} else {
		query = setAccessQueryForTypes(query, req.Viewer, req.Types)
	}

	// The same narrowing as Browse, or the total describes a different list
	// from the page it is paginating.
	if req.Featured {
		query = setFeaturedQuery(query)
	}
	if req.Discoverable {
		query = query.Where(sq.Eq{"node.discoverable": true})
	}
	if req.Unfollowed && req.Viewer != nil {
		query = setUnfollowedQuery(query, req.Viewer.ID)
	}
	if req.AdministeredBy > 0 {
		query = setAdministeredByQuery(query, req.AdministeredBy)
	}
	if req.FollowedBy > 0 {
		query = setFollowedByQuery(query, req.FollowedBy)
	}
	if req.FollowedHereIfRemote {
		query = setFollowedHereIfRemoteQuery(query)
	}
	if req.Explore {
		query = setExploreProfilesQuery(query, req.ExploreMinFollowers)
	}
	// What is not followed yet is found here: nothing of a limited server
	// (roadmap row 210).
	if req.Explore || req.Unfollowed {
		query = SetLimitedQuery(query, req.Viewer)
	}

	sql, args, err := query.ToSql()
	if err != nil {
		return 0, err
	}

	var count uint64
	err = r.db.QueryRowContext(ctx, sql, args...).Scan(&count)
	if err != nil {
		return 0, err
	}

	return count, nil
}

// setFeaturedQuery narrows a browse or a count to the actors the installation
// features — what onboarding offers a new member to follow.
//
// Enabled is already on every browse, and deleting clears it, so disabled and
// deleted actors are gone before this runs. Archived ones are not: archiving
// leaves `enabled` alone. SetArchiveQuery takes them out, and is given no
// viewer so that it applies to an administrator too — this is the list a new
// member sees, and an administrator checking it should see the same one, not
// a list with the archived accounts back in it.
func setFeaturedQuery(query sq.SelectBuilder) sq.SelectBuilder {
	query = query.Where("node.featured_at IS NOT NULL")

	return SetArchiveQuery(query, nil)
}

// BrowseMutualConnections retrieves mutual connections between two nodes based on the provided request and viewer context.
func (r *nodesRepo) BrowseMutualConnections(req *requests.NodeBrowseMutualConnectionsRequest) ([]*entities.AnahitaNode, error) {
	// Implementation goes here
	return nil, nil
}

// CountConnections returns the total number of connections for a node based on the provided request and viewer context.
func (r *nodesRepo) CountConnections(req *requests.NodeCountConnectionsRequest) (uint64, error) {
	// Implementation goes here
	return 0, nil
}

// calculateDistance returns SQL for Haversine distance calculation in km
func (repo *nodesRepo) calculateDistance(lat float64, lng float64) string {
	return fmt.Sprintf(
		"CEIL((ACOS(SIN(%.6f * PI()/180) * SIN(node.geo_latitude * PI()/180) + COS(%.6f * PI()/180) * COS(node.geo_latitude * PI()/180) * COS((%.6f * PI()/180) - (node.geo_longitude * PI()/180))) * %d))",
		lat, lat, lng, earthRadius,
	)
}
