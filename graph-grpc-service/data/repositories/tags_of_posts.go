package repositories

import (
	"context"
	"strings"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

// The hashtags and locations of many posts at once: the tag in node_a, the
// post in node_b. In the order each was tagged.
const selectTagsOfPosts = `
SELECT tagged.node_b_id,
       tagged.type,
       tag.id,
       tag.name,
       COALESCE(tag.alias, ''),
       COALESCE(tag.geo_latitude, 0),
       COALESCE(tag.geo_longitude, 0)
FROM edges AS tagged
JOIN nodes AS tag ON tag.id = tagged.node_a_id
WHERE tagged.node_b_id IN ({{ids}})
  AND tagged.type IN (?, ?)
  AND tag.enabled = 1
  AND tag.deleted_at IS NULL
ORDER BY tagged.node_b_id, tagged.id`

// The profiles named by their handles: "actor:" and the alias, as
// unique_alias is made (migration-job/schema/init.sql). Never one deleted.
const selectProfilesByUniqueAlias = `
SELECT profile.unique_alias,
       profile.id,
       profile.name,
       profile.alias
FROM nodes AS profile
WHERE profile.unique_alias IN ({{aliases}})
  AND profile.enabled = 1
  AND profile.deleted_at IS NULL`

// OfPosts reads the hashtags and locations of the posts given, in one
// query: a post with none has an empty entry, so that "none" is told from
// "not read". Mentions are not edges for every post (only a profile here,
// named from here, has one), so they are ProfilesByHandle's.
func (r *tagsRepo) OfPosts(postIDs []int64) (map[int64]*entities.PostTags, error) {
	out := make(map[int64]*entities.PostTags, len(postIDs))
	for _, id := range postIDs {
		out[id] = &entities.PostTags{
			Hashtags:  []entities.PostTag{},
			Locations: []entities.PostTag{},
			Mentions:  []entities.PostTag{},
		}
	}
	if len(postIDs) == 0 {
		return out, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	marks := strings.TrimSuffix(strings.Repeat("?,", len(postIDs)), ",")
	query := strings.Replace(selectTagsOfPosts, "{{ids}}", marks, 1)
	args := make([]any, 0, len(postIDs)+2)
	for _, id := range postIDs {
		args = append(args, id)
	}
	args = append(args, constants.EdgeTagHashtagType, constants.EdgeTagLocationType)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var postID int64
		var edgeType string
		var tag entities.PostTag
		if err := rows.Scan(&postID, &edgeType, &tag.ID, &tag.Name, &tag.Alias, &tag.Latitude, &tag.Longitude); err != nil {
			return nil, err
		}
		tags, ok := out[postID]
		if !ok {
			continue
		}
		if edgeType == constants.EdgeTagHashtagType {
			tag.Latitude, tag.Longitude = 0, 0
			tags.Hashtags = append(tags.Hashtags, tag)
		} else {
			tags.Locations = append(tags.Locations, tag)
		}
	}

	return out, rows.Err()
}

// ProfilesByHandle reads the profiles with these handles, here, elsewhere
// in the fediverse (name@host) or on Bluesky (a domain), keyed by the
// handle in lower case. A handle nobody here knows is left out.
func (r *tagsRepo) ProfilesByHandle(handles []string) (map[string]entities.PostTag, error) {
	out := make(map[string]entities.PostTag, len(handles))
	if len(handles) == 0 {
		return out, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	marks := strings.TrimSuffix(strings.Repeat("?,", len(handles)), ",")
	query := strings.Replace(selectProfilesByUniqueAlias, "{{aliases}}", marks, 1)
	args := make([]any, 0, len(handles))
	for _, handle := range handles {
		args = append(args, "actor:"+strings.ToLower(handle))
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var uniqueAlias string
		var profile entities.PostTag
		if err := rows.Scan(&uniqueAlias, &profile.ID, &profile.Name, &profile.Alias); err != nil {
			return nil, err
		}
		out[strings.ToLower(strings.TrimPrefix(uniqueAlias, "actor:"))] = profile
	}

	return out, rows.Err()
}
