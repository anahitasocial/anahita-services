package services

import (
	"time"

	"anahita-libs/data/entities"
	"anahita-libs/proto/graphpb"
)

// A person's word filters (roadmap row 211 of anahita-web), each way
// across gRPC: an end as Unix seconds, 0 for never.

// WordFiltersFromGrpc is filters as gRPC carried them.
func WordFiltersFromGrpc(m []*graphpb.WordFilter) []entities.WordFilter {
	filters := make([]entities.WordFilter, 0, len(m))
	for _, f := range m {
		filter := entities.WordFilter{
			ID:     f.GetId(),
			Name:   f.GetName(),
			Words:  make([]entities.FilterWord, 0, len(f.GetWords())),
			Places: f.GetPlaces(),
			Action: f.GetAction(),
			Posts:  f.GetPosts(),
		}
		for _, word := range f.GetWords() {
			filter.Words = append(filter.Words, entities.FilterWord{Text: word.GetText(), WholeWord: word.GetWholeWord()})
		}
		if f.GetEndsAt() > 0 {
			ends := time.Unix(f.GetEndsAt(), 0).UTC()
			filter.EndsAt = &ends
		}
		if filter.Places == nil {
			filter.Places = []string{}
		}
		if filter.Posts == nil {
			filter.Posts = []int64{}
		}
		filters = append(filters, filter)
	}
	return filters
}

// WordFiltersToGrpc is filters as gRPC carries them.
func WordFiltersToGrpc(filters []entities.WordFilter) []*graphpb.WordFilter {
	m := make([]*graphpb.WordFilter, 0, len(filters))
	for _, filter := range filters {
		f := &graphpb.WordFilter{
			Id:     filter.ID,
			Name:   filter.Name,
			Places: filter.Places,
			Action: filter.Action,
			Posts:  filter.Posts,
		}
		for _, word := range filter.Words {
			f.Words = append(f.Words, &graphpb.WordFilterWord{Text: word.Text, WholeWord: word.WholeWord})
		}
		if filter.EndsAt != nil {
			f.EndsAt = filter.EndsAt.Unix()
		}
		m = append(m, f)
	}
	return m
}
