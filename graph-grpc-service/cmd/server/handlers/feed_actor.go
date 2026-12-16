package handlers

import (
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/proto/graphpb"
	"context"
)

type feedActorHandler struct {
	graphpb.FeedActorServiceServer
	env *Env
}

func NewFeedActorHandler(env *Env) *feedActorHandler {
	return &feedActorHandler{env: env}
}

// Browse return a list of feed nodes from an actor
func (h *feedActorHandler) Browse(ctx context.Context, req *graphpb.FeedActorBrowseRequest) (*graphpb.FeedActorBrowseResponse, error) {

	viewer := entities.NewViewer()
	viewer.ID = req.Viewer.Id
	viewer.PersonType = req.Viewer.PersonType
	viewer.Username = req.Viewer.Username
	viewer.Email = req.Viewer.Email

	results, err := h.env.Repos.FeedActor.Browse(req, viewer)
	if err != nil {
		return nil, err
	}

	decoratePosts(h.env, viewer.ID, results, includes{Place: entities.FilterPlaceProfiles})
	markThreads(h.env, results)

	return &graphpb.FeedActorBrowseResponse{
		Nodes: services.NodesToGrpc(results),
	}, nil
}
