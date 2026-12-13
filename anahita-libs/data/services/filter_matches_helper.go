package services

import (
	"anahita-libs/data/entities"
	"anahita-libs/proto/graphpb"
)

// The viewer's word filters a post matches (roadmap row 211 of
// anahita-web), each way across gRPC.

func filterMatchesFromGrpc(m []*graphpb.FilterMatch) []entities.FilterMatch {
	if len(m) == 0 {
		return nil
	}
	matches := make([]entities.FilterMatch, 0, len(m))
	for _, match := range m {
		words := match.GetWords()
		if words == nil {
			words = []string{}
		}
		matches = append(matches, entities.FilterMatch{
			ID: match.GetId(), Name: match.GetName(), Action: match.GetAction(), Words: words,
		})
	}
	return matches
}

// FilterMatchesToGrpc is a post's matches as gRPC carries them.
func FilterMatchesToGrpc(matches []entities.FilterMatch) []*graphpb.FilterMatch {
	if len(matches) == 0 {
		return nil
	}
	m := make([]*graphpb.FilterMatch, 0, len(matches))
	for _, match := range matches {
		m = append(m, &graphpb.FilterMatch{Id: match.ID, Name: match.Name, Action: match.Action, Words: match.Words})
	}
	return m
}
