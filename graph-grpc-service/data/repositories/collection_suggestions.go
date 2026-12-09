package repositories

import (
	"database/sql"

	"anahita-libs/constants"
)

// Which of a profile's collections suit a post, for Add to collection
// (docs/plans/done/collections.md, decision 52; the user, 2026-12-07). Read from
// the profile's own collections and the post alone: nothing anybody did is
// looked at, and nothing is kept.
type CollectionSuggestionsRepoInterface interface {
	// Suggest is the ids of the owner's collections that suit the post, the
	// best first, at most limit.
	Suggest(ownerID, postID, viewerID int64, nodeType string, limit uint32) ([]int64, error)
}

type collectionSuggestionsRepo struct {
	db *sql.DB
}

func NewCollectionSuggestionsRepo(db *sql.DB) CollectionSuggestionsRepoInterface {
	return &collectionSuggestionsRepo{db: db}
}

// The most suggested at once.
const maxCollectionSuggestions = 10

// For each of the owner's collections the viewer could be offered (its
// drafts the viewer's own), not holding the post already: how many of the
// post's hashtags the posts in it have; how many of them its author wrote;
// and when the viewer last put a post in it. Only one with something in
// common with the post is suggested; the viewer's latest first among
// equals.
const suggestCollections = `
SELECT
  c.id,
  (SELECT COUNT(DISTINCT tag.node_a_id)
     FROM edges AS item
     JOIN edges AS tag
       ON tag.node_b_id = item.node_b_id
      AND tag.type = ?
    WHERE item.node_a_id = c.id
      AND item.type = ?
      AND tag.node_a_id IN (
        SELECT mine.node_a_id
          FROM edges AS mine
         WHERE mine.node_b_id = ?
           AND mine.type = ?)) AS tags,
  (SELECT COUNT(*)
     FROM edges AS item
     JOIN nodes AS held
       ON held.id = item.node_b_id
    WHERE item.node_a_id = c.id
      AND item.type = ?
      AND held.created_by = (SELECT post.created_by FROM nodes AS post WHERE post.id = ?)) AS by_author,
  (SELECT MAX(item.created_at)
     FROM edges AS item
    WHERE item.node_a_id = c.id
      AND item.type = ?
      AND item.created_by = ?) AS last_added
FROM nodes AS c
WHERE c.type = ?
  AND c.owner_id = ?
  AND c.enabled = 1
  AND c.deleted_at IS NULL
  AND (c.draft = 0 OR c.created_by = ?)
  AND NOT EXISTS (
    SELECT 1
      FROM edges AS has
     WHERE has.node_a_id = c.id
       AND has.type = ?
       AND has.node_b_id = ?)
HAVING tags > 0 OR by_author > 0
ORDER BY tags DESC, by_author DESC, last_added DESC, c.id DESC
LIMIT ?`

func (r *collectionSuggestionsRepo) Suggest(ownerID, postID, viewerID int64, nodeType string, limit uint32) ([]int64, error) {
	if ownerID <= 0 || postID <= 0 {
		return []int64{}, nil
	}
	if limit == 0 || limit > maxCollectionSuggestions {
		limit = maxCollectionSuggestions
	}
	// Of one kind of collection: a collection's when none is named, and
	// never a type that is not a collection.
	if nodeType != constants.NodeMediumTimelineEntityType {
		nodeType = constants.NodeMediumCollectionEntityType
	}
	citation := constants.EdgeMediumCitationType
	hashtag := constants.EdgeTagHashtagType
	rows, err := r.db.Query(suggestCollections,
		hashtag, citation, postID, hashtag,
		citation, postID,
		citation, viewerID,
		nodeType, ownerID, viewerID,
		citation, postID,
		limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := []int64{}
	for rows.Next() {
		var (
			id, tags, byAuthor int64
			lastAdded          sql.NullTime
		)
		if err := rows.Scan(&id, &tags, &byAuthor, &lastAdded); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
