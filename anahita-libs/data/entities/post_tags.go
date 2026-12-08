package entities

// PostTags is what a post is tagged with and who it mentions, read only
// when asked for (include=tags; roadmap row 204 of anahita-web). A nil
// *PostTags on a node means they were not read; an empty one, that the post
// has none.
type PostTags struct {
	Hashtags  []PostTag
	Locations []PostTag
	Mentions  []PostTag
}

// PostTag is one tag of a post. Latitude and longitude are a location's
// alone; Alias is a location's alias or a mentioned profile's handle.
type PostTag struct {
	ID        int64
	Name      string
	Alias     string
	Latitude  float64
	Longitude float64
}
