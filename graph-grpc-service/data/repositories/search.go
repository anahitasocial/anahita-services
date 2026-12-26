package repositories

import (
	"anahita-libs/data/entities"
	"anahita-libs/feeds"
	"anahita-libs/proto/graphpb"
	"anahita-libs/videos"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"graph/ranking"

	"anahita-libs/constants"
	"context"
	"database/sql"

	sq "github.com/Masterminds/squirrel"
)

const earthRadius = 6371000 // metres: distances, and the radius asked for, are in metres

type SearchRepoInterface interface {
	// Count returns the number of Searchs
	Count(req *graphpb.SearchCountRequest, viewer *entities.Viewer) (uint64, error)

	// Counts is how many each tab finds, by scope, in one reading.
	Counts(req *graphpb.SearchCountRequest, viewer *entities.Viewer) (map[string]uint64, error)

	// Browse returns a list of Searchs
	Browse(req *graphpb.SearchBrowseRequest, viewer *entities.Viewer) ([]*entities.AnahitaNode, error)

	// ReadPreferences is somebody's own steps for Most relevant.
	ReadPreferences(personID int64) (map[string]float64, error)

	// EditPreferences keeps them, and answers with what was kept.
	EditPreferences(personID int64, steps map[string]float64) (map[string]float64, error)
}

// NewSearchRepo creates a new Search repository
func NewSearchRepo(db *sql.DB) SearchRepoInterface {
	return &SearchRepo{
		db:        db,
		dbTimeout: searchTimeout,
		ranking:   ranking.FromEnv(),
	}
}

// searchTimeout is how long a search is given. Longer than what other
// reads are (constants.DBTimeout): what was searched for may be anywhere
// in a post, and so every node is read, and on a server with many posts a
// search that is only slow failed instead (banu.io, 2026-12-11).
const searchTimeout = 10 * time.Second

// searchedNodes is the nodes as a search reads them: straight through.
// Its index on deleted_at, NULL for nearly every node, would have the
// database read them one by one through the index instead, at twice the
// time (banu.io, 2026-12-11).
const searchedNodes = "nodes AS node IGNORE INDEX (`deleted_at`)"

// SearchRepo is the Search repository
type SearchRepo struct {
	db        *sql.DB
	dbTimeout time.Duration
	// The weights "Most relevant" is ordered by. See package ranking.
	ranking *ranking.Source
}

// getBaseSelectQuery returns the base select query
func (repo *SearchRepo) getBaseSelectQuery(req *graphpb.SearchBrowseRequest) sq.SelectBuilder {
	query := GetBaseSelectQuery()

	if req.CoordLat != 0.0 && req.CoordLng != 0.0 {
		// Use INNER JOIN since we only want nodes that have a location
		query = query.Join(
			fmt.Sprintf("edges AS location_edge ON location_edge.node_b_id = node.id AND location_edge.type = '%s'", constants.EdgeTagLocationType),
		).Join(
			"nodes AS location ON location_edge.node_a_id = location.id",
		)
	}

	return query
}

func (repo *SearchRepo) calculateDistance(lat float32, lng float32) string {
	return fmt.Sprintf(
		"CEIL((ACOS(SIN(%.3f * PI()/180) * SIN(location.geo_latitude * PI()/180) + COS(%.3f * PI()/180) * COS(location.geo_latitude * PI()/180) * COS((%.3f * PI()/180) - (location.geo_longitude * PI()/180))) * %d))",
		lat, lat, lng, earthRadius,
	)
}

// handleOf is what was searched for as a handle may be written, without
// the `@` or `#` people put before one.
func handleOf(keywords string) string {
	return strings.ToLower(strings.TrimLeft(keywords, "@#"))
}

// wordsMatch is the condition that a node has what was searched for: in
// its name, its handle or its body, in the alt text of any of its images,
// or, for a photo or a video, as the name or the handle of somebody in it,
// their tag approved (roadmap row 103). The
// handle is matched without the `@` somebody typed before it, so that
// `@rastin.example` finds rastin.example.
//
// What is written as a handle, an `@` and then no space, is looked for in
// handles alone: somebody typing `@rastin` is looking for a profile, and
// handles alone are what their full-text index answers at once, where any
// LIKE '%...%' beside it in the condition reads every node (the user,
// 2026-12-11).
//
// The images and the people in them are each a set found once, by the
// words, and a node is looked for in it: asked of each node in turn, as
// they were, they took most of the time a search took.
func wordsMatch(keywords string) sq.Sqlizer {
	if isHandleSearch(keywords) {
		return aliasHas(handleOf(keywords))
	}
	return sq.Or{
		sq.Like{"node.name": "%" + keywords + "%"},
		aliasHas(handleOf(keywords)),
		sq.Like{"node.body": "%" + keywords + "%"},
		sq.Expr(altTextHas, "%"+keywords+"%"),
		sq.Expr(`node.id IN (
        SELECT pictured.node_b_id
        FROM edges AS pictured
        JOIN nodes AS person ON person.id = pictured.node_a_id
        WHERE pictured.type = ?
          AND pictured.meta = ?
          AND (LOWER(person.alias) = ? OR LOWER(person.name) = ?)
    )`, constants.EdgeTagPersonType, constants.TagApproved, handleOf(keywords), strings.ToLower(keywords)),
	}
}

// isHandleSearch is whether what was searched for is written as a handle:
// an `@`, then something, and no space (`@rastin`, `@amos@social.example`).
func isHandleSearch(keywords string) bool {
	return strings.HasPrefix(keywords, "@") &&
		strings.TrimLeft(keywords, "@") != "" &&
		!strings.ContainsAny(keywords, " \t\n")
}

// aliasHas is the condition that a handle holds what was searched for,
// anywhere in it, as LIKE '%...%' would, through the index on handles
// (ft_alias: two letters at a time, by MySQL's ngram parser, with no
// stopwords). The index finds the few handles that may hold it, and LIKE
// keeps those that do: an index rebuilt with stopwords on had left out
// every piece with an "a" or an "i", and "alice" found every handle with
// "ce" in it. A phrase of one letter is shorter than the index's pieces,
// and is looked for as it was.
func aliasHas(handle string) sq.Sqlizer {
	phrase := strings.TrimSpace(strings.ReplaceAll(handle, `"`, ""))
	like := sq.Like{"node.alias": "%" + handle + "%"}
	if utf8.RuneCountInString(phrase) < 2 {
		return like
	}
	return sq.And{sq.Expr("MATCH (node.alias) AGAINST (? IN BOOLEAN MODE)", `"`+phrase+`"`), like}
}

// altTextHas is the condition that the alt text of one of a post's images
// holds what was searched for, as `LIKE` or `REGEXP_LIKE` takes it: what
// an image shows is the post's words as much as its text is, and every
// image counts, not only the first.
const altTextHas = `node.id IN (
        SELECT pictured_file.node_id
        FROM photo_files AS pictured_file
        WHERE pictured_file.alt_text LIKE ?
    )`

// altTextHasWord is altTextHas for a whole word.
const altTextHasWord = `EXISTS (
        SELECT 1
        FROM photo_files AS pictured_file
        WHERE pictured_file.node_id = node.id
          AND REGEXP_LIKE(pictured_file.alt_text, ?, 'i')
    )`

// How well a node matches, as points for where the words are. The first
// that holds is the one counted. Alt text counts as the body does; a
// node found only inside a word of either takes ELSE.
const relevantMatch = `(CASE
    WHEN LOWER(node.alias) = ? THEN ?
    WHEN LOWER(node.name) = ? THEN ?
    WHEN node.name LIKE ? THEN ?
    WHEN node.name LIKE ? THEN ?
    WHEN node.name LIKE ? THEN ?
    WHEN node.alias LIKE ? THEN ?
    WHEN EXISTS (
        SELECT 1
        FROM edges AS tagged
        JOIN nodes AS hashtag ON hashtag.id = tagged.node_a_id
        WHERE tagged.node_b_id = node.id
          AND tagged.type = ?
          AND LOWER(hashtag.name) = ?
    ) THEN ?
    WHEN EXISTS (
        SELECT 1
        FROM edges AS pictured
        JOIN nodes AS person ON person.id = pictured.node_a_id
        WHERE pictured.node_b_id = node.id
          AND pictured.type = ?
          AND pictured.meta = ?
          AND (LOWER(person.alias) = ? OR LOWER(person.name) = ?)
    ) THEN ?
    WHEN REGEXP_LIKE(node.body, ?, 'i') THEN ?
    WHEN ` + altTextHasWord + ` THEN ?
    ELSE ?
END)`

// How useful people have found a node: its likes, saves, replies, reposts,
// quotes and followers, each counted by when it happened (see interest),
// each by a lookup an index answers (replies and quotes apart, since one
// condition on either would read every node for every result; and the
// index on quotes named, since while nearly no post quotes another the
// database judges it not worth using and reads every node instead),
// and the people who cite it, as kept on it (nodes.citation_count, not
// halved with time), on a logarithm so that a thousand comes first and not
// a hundred times first. Then a bonus for what the searcher follows.
const relevantStanding = `(
    ? * LN(1
        + ? * (
            SELECT COALESCE(SUM(%[1]s), 0)
            FROM edges AS liked
            WHERE liked.node_b_id = node.id
              AND liked.type = ?
        )
        + ? * (
            SELECT COALESCE(SUM(%[2]s), 0)
            FROM edges AS saved
            WHERE saved.node_b_id = node.id
              AND saved.type = ?
        )
        + ? * (
            (
                SELECT COALESCE(SUM(%[3]s), 0)
                FROM nodes AS answer
                WHERE answer.parent_id = node.id
            ) + (
                SELECT COALESCE(SUM(%[6]s), 0)
                FROM nodes AS quoting FORCE INDEX (quote_id)
                WHERE quoting.quote_id = node.id
            )
        )
        + ? * (
            SELECT COALESCE(SUM(%[4]s), 0)
            FROM edges AS followed
            WHERE followed.node_b_id = node.id
              AND followed.type = ?
        )
        + ? * node.citation_count
    )
    + %[5]s
)`

// What the searcher follows, or what is on a profile they follow.
const followedByViewer = `(CASE WHEN EXISTS (
        SELECT 1
        FROM edges AS mine
        WHERE mine.type = ?
          AND mine.node_a_id = ?
          AND mine.node_b_id IN (node.id, node.owner_id)
    ) THEN ? ELSE 0 END)`

// picturedWithFollowed is a bonus for what is close to whom the searcher
// follows through a photo or a video (roadmap row 104): a photo or a video
// with somebody they follow in it, or a person in public photos or videos
// with them, tagged or as the one who posted it. Approved tags only; a
// person's photos count only when public, as a suggestion's do.
//
// Binds: the tag type, approved, the follow type and the viewer, for a
// post; then the two picture types, the tag type, approved, the follow type
// and the viewer, the tag type, approved, the follow type and the viewer,
// for a person; then the points.
const picturedWithFollowed = `(CASE WHEN EXISTS (
        SELECT 1
        FROM edges AS tag
        JOIN edges AS followed ON followed.node_b_id = tag.node_a_id
        WHERE tag.type = ?
          AND tag.meta = ?
          AND tag.node_b_id = node.id
          AND followed.type = ?
          AND followed.node_a_id = ?
    ) OR (node.type = '` + constants.NodeActorPersonEntityType + `' AND EXISTS (
        SELECT 1
        FROM nodes AS pic
        WHERE pic.type IN (?, ?)
          AND pic.access = 'public'
          AND pic.deleted_at IS NULL
          AND (
              pic.created_by = node.id
              OR EXISTS (
                  SELECT 1
                  FROM edges AS me
                  WHERE me.type = ?
                    AND me.meta = ?
                    AND me.node_a_id = node.id
                    AND me.node_b_id = pic.id
              )
          )
          AND (
              (pic.created_by <> node.id AND pic.created_by IN (
                  SELECT f.node_b_id
                  FROM edges AS f
                  WHERE f.type = ?
                    AND f.node_a_id = ?
              ))
              OR EXISTS (
                  SELECT 1
                  FROM edges AS them
                  JOIN edges AS f ON f.node_b_id = them.node_a_id
                  WHERE them.type = ?
                    AND them.meta = ?
                    AND them.node_b_id = pic.id
                    AND them.node_a_id <> node.id
                    AND f.type = ?
                    AND f.node_a_id = ?
              )
          )
    )) THEN ? ELSE 0 END)`

func picturedArgs(viewerID int64, points float64) []any {
	return []any{
		constants.EdgeTagPersonType, constants.TagApproved, constants.EdgeFollowEntityType, viewerID,
		constants.NodeMediumPhotoEntityType, videos.NodeType,
		constants.EdgeTagPersonType, constants.TagApproved,
		constants.EdgeFollowEntityType, viewerID,
		constants.EdgeTagPersonType, constants.TagApproved, constants.EdgeFollowEntityType, viewerID,
		points,
	}
}

// interest is how much one sign of interest counts, by when it happened:
// all of it with no half-life, half of it after each half-life.
func interest(column string, halfLifeDays float64) string {
	if halfLifeDays <= 0 {
		return "1"
	}
	return fmt.Sprintf("POW(0.5, GREATEST(TIMESTAMPDIFF(HOUR, %s, UTC_TIMESTAMP()), 0) / %.4f)", column, halfLifeDays*24)
}

// relevance is the two scores a node is ranked by, as columns: how well
// it matches, and its standing, as the operator's weights say.
//
// They are worked out once for each node, as columns, and the order is by
// those columns. Ordered by the expressions themselves, the database ran
// the lookups of the standing again and again as it sorted, and a broad
// word took ten seconds.
func relevance(keywords string, weights ranking.Weights, viewer *entities.Viewer) (match, standing sq.Sqlizer) {
	lower := strings.ToLower(keywords)
	m := weights.Match

	match = sq.Expr(relevantMatch+" AS match_points",
		handleOf(keywords), m.Handle,
		lower, m.Name,
		keywords+"%", m.NameStarts,
		"% "+keywords+"%", m.WordStarts,
		"%"+keywords+"%", m.NameContains,
		// Inside the handle (`decafcoffeeclub`) is as good as inside the
		// name.
		"%"+handleOf(keywords)+"%", m.NameContains,
		constants.EdgeTagHashtagType, strings.TrimLeft(lower, "#"), m.Hashtag,
		// A photo or a video with somebody in it by that name or handle,
		// their tag approved (roadmap row 103), as good as its hashtag.
		constants.EdgeTagPersonType, constants.TagApproved, handleOf(keywords), lower, m.Hashtag,
		`\b`+regexp.QuoteMeta(keywords)+`\b`, m.BodyWord,
		`\b`+regexp.QuoteMeta(keywords)+`\b`, m.BodyWord,
		m.BodyContains,
	)

	return match, Standing(weights, viewer)
}

// Standing is how useful people have found a node lately, with a bonus for
// what the viewer follows, as the operator's weights say: search's Most
// relevant without the words. A hashtag's and a place's posts are ordered
// by it too (graph.go).
func Standing(weights ranking.Weights, viewer *entities.Viewer) sq.Sqlizer {
	following := "0"
	args := []any{
		weights.Useful.Scale,
		weights.Useful.Like, constants.EdgeBaseLikeEntityType,
		weights.Useful.Save, constants.EdgeBaseBookmarkEntityType,
		weights.Useful.Reply,
		weights.Useful.Follow, constants.EdgeFollowEntityType,
		weights.Useful.Cite,
	}
	if viewer != nil && viewer.ID > 0 {
		following = followedByViewer + " + " + picturedWithFollowed
		args = append(args, constants.EdgeFollowEntityType, viewer.ID, weights.Following)
		args = append(args, picturedArgs(viewer.ID, weights.PicturedWithFollowed)...)
	}
	return sq.Expr(fmt.Sprintf(relevantStanding,
		interest("liked.created_at", weights.HalfLifeDays),
		interest("saved.created_at", weights.HalfLifeDays),
		interest("answer.created_at", weights.HalfLifeDays),
		interest("followed.created_at", weights.HalfLifeDays),
		following,
		interest("quoting.created_at", weights.HalfLifeDays),
	), args...)
}

// Count returns the number of Searchs
func (repo *SearchRepo) Count(req *graphpb.SearchCountRequest, viewer *entities.Viewer) (uint64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	query := repo.counted(sq.Select("COUNT(*)"), req, viewer)
	query = repo.getScopeQuery(query, req.Scope)

	sql, args, err := query.ToSql()
	if err != nil {
		return 0, err
	}

	var count uint64
	err = repo.db.QueryRowContext(ctx, sql, args...).Scan(&count)
	if err != nil {
		return 0, err
	}

	return count, nil
}

// Counts is how many each tab of the search page finds: everything, then
// profiles, posts, photos and videos, and feeds, counted in one reading of
// the nodes, where a request for each read them five times over. The
// request's own scope is not read.
func (repo *SearchRepo) Counts(req *graphpb.SearchCountRequest, viewer *entities.Viewer) (map[string]uint64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	scopes := []string{
		constants.SearchScopeActor,
		constants.SearchScopePosts,
		constants.SearchScopeMedium,
		constants.SearchScopeFeed,
	}
	query := sq.Select("COUNT(*)")
	for _, scope := range scopes {
		condition, args, err := scopeCondition(scope).ToSql()
		if err != nil {
			return nil, err
		}
		query = query.Column(sq.Expr("COALESCE(SUM(CASE WHEN "+condition+" THEN 1 ELSE 0 END), 0)", args...))
	}
	query = repo.counted(query, req, viewer)
	query = repo.getScopeQuery(query, constants.SearchScopeAll)

	statement, args, err := query.ToSql()
	if err != nil {
		return nil, err
	}

	totals := make([]uint64, len(scopes)+1)
	into := make([]any, len(totals))
	for i := range totals {
		into[i] = &totals[i]
	}
	if err := repo.db.QueryRowContext(ctx, statement, args...).Scan(into...); err != nil {
		return nil, err
	}

	counts := map[string]uint64{constants.SearchScopeAll: totals[0]}
	for i, scope := range scopes {
		counts[scope] = totals[i+1]
	}
	return counts, nil
}

// counted is what Count and Counts count from: what the viewer may see,
// with the words and the distance, in any scope.
func (repo *SearchRepo) counted(query sq.SelectBuilder, req *graphpb.SearchCountRequest, viewer *entities.Viewer) sq.SelectBuilder {
	query = query.From(searchedNodes)
	query = query.LeftJoin("nodes AS owner ON owner.id = node.owner_id")

	if req.CoordLat != 0.0 && req.CoordLng != 0.0 {
		// Use INNER JOIN since we only want nodes that have a location
		query = query.Join(
			fmt.Sprintf("edges AS location_edge ON location_edge.node_b_id = node.id AND location_edge.type = '%s'", constants.EdgeTagLocationType),
		).Join(
			"nodes AS location ON location_edge.node_a_id = location.id",
		)
	}

	query = SetSearchAccessQuery(query, viewer)
	query = SetMutedQuery(query, viewer)
	query = SetLimitedQuery(query, viewer)
	query = SetUnlistedQuery(query, viewer)
	query = SetLifecycleQuery(query, viewer)
	query = SetArchiveSearchQuery(query, viewer)

	// Strip LIKE metacharacters, as the node browse does. Without this a
	// search for "%" matches every row. Count and Browse must sanitise
	// identically or the total describes a different set than the rows.
	if keywords := sanitizeSearchString(req.Keywords); keywords != "" {
		query = query.Where(wordsMatch(keywords))
	}

	if req.CoordLat != 0.0 && req.CoordLng != 0.0 {
		calculateDistance := repo.calculateDistance(req.CoordLat, req.CoordLng)
		query = query.Where(fmt.Sprintf("%s <= %d", calculateDistance, req.CoordRadius))
	}
	return query
}

// Browse returns a list of Searchs.
//
// Ordered by date, the database stops after the first page. Ordered by
// relevance it must score every match before it knows the first page, and
// building every match's whole row (the author, the owner, the parent and
// what else is read with a node) only to sort them took longer than the
// time a query is given. So relevance is two steps: the ids of the page,
// ranked on the node and its owner alone, then the whole rows of those.
func (repo *SearchRepo) Browse(req *graphpb.SearchBrowseRequest, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	keywords := sanitizeSearchString(req.Keywords)
	if req.Ordering == "relevant" && keywords != "" {
		return repo.browseByRelevance(req, keywords, viewer)
	}

	query := repo.filtered(repo.getBaseSelectQuery(req), req, viewer)
	query = query.OrderBy("node.created_at DESC")
	query = repo.nearestThenID(query, req)
	query = query.Limit(pageLimit(req.Limit)).Offset(req.Offset)

	return FetchNodes(repo.db, query)
}

// filtered is what is found at all: the tab, what the viewer may see, the
// words and the distance.
func (repo *SearchRepo) filtered(query sq.SelectBuilder, req *graphpb.SearchBrowseRequest, viewer *entities.Viewer) sq.SelectBuilder {
	query = repo.getScopeQuery(query, req.Scope)
	query = SetSearchAccessQuery(query, viewer)
	query = SetMutedQuery(query, viewer)
	query = SetLimitedQuery(query, viewer)
	query = SetUnlistedQuery(query, viewer)
	query = SetLifecycleQuery(query, viewer)
	query = SetArchiveSearchQuery(query, viewer)

	// Strip LIKE metacharacters, as the node browse does. Without this a
	// search for "%" matches every row. Count and Browse must sanitise
	// identically or the total describes a different set than the rows.
	if keywords := sanitizeSearchString(req.Keywords); keywords != "" {
		query = query.Where(wordsMatch(keywords))
	}

	if req.CoordLat != 0.0 && req.CoordLng != 0.0 {
		calculateDistance := repo.calculateDistance(req.CoordLat, req.CoordLng)
		// In metres, as in Count. Multiplied again here, a search within
		// 25 km listed what was 25,000 km away.
		query = query.Where(fmt.Sprintf("%s <= %d", calculateDistance, req.CoordRadius))
	}
	return query
}

// nearestThenID ends an order: the nearest first when a distance was
// chosen, then the id, so that two of the same standing keep their places
// from one page to the next.
func (repo *SearchRepo) nearestThenID(query sq.SelectBuilder, req *graphpb.SearchBrowseRequest) sq.SelectBuilder {
	if req.CoordLat != 0.0 && req.CoordLng != 0.0 {
		distanceCalculation := repo.calculateDistance(req.CoordLat, req.CoordLng)
		query = query.OrderBy(fmt.Sprintf("%s ASC", distanceCalculation))
	}
	return query.OrderBy("node.id DESC")
}

func (repo *SearchRepo) browseByRelevance(req *graphpb.SearchBrowseRequest, keywords string, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	// The page's ids. What may be seen is decided on the node and its
	// owner, which is all this reads.
	ranked := sq.Select("node.id").From(searchedNodes).
		LeftJoin("nodes AS owner ON node.owner_id = owner.id")
	if req.CoordLat != 0.0 && req.CoordLng != 0.0 {
		ranked = ranked.Join(
			fmt.Sprintf("edges AS location_edge ON location_edge.node_b_id = node.id AND location_edge.type = '%s'", constants.EdgeTagLocationType),
		).Join(
			"nodes AS location ON location_edge.node_a_id = location.id",
		)
	}
	// The installation's weights, as the searcher has leaned them, where
	// they have (search_preferences.go).
	weights := repo.ranking.Weights()
	if viewer != nil && viewer.ID > 0 {
		if steps, err := repo.ReadPreferences(viewer.ID); err == nil && len(steps) > 0 {
			weights = weights.Adjusted(steps)
		}
	}
	match, standing := relevance(keywords, weights, viewer)
	ranked = ranked.Column(match).Column(sq.Alias(standing, "standing"))
	// "People and groups I follow first": what they follow, or what is on
	// a profile they follow, before everything else, however it matches.
	followedFirst := req.FollowedFirst && viewer != nil && viewer.ID > 0
	if followedFirst {
		// Pictured with whom they follow counts as followed too (roadmap
		// row 104), after what they follow themselves.
		followedArgs := append([]any{constants.EdgeFollowEntityType, viewer.ID, 2}, picturedArgs(viewer.ID, 1)...)
		ranked = ranked.Column(sq.Expr("("+followedByViewer+" + "+picturedWithFollowed+") AS followed", followedArgs...))
	}
	ranked = repo.filtered(ranked, req, viewer)
	if followedFirst {
		ranked = ranked.OrderBy("followed DESC")
	}
	ranked = ranked.OrderBy("match_points DESC")
	// "Prefer recent": among results that match alike, the newest first,
	// and only then by standing.
	if req.RecentFirst {
		ranked = ranked.OrderBy("node.created_at DESC")
	}
	ranked = ranked.OrderBy("standing DESC")
	ranked = repo.nearestThenID(ranked, req)
	ranked = ranked.Limit(pageLimit(req.Limit)).Offset(req.Offset)

	ids, err := repo.idsOf(ranked)
	if err != nil || len(ids) == 0 {
		return nil, err
	}

	// Their whole rows, put back in the order they were ranked in.
	nodes, err := FetchNodes(repo.db, GetBaseSelectQuery().Where(sq.Eq{"node.id": ids}))
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*entities.AnahitaNode, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	ordered := make([]*entities.AnahitaNode, 0, len(ids))
	for _, id := range ids {
		if node, ok := byID[id]; ok {
			ordered = append(ordered, node)
		}
	}
	return ordered, nil
}

// idsOf reads the first column of each row, the id; the scores after it
// are only there to order by.
func (repo *SearchRepo) idsOf(query sq.SelectBuilder) ([]int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	statement, args, err := query.ToSql()
	if err != nil {
		return nil, err
	}
	rows, err := repo.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		rest := make([]any, len(columns)-1)
		for i := range rest {
			rest[i] = new(sql.RawBytes)
		}
		if err := rows.Scan(append([]any{&id}, rest...)...); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (repo *SearchRepo) getScopeQuery(query sq.SelectBuilder, scope string) sq.SelectBuilder {
	return query.Where(scopeCondition(scope))
}

// scopeCondition is what a tab of the search page holds.
func scopeCondition(scope string) sq.Sqlizer {
	actorCondition := sq.Like{"node.type": constants.NodeActorPrefixEntityType + "%"}
	mediumCondition := sq.Like{"node.type": constants.NodeMediumPrefixEntityType + "%"}

	// A custom feed somebody has shared. One kept to its owner is not
	// found, by anybody: its owner has it under their own feeds.
	feedCondition := sq.And{
		sq.Eq{"node.type": feeds.NodeType},
		sq.NotEq{"node.access": constants.AnahitaAccessMyself},
	}

	// Photos and videos alone: what other networks call media.
	pictureCondition := sq.Eq{"node.type": []string{constants.NodeMediumPhotoEntityType, videos.NodeType}}

	switch scope {
	case constants.SearchScopeActor:
		return actorCondition
	case constants.SearchScopePosts:
		return mediumCondition
	case constants.SearchScopeMedium:
		return pictureCondition
	case constants.SearchScopeFeed:
		return feedCondition
	default:
		return sq.Or{actorCondition, mediumCondition, feedCondition}
	}
}
