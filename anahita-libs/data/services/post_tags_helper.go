package services

import (
	"anahita-libs/data/entities"
	"anahita-libs/proto/graphpb"
)

// postTagsFromGrpc keeps nil as nil: tags that were not read.
func postTagsFromGrpc(m *graphpb.PostTags) *entities.PostTags {
	if m == nil {
		return nil
	}

	return &entities.PostTags{
		Hashtags:  postTagListFromGrpc(m.Hashtags),
		Locations: postTagListFromGrpc(m.Locations),
		Mentions:  postTagListFromGrpc(m.Mentions),
	}
}

func postTagListFromGrpc(tags []*graphpb.PostTag) []entities.PostTag {
	out := make([]entities.PostTag, 0, len(tags))
	for _, t := range tags {
		out = append(out, entities.PostTag{
			ID:        t.Id,
			Name:      t.Name,
			Alias:     t.Alias,
			Latitude:  t.Latitude,
			Longitude: t.Longitude,
		})
	}

	return out
}

// PostTagsToGrpc keeps nil as nil: tags that were not read.
func PostTagsToGrpc(tags *entities.PostTags) *graphpb.PostTags {
	if tags == nil {
		return nil
	}

	return &graphpb.PostTags{
		Hashtags:  postTagListToGrpc(tags.Hashtags),
		Locations: postTagListToGrpc(tags.Locations),
		Mentions:  postTagListToGrpc(tags.Mentions),
	}
}

func postTagListToGrpc(tags []entities.PostTag) []*graphpb.PostTag {
	out := make([]*graphpb.PostTag, 0, len(tags))
	for _, t := range tags {
		out = append(out, &graphpb.PostTag{
			Id:        t.ID,
			Name:      t.Name,
			Alias:     t.Alias,
			Latitude:  t.Latitude,
			Longitude: t.Longitude,
		})
	}

	return out
}
