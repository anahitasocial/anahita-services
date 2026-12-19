package repositories

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"context"
	"strings"

	sq "github.com/Masterminds/squirrel"
)

// Limited servers (roadmap row 210 of anahita-web; docs/federation.md,
// "Servers that are limited"). A super administrator limits a server: its
// posts and profiles reach only those who follow them. They are left out
// of what is found (custom feeds, a hashtag's and a location's posts,
// search, threads, Explore, What is on) for anybody who does not follow
// the profile, and for visitors. A profile is still opened by its address,
// and its own feed is untouched; somebody's home page is made of whom they
// follow already.

// limitedServers is the servers limited, by name, as anahita-libs'
// federation.Blocks remembers them. Nil, or none, leaves the queries as
// they were: a server that limits none pays nothing.
var limitedServers func() []string

// limitedNames is the servers limited now.
func limitedNames() []string {
	if limitedServers == nil {
		return nil
	}
	return limitedServers()
}

// onLimitedServer is the SQL of a row, aliased `alias`, whose server is
// one of these or under one, and its arguments.
func onLimitedServer(alias string, names []string) (string, []any) {
	host := "SUBSTRING_INDEX(" + alias + ".origin_domain, ':', 1)"
	parts := []string{host + " IN (" + sq.Placeholders(len(names)) + ")"}
	args := make([]any, 0, len(names)*2)
	for _, name := range names {
		args = append(args, name)
	}
	for _, name := range names {
		parts = append(parts, host+" LIKE ?")
		args = append(args, "%."+name)
	}
	return "(" + alias + ".origin_domain IS NOT NULL AND (" + strings.Join(parts, " OR ") + "))", args
}

// limitedCondition keeps a row, aliased `node`, unless it is from a
// limited server and the viewer follows neither it (a profile) nor who
// wrote it or whose profile it is on (a post). Nil when no server is
// limited.
func limitedCondition(viewer *entities.Viewer) sq.Sqlizer {
	names := limitedNames()
	if len(names) == 0 {
		return nil
	}
	limited, args := onLimitedServer("node", names)
	if viewer == nil || viewer.ID <= 0 {
		return sq.Expr("NOT "+limited, args...)
	}
	args = append(args, constants.EdgeFollowEntityType, viewer.ID)
	return sq.Expr(`(NOT `+limited+` OR EXISTS (
          SELECT 1 FROM edges limited_followed
          WHERE limited_followed.type = ?
            AND limited_followed.node_a_id = ?
            AND limited_followed.node_b_id IN (node.id, COALESCE(node.owner_id, 0), COALESCE(node.created_by, 0))
        ))`, args...)
}

// SetLimitedQuery leaves out of a list what is from a limited server, unless
// the viewer follows it (limitedCondition). For the lists where things are
// found: custom feeds, a hashtag's and a location's posts, search, Explore,
// What is on. Not for a profile's own feed, nor a post opened by its
// address. The row is aliased `node`.
func SetLimitedQuery(sb sq.SelectBuilder, viewer *entities.Viewer) sq.SelectBuilder {
	if condition := limitedCondition(viewer); condition != nil {
		return sb.Where(condition)
	}
	return sb
}

// setLimitedNeighboursQuery applies it to a hashtag's or a location's
// posts, and to no other list of neighbours.
func setLimitedNeighboursQuery(query sq.SelectBuilder, edgeTypes []string, viewer *entities.Viewer) sq.SelectBuilder {
	if !isTagEdges(edgeTypes) {
		return query
	}
	return SetLimitedQuery(query, viewer)
}

// LimitedAmong answers which of these profiles are on a limited server and
// not followed by the viewer: for a thread, whose replies from them are
// left out, as a muted person's are.
func (r *socialgraphRelRepo) LimitedAmong(viewerID int64, actorIDs []int64) (map[int64]bool, error) {
	limited := map[int64]bool{}
	names := limitedNames()
	if len(names) == 0 || len(actorIDs) == 0 {
		return limited, nil
	}

	onServer, args := onLimitedServer("node", names)
	query := sq.Select("node.id").
		From("nodes AS node").
		Where(sq.Eq{"node.id": actorIDs}).
		Where(sq.Expr(onServer, args...))
	if viewerID > 0 {
		query = query.Where(sq.Expr(`NOT EXISTS (
          SELECT 1 FROM edges limited_followed
          WHERE limited_followed.type = ?
            AND limited_followed.node_a_id = ?
            AND limited_followed.node_b_id = node.id
        )`, constants.EdgeFollowEntityType, viewerID))
	}
	sqlText, sqlArgs, err := query.ToSql()
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()
	rows, err := r.db.QueryContext(ctx, sqlText, sqlArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		limited[id] = true
	}
	return limited, rows.Err()
}
