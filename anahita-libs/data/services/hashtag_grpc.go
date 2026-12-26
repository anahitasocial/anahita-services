package services

import (
	"anahita-libs/data/entities"
	"anahita-libs/proto/graphpb"
	"context"
)

type HashtagGRPCConfigInterface interface {
	GetGraphServiceAddr() string
}

// HashtagSuggestRequest is what somebody writing has typed: the start of
// a hashtag, or the words of a text, and the hashtags already in it.
type HashtagSuggestRequest struct {
	Prefix  string
	Words   []string
	Exclude []string
	Limit   uint32
	// A listing for the Hashtags page rather than an offer: the ones the
	// viewer follows, or all, perhaps beginning with Prefix, ordered by
	// "name" or "uses", a page at a time.
	List         bool
	FollowedOnly bool
	Order        string
	Offset       uint64
}

// HashtagSuggestion is a hashtag in use, offered to somebody writing.
type HashtagSuggestion struct {
	ID       int64
	Alias    string
	Name     string
	Uses     int64
	Followed bool
}

// HashtagGRPCInterface is the graph's hashtags, as offered to somebody
// writing.
type HashtagGRPCInterface interface {
	Suggest(req *HashtagSuggestRequest, viewer *entities.Viewer) ([]*HashtagSuggestion, error)
	// List is the hashtags of a listing, and how many there are in all.
	Browse(req *HashtagSuggestRequest, viewer *entities.Viewer) ([]*HashtagSuggestion, uint64, error)
}

func NewHashtagGRPC(config HashtagGRPCConfigInterface) HashtagGRPCInterface {
	return &HashtagGRPC{config: config}
}

type HashtagGRPC struct {
	config HashtagGRPCConfigInterface
}

// getClient returns the client, on the one connection to the service this
// process keeps (sharedConnection).
func (srv *HashtagGRPC) getClient() (graphpb.HashtagServiceClient, error) {
	conn, err := sharedConnection(srv.config.GetGraphServiceAddr())
	if err != nil {
		return nil, err
	}
	return graphpb.NewHashtagServiceClient(conn), nil
}

// Suggest implements HashtagGRPCInterface.
func (srv *HashtagGRPC) Suggest(req *HashtagSuggestRequest, viewer *entities.Viewer) ([]*HashtagSuggestion, error) {
	found, _, err := srv.Browse(req, viewer)
	return found, err
}

// Browse implements HashtagGRPCInterface.
func (srv *HashtagGRPC) Browse(req *HashtagSuggestRequest, viewer *entities.Viewer) ([]*HashtagSuggestion, uint64, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, 0, err
	}
	resp, err := client.Suggest(context.Background(), &graphpb.HashtagSuggestRequest{
		Viewer:       &graphpb.Viewer{Id: viewer.ID, PersonType: viewer.PersonType},
		Prefix:       req.Prefix,
		Words:        req.Words,
		Exclude:      req.Exclude,
		Limit:        req.Limit,
		List:         req.List,
		FollowedOnly: req.FollowedOnly,
		Order:        req.Order,
		Offset:       req.Offset,
	})
	if err != nil {
		return nil, 0, err
	}

	suggestions := []*HashtagSuggestion{}
	for _, each := range resp.GetSuggestions() {
		suggestions = append(suggestions, &HashtagSuggestion{
			ID:       each.GetId(),
			Alias:    each.GetAlias(),
			Name:     each.GetName(),
			Uses:     each.GetUses(),
			Followed: each.GetFollowed(),
		})
	}
	return suggestions, resp.GetTotal(), nil
}
