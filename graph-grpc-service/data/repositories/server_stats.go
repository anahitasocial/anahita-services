package repositories

import (
	"context"
	"database/sql"
	"time"

	"anahita-libs/constants"
)

// ServerStats is what the server holds and handles (roadmap row 233 of
// anahita-web), for NodeInfo's metadata.stats: counts alone, nothing that
// names or picks out anybody. Every live node counts, whoever may see it.
// Local is this server's; Fediverse and Bluesky are those it keeps from
// other servers.
type ServerStats struct {
	PeopleLocal, PeopleFediverse, PeopleBluesky uint64
	GroupsLocal, GroupsFediverse                uint64
	EventsLocal, EventsFediverse                uint64
	// Not cancelled, and starting from now on.
	EventsComingUpLocal, EventsComingUpFediverse uint64
	// People here who visited in the last 30 days, and people of other
	// servers whose posts reached this server in them.
	ActiveMonthLocal, ActiveMonthElsewhere uint64
	// Everything kept.
	Nodes, Edges uint64
	// Nodes and edges made in the last 30 days, here and arrived from
	// elsewhere; posts sent to the fediverse; things written to Bluesky.
	// What is still here is what is counted.
	LastMonthItems, LastMonthFediverse, LastMonthBluesky uint64
	CountedAt                                            time.Time
}

// ServerStatsRepoInterface counts them.
type ServerStatsRepoInterface interface {
	Count() (*ServerStats, error)
}

// NewServerStatsRepo returns the count's repository.
func NewServerStatsRepo(db *sql.DB) ServerStatsRepoInterface {
	return &serverStatsRepo{db: db, dbTimeout: purgeStatementTimeout}
}

type serverStatsRepo struct {
	db        *sql.DB
	dbTimeout time.Duration
}

// A remote profile is never enabled = 0 by this server's choice alone, so
// only a local one is asked to be enabled; deleted ones of either are left
// out.
const countProfiles = `
SELECT
  COALESCE(SUM(type = ? AND enabled = 1), 0),
  COALESCE(SUM(type = ?), 0),
  COALESCE(SUM(type = ?), 0),
  COALESCE(SUM(type = ? AND enabled = 1), 0),
  COALESCE(SUM(type = ?), 0),
  COALESCE(SUM(type = ? AND enabled = 1), 0),
  COALESCE(SUM(type = ?), 0),
  COALESCE(SUM(type = ? AND enabled = 1 AND last_visited_at >= UTC_TIMESTAMP() - INTERVAL 30 DAY), 0)
FROM nodes
WHERE type IN (?, ?, ?, ?, ?, ?, ?)
  AND deleted_at IS NULL`

const countEventsComingUp = `
SELECT
  COALESCE(SUM(n.type = ?), 0),
  COALESCE(SUM(n.type = ?), 0)
FROM nodes n
LEFT JOIN events e
  ON e.node_id = n.id
WHERE n.type IN (?, ?)
  AND n.deleted_at IS NULL
  AND n.enabled = 1
  AND n.starts_at >= UTC_TIMESTAMP()
  AND e.cancelled_at IS NULL`

const countActiveElsewhere = `
SELECT COUNT(DISTINCT n.created_by)
FROM nodes n
JOIN nodes author
  ON author.id = n.created_by
WHERE n.created_at >= UTC_TIMESTAMP() - INTERVAL 30 DAY
  AND n.type LIKE 'node.medium.%'
  AND author.type IN (?, ?)`

const countNodes = `
SELECT COUNT(*)
FROM nodes`

const countEdges = `
SELECT COUNT(*)
FROM edges`

const countNodesLastMonth = `
SELECT COUNT(*)
FROM nodes
WHERE created_at >= UTC_TIMESTAMP() - INTERVAL 30 DAY`

const countEdgesLastMonth = `
SELECT COUNT(*)
FROM edges
WHERE created_at >= UTC_TIMESTAMP() - INTERVAL 30 DAY`

const countSentToFediverse = `
SELECT COUNT(*)
FROM activitypub_objects
WHERE created_at >= UTC_TIMESTAMP() - INTERVAL 30 DAY`

const countSentToBluesky = `
SELECT COUNT(*)
FROM atproto_sent
WHERE created_at >= UTC_TIMESTAMP() - INTERVAL 30 DAY`

// Count counts them now.
func (repo *serverStatsRepo) Count() (*ServerStats, error) {
	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	const (
		person        = constants.NodeActorPersonEntityType
		remotePerson  = constants.NodeActorActivityPubPersonEntityType
		blueskyPerson = constants.NodeActorATProtoPersonEntityType
		group         = constants.NodeActorGroupEntityType
		remoteGroup   = constants.NodeActorActivityPubGroupEntityType
		event         = constants.NodeActorEventEntityType
		remoteEvent   = constants.NodeActorActivityPubEventEntityType
	)

	stats := &ServerStats{}
	if err := repo.db.QueryRowContext(ctx, countProfiles,
		person, remotePerson, blueskyPerson, group, remoteGroup, event, remoteEvent, person,
		person, remotePerson, blueskyPerson, group, remoteGroup, event, remoteEvent,
	).Scan(
		&stats.PeopleLocal, &stats.PeopleFediverse, &stats.PeopleBluesky,
		&stats.GroupsLocal, &stats.GroupsFediverse,
		&stats.EventsLocal, &stats.EventsFediverse,
		&stats.ActiveMonthLocal,
	); err != nil {
		return nil, err
	}
	if err := repo.db.QueryRowContext(ctx, countEventsComingUp, event, remoteEvent, event, remoteEvent).
		Scan(&stats.EventsComingUpLocal, &stats.EventsComingUpFediverse); err != nil {
		return nil, err
	}
	if err := repo.db.QueryRowContext(ctx, countActiveElsewhere, remotePerson, blueskyPerson).
		Scan(&stats.ActiveMonthElsewhere); err != nil {
		return nil, err
	}

	var nodesMonth, edgesMonth uint64
	for _, one := range []struct {
		query string
		into  *uint64
	}{
		{countNodes, &stats.Nodes},
		{countEdges, &stats.Edges},
		{countNodesLastMonth, &nodesMonth},
		{countEdgesLastMonth, &edgesMonth},
		{countSentToFediverse, &stats.LastMonthFediverse},
		{countSentToBluesky, &stats.LastMonthBluesky},
	} {
		if err := repo.db.QueryRowContext(ctx, one.query).Scan(one.into); err != nil {
			return nil, err
		}
	}
	stats.LastMonthItems = nodesMonth + edgesMonth
	stats.CountedAt = time.Now().UTC()
	return stats, nil
}
