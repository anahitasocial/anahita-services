package repositories

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	an_const "anahita-libs/constants"

	"recommendation/constants"
	"recommendation/scoring"
)

// Related posts and similar profiles (roadmap row 215 of anahita-web): the
// nodes the same edges lead to. Reading only.
//
// WHAT IS FOUND IS THE SAME FOR EVERYBODY, and is kept by the handler: so
// it is only ever what anybody may see, or anybody signed in. Posts open
// to them, by profiles that chose to be discovered; profiles open to them
// that chose it too. Open to members only is the most a server set to
// members only has (SITE_READ_ACCESS, MIN_CONTENT_ACCESS); a visitor is
// still sent only what the graph lets them see. What is kept
// from one viewer alone, a block, a mute, a server they refused, is taken
// out for them afterwards (Hidden), and what the graph keeps from them by
// FilterVisible.

// People: they choose to be discovered (roadmap row 185 of anahita-web).
// A group, an event or a channel makes no such choice: it is found as
// long as it is open.
const somebody = `'node.actor.person-service.person.v1', 'node.actor.activitypub-service.person.v1', 'node.actor.atproto-service.person.v1'`

// A post that may be related to another: open, published, there, not a
// reply, not unlisted (roadmap row 229 of anahita-web), where it was
// posted there and in use, and neither its writer nor where it was posted
// a person who chose not to be discovered. One NOT
// EXISTS for each, each a lookup of one row: one for both, with
// `xw.id IN (x.owner_id, x.created_by)`, was planned again as a range scan
// for every post looked at, and took seconds on banu.io (2026-12-13).
var relatedPost = `x.type LIKE 'node.medium.%'
  AND x.id <> ?
  AND x.access IN ('public', 'registered')
  AND x.enabled = 1
  AND x.draft = 0
  AND x.unlisted = 0
  AND x.deleted_at IS NULL
  AND (x.parent_id IS NULL OR x.parent_id = 0)
  AND EXISTS (
      SELECT 1
      FROM nodes AS xo
      WHERE xo.id = x.owner_id
        AND xo.enabled = 1
        AND xo.deleted_at IS NULL
  )
  AND NOT EXISTS (
      SELECT 1
      FROM nodes AS xw
      WHERE xw.id = x.owner_id
        AND xw.type IN (` + somebody + `)
        AND xw.discoverable = 0
  )
  AND NOT EXISTS (
      SELECT 1
      FROM nodes AS xc
      WHERE xc.id = x.created_by
        AND xc.type IN (` + somebody + `)
        AND xc.discoverable = 0
  )
  AND ` + notLimited("x")

// notLimited is a node, aliased `alias`, that is not from a server this one
// limits (roadmap row 210 of anahita-web): its posts and profiles reach only
// those who follow them, so nothing of it is suggested or shown as related,
// to anybody. The limited are few, found by their own index.
func notLimited(alias string) string {
	host := "SUBSTRING_INDEX(" + alias + ".origin_domain, ':', 1)"
	return `NOT EXISTS (
      SELECT 1
      FROM federation_domain_blocks AS limited
      WHERE limited.severity = 'limit'
        AND ` + alias + `.origin_domain IS NOT NULL
        AND (` + host + ` = limited.domain
          OR ` + host + ` LIKE CONCAT('%.', limited.domain))
  )`
}

// What cites: a collection or a timeline collects; an article cites.
const (
	collects = `k.type IN (?, ?)`
	cites    = `k.type NOT IN (?, ?)`
)

// Something that cites, open to anybody or anybody signed in.
const publicCiter = `k.access IN ('public', 'registered')
  AND k.enabled = 1
  AND k.draft = 0
  AND k.deleted_at IS NULL`

// In the same collections, or cited by the same articles, as the post.
// With which.
var relatedThroughCiters = `
SELECT x.id, COUNT(DISTINCT k.id), GROUP_CONCAT(DISTINCT k.id ORDER BY k.id)
FROM edges AS mine
JOIN nodes AS k ON k.id = mine.node_a_id
JOIN edges AS theirs ON theirs.node_a_id = k.id
JOIN nodes AS x ON x.id = theirs.node_b_id
WHERE mine.type = ?
  AND mine.node_b_id = ?
  AND theirs.type = ?
  AND {{citers}}
  AND ` + publicCiter + `
  AND ` + relatedPost + `
GROUP BY x.id
ORDER BY 2 DESC, x.id
LIMIT ?`

// Cites the same posts as the post does.
var relatedCitingTheSame = `
SELECT x.id, COUNT(DISTINCT mine.node_b_id), ''
FROM edges AS mine
JOIN edges AS theirs ON theirs.node_b_id = mine.node_b_id
JOIN nodes AS x ON x.id = theirs.node_a_id
WHERE mine.type = ?
  AND mine.node_a_id = ?
  AND theirs.type = ?
  AND ` + relatedPost + `
GROUP BY x.id
ORDER BY 2 DESC, x.id
LIMIT ?`

// Carries the post's hashtags: a rare one twice, one on so many posts that
// it says nothing not at all. With which, the rarest first.
var relatedThroughHashtags = `
WITH tags AS (
    SELECT mine.node_a_id AS id, (
        SELECT COUNT(*)
        FROM edges AS every
        WHERE every.type = mine.type
          AND every.node_a_id = mine.node_a_id
    ) AS posts
    FROM edges AS mine
    WHERE mine.type = ?
      AND mine.node_b_id = ?
)
SELECT x.id, SUM(CASE WHEN tags.posts <= ? THEN 2 ELSE 1 END),
       GROUP_CONCAT(tags.id ORDER BY tags.posts, tags.id)
FROM tags
JOIN edges AS theirs ON theirs.node_a_id = tags.id
JOIN nodes AS x ON x.id = theirs.node_b_id
WHERE tags.posts <= ?
  AND theirs.type = ?
  AND ` + relatedPost + `
GROUP BY x.id
ORDER BY 2 DESC, x.id
LIMIT ?`

// At the post's location. With which.
var relatedThroughLocations = `
SELECT x.id, COUNT(DISTINCT mine.node_a_id), GROUP_CONCAT(DISTINCT mine.node_a_id ORDER BY mine.node_a_id)
FROM edges AS mine
JOIN edges AS theirs ON theirs.node_a_id = mine.node_a_id
JOIN nodes AS x ON x.id = theirs.node_b_id
WHERE mine.type = ?
  AND mine.node_b_id = ?
  AND theirs.type = ?
  AND ` + relatedPost + `
GROUP BY x.id
ORDER BY 2 DESC, x.id
LIMIT ?`

// By the same writer, the newest first: filler.
var relatedByTheSameAuthor = `
SELECT x.id, 1, ''
FROM nodes AS p
JOIN nodes AS x ON x.created_by = p.created_by
WHERE p.id = ?
  AND p.created_by > 0
  AND ` + relatedPost + `
ORDER BY x.created_at DESC, x.id
LIMIT ?`

// A profile that may be shown as similar to another: of its kind ({{types}}),
// open, there and in use, for a person chosen to be discovered and not
// asked to be left out of suggestions, a person here with their email confirmed, and an
// event still to come and not called off.
var similarProfile = `c.type IN ({{types}})
  AND c.id <> ?
  AND c.enabled = 1
  AND c.deleted_at IS NULL
  AND c.archived_at IS NULL
  AND (c.discoverable = 1 OR c.type NOT IN (` + somebody + `))
  AND (c.access IS NULL OR c.access IN ('', 'public', 'registered'))
  AND NOT EXISTS (
      SELECT 1
      FROM recommendation_preferences AS hidden
      WHERE hidden.person_id = c.id
        AND hidden.discoverable = 0
  )
  AND (
      c.type <> ?
      OR EXISTS (
          SELECT 1
          FROM auth_accounts AS account
          WHERE account.node_id = c.id
            AND account.email_verified_at IS NOT NULL
      )
  )
  AND (
      c.type NOT IN (?, ?)
      OR (
          c.ends_at > NOW()
          AND NOT EXISTS (
              SELECT 1
              FROM events AS called_off
              WHERE called_off.node_id = c.id
                AND called_off.cancelled_at IS NOT NULL
          )
      )
  )
  AND ` + notLimited("c")

// The profile's open posts: on its profile, or by it anywhere.
const profilePosts = `mine AS (
    SELECT p.id
    FROM nodes AS p
    WHERE p.owner_id = ?
      AND p.type LIKE 'node.medium.%'
      AND p.access IN ('public', 'registered')
      AND p.deleted_at IS NULL
    UNION
    SELECT p.id
    FROM nodes AS p
    WHERE p.created_by = ?
      AND p.type LIKE 'node.medium.%'
      AND p.access IN ('public', 'registered')
      AND p.deleted_at IS NULL
)`

// Posts of theirs are in the same collections, or cited by the same
// articles, as the profile's, by somebody else. With which.
var similarThroughCiters = `
WITH ` + profilePosts + `,
citers AS (
    SELECT DISTINCT k.id
    FROM mine
    JOIN edges AS cite ON cite.node_b_id = mine.id
    JOIN nodes AS k ON k.id = cite.node_a_id
    WHERE cite.type = ?
      AND k.created_by <> ?
      AND {{citers}}
      AND ` + publicCiter + `
)
SELECT c.id, COUNT(DISTINCT citers.id), GROUP_CONCAT(DISTINCT citers.id ORDER BY citers.id)
FROM citers
JOIN edges AS theirs ON theirs.node_a_id = citers.id
JOIN nodes AS p ON p.id = theirs.node_b_id
JOIN nodes AS c ON c.id IN (p.owner_id, p.created_by)
WHERE theirs.type = ?
  AND p.access IN ('public', 'registered')
  AND p.deleted_at IS NULL
  AND ` + similarProfile + `
GROUP BY c.id
ORDER BY 2 DESC, c.id
LIMIT ?`

// They post with the profile's hashtags: a rare one twice, one on so many
// posts that it says nothing not at all. With which, the rarest first.
var similarThroughHashtags = `
WITH ` + profilePosts + `,
tags AS (
    SELECT DISTINCT tag.node_a_id AS id
    FROM mine
    JOIN edges AS tag ON tag.node_b_id = mine.id
    WHERE tag.type = ?
),
rated AS (
    SELECT tags.id, (
        SELECT COUNT(*)
        FROM edges AS every
        WHERE every.type = ?
          AND every.node_a_id = tags.id
    ) AS posts
    FROM tags
),
pairs AS (
    SELECT DISTINCT who.cid, who.tid, who.posts
    FROM (
        SELECT p.owner_id AS cid, rated.id AS tid, rated.posts
        FROM rated
        JOIN edges AS theirs ON theirs.node_a_id = rated.id
        JOIN nodes AS p ON p.id = theirs.node_b_id
        WHERE rated.posts <= ?
          AND theirs.type = ?
          AND p.access IN ('public', 'registered')
          AND p.deleted_at IS NULL
        UNION
        SELECT p.created_by, rated.id, rated.posts
        FROM rated
        JOIN edges AS theirs ON theirs.node_a_id = rated.id
        JOIN nodes AS p ON p.id = theirs.node_b_id
        WHERE rated.posts <= ?
          AND theirs.type = ?
          AND p.access IN ('public', 'registered')
          AND p.deleted_at IS NULL
    ) AS who
    JOIN nodes AS c ON c.id = who.cid
    WHERE ` + similarProfile + `
)
SELECT cid, SUM(CASE WHEN posts <= ? THEN 2 ELSE 1 END),
       GROUP_CONCAT(tid ORDER BY posts, tid)
FROM pairs
GROUP BY cid
ORDER BY 2 DESC, cid
LIMIT ?`

// A group, an event or a channel with admins or hosts in common.
var similarThroughAdmins = `
SELECT c.id, COUNT(DISTINCT theirs.node_a_id), ''
FROM edges AS mine
JOIN edges AS theirs ON theirs.node_a_id = mine.node_a_id
JOIN nodes AS c ON c.id = theirs.node_b_id
WHERE mine.type = ?
  AND mine.node_b_id = ?
  AND theirs.type = ?
  AND ` + similarProfile + `
GROUP BY c.id
ORDER BY 2 DESC, c.id
LIMIT ?`

// At the profile's locations, or posting from them: its own and its
// public posts'. With which.
var similarThroughLocations = `
WITH ` + profilePosts + `,
places AS (
    SELECT DISTINCT tag.node_a_id AS id
    FROM edges AS tag
    WHERE tag.type = ?
      AND (tag.node_b_id = ? OR tag.node_b_id IN (SELECT mine.id FROM mine))
),
pairs AS (
    SELECT DISTINCT who.cid, who.pid
    FROM (
        SELECT theirs.node_b_id AS cid, places.id AS pid
        FROM places
        JOIN edges AS theirs ON theirs.node_a_id = places.id
        WHERE theirs.type = ?
        UNION
        SELECT p.owner_id, places.id
        FROM places
        JOIN edges AS theirs ON theirs.node_a_id = places.id
        JOIN nodes AS p ON p.id = theirs.node_b_id
        WHERE theirs.type = ?
          AND p.access IN ('public', 'registered')
          AND p.deleted_at IS NULL
        UNION
        SELECT p.created_by, places.id
        FROM places
        JOIN edges AS theirs ON theirs.node_a_id = places.id
        JOIN nodes AS p ON p.id = theirs.node_b_id
        WHERE theirs.type = ?
          AND p.access IN ('public', 'registered')
          AND p.deleted_at IS NULL
    ) AS who
    JOIN nodes AS c ON c.id = who.cid
    WHERE ` + similarProfile + `
)
SELECT cid, COUNT(*), GROUP_CONCAT(pid ORDER BY pid)
FROM pairs
GROUP BY cid
ORDER BY 2 DESC, cid
LIMIT ?`

// What a node is, to know which of its own it is related or similar to.
const nodeAt = `
SELECT n.type, n.access, n.enabled = 1 AND n.deleted_at IS NULL
FROM nodes AS n
WHERE n.id = ?`

// Which of these one viewer has kept from themselves: muted while the mute
// lasts, blocked or blocked by, on a server they refused; the node, or
// whoever it belongs to or was written by. And a profile they turned down
// with its ✕, wherever it was suggested: on Recommendations, or as like
// another profile (the user, 2026-12-13).
const hiddenFrom = `
SELECT n.id
FROM nodes AS n
WHERE n.id IN ({{ids}})
  AND (
      EXISTS (
          SELECT 1
          FROM edges AS muted
          WHERE muted.type = ?
            AND muted.node_a_id = ?
            AND muted.node_b_id IN (n.id, n.owner_id, n.created_by)
            AND (muted.ends_at IS NULL OR muted.ends_at > UTC_TIMESTAMP())
      )
      OR EXISTS (
          SELECT 1
          FROM edges AS blocked
          WHERE blocked.type = ?
            AND (
                (blocked.node_a_id = ? AND blocked.node_b_id IN (n.id, n.owner_id, n.created_by))
                OR (blocked.node_b_id = ? AND blocked.node_a_id IN (n.id, n.owner_id, n.created_by))
            )
      )
      OR EXISTS (
          SELECT 1
          FROM person_domain_blocks AS server
          WHERE server.person_id = ?
            AND (SUBSTRING_INDEX(n.origin_domain, ':', 1) = server.domain
              OR SUBSTRING_INDEX(n.origin_domain, ':', 1) LIKE CONCAT('%.', server.domain))
      )
      OR EXISTS (
          SELECT 1
          FROM recommendation_dismissals AS dismissed
          WHERE dismissed.person_id = ?
            AND dismissed.actor_id = n.id
      )
  )`

// The types each kind of profile is, here and on other servers.
var similarKinds = map[string][]string{
	constants.KindPerson: {
		constants.PersonType,
		an_const.NodeActorActivityPubPersonEntityType,
		an_const.NodeActorATProtoPersonEntityType,
	},
	constants.KindGroup: {
		constants.GroupType,
		an_const.NodeActorActivityPubGroupEntityType,
	},
	constants.KindEvent: {
		constants.EventType,
		an_const.NodeActorActivityPubEventEntityType,
	},
	constants.KindChannel: {
		constants.ChannelType,
	},
}

// KindOf is the kind of profile a type is, or "" for a type that is not
// one.
func KindOf(nodeType string) string {
	for kind, types := range similarKinds {
		for _, each := range types {
			if each == nodeType {
				return kind
			}
		}
	}
	return ""
}

// ErrNotFound is a node that is not there, or not in use.
var ErrNotFound = errors.New("not found")

// Node is what a node is, for what may be found for it.
type Node struct {
	Type string
	// Open to anybody, or to anybody signed in: what is found for it is
	// what such a node shows.
	Open bool
}

type SimilarInterface interface {
	// Node says what a node is, or ErrNotFound.
	Node(id int64) (*Node, error)
	// RelatedPosts finds the posts related to a post, by the reason's
	// name.
	RelatedPosts(postID int64) (map[string][]scoring.Hit, error)
	// SimilarProfiles finds the profiles similar to a profile of this
	// kind, by the reason's name.
	SimilarProfiles(actorID int64, kind string) (map[string][]scoring.Hit, error)
	// Hidden is which of these the viewer has kept from themselves.
	Hidden(viewerID int64, ids []int64) (map[int64]bool, error)
	// TypesOf is the type of each of these nodes.
	TypesOf(ids []int64) (map[int64]string, error)
}

type Similar struct {
	*Signals
}

func NewSimilar(db *sql.DB) SimilarInterface {
	return &Similar{Signals: &Signals{db: db, timeout: an_const.DBTimeout}}
}

func (r *Similar) Node(id int64) (*Node, error) {
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()

	var (
		node   Node
		access sql.NullString
		inUse  bool
	)
	err := r.db.QueryRowContext(ctx, nodeAt, id).Scan(&node.Type, &access, &inUse)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !inUse) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	node.Open = access.String == "" || access.String == "public" || access.String == "registered"
	return &node, nil
}

// citersArgs is what {{citers}} asks for: the types that collect.
func citersArgs() []any {
	return []any{an_const.NodeMediumCollectionEntityType, an_const.NodeMediumTimelineEntityType}
}

func (r *Similar) RelatedPosts(postID int64) (map[string][]scoring.Hit, error) {
	limit := constants.SimilarCandidates
	citation := an_const.EdgeMediumCitationType
	hashtag := an_const.EdgeTagHashtagType
	location := an_const.EdgeTagLocationType

	through := func(citers string) string {
		return strings.Replace(relatedThroughCiters, "{{citers}}", citers, 1)
	}
	args := func(before []any, after ...any) []any {
		all := append([]any{}, before...)
		return append(all, after...)
	}

	runs := []struct {
		reason string
		query  string
		args   []any
	}{
		{constants.ReasonCollectedTogether, through(collects),
			args([]any{citation, postID, citation}, append(citersArgs(), postID, limit)...)},
		{constants.ReasonCitedTogether, through(cites),
			args([]any{citation, postID, citation}, append(citersArgs(), postID, limit)...)},
		{constants.ReasonCitesTheSame, relatedCitingTheSame,
			[]any{citation, postID, citation, postID, limit}},
		{constants.ReasonSharesHashtags, relatedThroughHashtags,
			[]any{hashtag, postID, constants.RareHashtagPosts, constants.CommonHashtagPosts, hashtag, postID, limit}},
		{constants.ReasonSameLocation, relatedThroughLocations,
			[]any{location, postID, location, postID, limit}},
		{constants.ReasonSameAuthor, relatedByTheSameAuthor,
			[]any{postID, postID, constants.RelatedLimit}},
	}

	found := map[string][]scoring.Hit{}
	for _, run := range runs {
		hits, err := r.hits(run.query, run.args)
		if err != nil {
			return nil, err
		}
		if len(hits) > 0 {
			found[run.reason] = hits
		}
	}
	return found, nil
}

// profileClause is similarProfile for one kind, and what it asks for.
func profileClause(query, kind string, actorID int64) (string, []any) {
	types := similarKinds[kind]
	marks := strings.TrimSuffix(strings.Repeat("?,", len(types)), ",")
	args := make([]any, 0, len(types)+4)
	for _, each := range types {
		args = append(args, each)
	}
	args = append(args, actorID, constants.PersonType, constants.EventType, an_const.NodeActorActivityPubEventEntityType)
	return strings.Replace(query, "{{types}}", marks, 1), args
}

func (r *Similar) SimilarProfiles(actorID int64, kind string) (map[string][]scoring.Hit, error) {
	found := map[string][]scoring.Hit{}
	if _, ok := similarKinds[kind]; !ok {
		return found, nil
	}

	limit := constants.SimilarCandidates
	citation := an_const.EdgeMediumCitationType
	hashtag := an_const.EdgeTagHashtagType
	location := an_const.EdgeTagLocationType

	type run struct {
		reason string
		query  string
		// What comes before the profile's clause, and after it.
		before []any
		after  []any
	}
	through := func(citers string) string {
		return strings.Replace(similarThroughCiters, "{{citers}}", citers, 1)
	}
	runs := []run{
		{constants.ReasonCollectedWith, through(collects),
			append([]any{actorID, actorID, citation, actorID}, append(citersArgs(), citation)...), []any{limit}},
		{constants.ReasonCitedAlongside, through(cites),
			append([]any{actorID, actorID, citation, actorID}, append(citersArgs(), citation)...), []any{limit}},
		{constants.ReasonPostsAboutTheSame, similarThroughHashtags,
			[]any{actorID, actorID, hashtag, hashtag,
				constants.CommonHashtagPosts, hashtag, constants.CommonHashtagPosts, hashtag},
			[]any{constants.RareHashtagPosts, limit}},
		{constants.ReasonSameArea, similarThroughLocations,
			[]any{actorID, actorID, location, actorID, location, location, location}, []any{limit}},
	}
	// People have no admins.
	if kind != constants.KindPerson {
		runs = append(runs, run{constants.ReasonSameAdmins, similarThroughAdmins,
			[]any{an_const.EdgeActorAdminEntityType, actorID, an_const.EdgeActorAdminEntityType}, []any{limit}})
	}

	for _, each := range runs {
		query, clauseArgs := profileClause(each.query, kind, actorID)
		args := append(append(append([]any{}, each.before...), clauseArgs...), each.after...)
		hits, err := r.hits(query, args)
		if err != nil {
			return nil, err
		}
		if len(hits) > 0 {
			found[each.reason] = hits
		}
	}
	return found, nil
}

func (r *Similar) Hidden(viewerID int64, ids []int64) (map[int64]bool, error) {
	hidden := map[int64]bool{}
	if viewerID <= 0 || len(ids) == 0 {
		return hidden, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()

	args := make([]any, 0, len(ids)+7)
	for _, id := range ids {
		args = append(args, id)
	}
	args = append(args,
		an_const.EdgeMuteEntityType, viewerID,
		an_const.EdgeBlockEntityType, viewerID, viewerID,
		viewerID,
		viewerID,
	)
	query := strings.Replace(hiddenFrom, "{{ids}}", strings.TrimSuffix(strings.Repeat("?,", len(ids)), ","), 1)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		hidden[id] = true
	}
	return hidden, rows.Err()
}

func (r *Similar) TypesOf(ids []int64) (map[int64]string, error) {
	types := map[int64]string{}
	if len(ids) == 0 {
		return types, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()

	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	query := "SELECT n.id, n.type FROM nodes AS n WHERE n.id IN (" +
		strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",") + ")"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id       int64
			nodeType string
		)
		if err := rows.Scan(&id, &nodeType); err != nil {
			return nil, err
		}
		types[id] = nodeType
	}
	return types, rows.Err()
}
