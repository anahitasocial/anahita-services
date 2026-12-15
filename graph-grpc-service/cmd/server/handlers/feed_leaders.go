package handlers

import (
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/proto/graphpb"
	"context"
)

type feedLeadersHandler struct {
	graphpb.FeedLeadersServiceServer
	env *Env
}

func NewFeedLeadersHandler(env *Env) *feedLeadersHandler {
	return &feedLeadersHandler{env: env}
}

// Browse return a list of feed nodes from leaders
func (h *feedLeadersHandler) Browse(ctx context.Context, req *graphpb.FeedLeadersBrowseRequest) (*graphpb.FeedLeadersBrowseResponse, error) {

	viewer := entities.NewViewer()
	viewer.ID = req.Viewer.Id
	viewer.PersonType = req.Viewer.PersonType
	viewer.Username = req.Viewer.Username
	viewer.Email = req.Viewer.Email

	results, err := h.env.Repos.FeedLeaders.Browse(req, viewer)
	if err != nil {
		return nil, err
	}

	decoratePosts(h.env, viewer.ID, results, includes{Place: entities.FilterPlaceFeeds})
	markThreads(h.env, results)

	return &graphpb.FeedLeadersBrowseResponse{
		Nodes: services.NodesToGrpc(results),
	}, nil
}
