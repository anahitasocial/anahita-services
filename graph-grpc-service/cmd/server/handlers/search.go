package handlers

import (
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/proto/graphpb"
	"context"
)

type searchHandler struct {
	graphpb.SearchServiceServer
	env *Env
}

func NewSearchHandler(env *Env) *searchHandler {
	return &searchHandler{env: env}
}

// Count return the total number of search results
func (h *searchHandler) Count(ctx context.Context, req *graphpb.SearchCountRequest) (*graphpb.SearchCountResponse, error) {

	viewer := entities.NewViewer()
	viewer.ID = req.Viewer.Id
	viewer.PersonType = req.Viewer.PersonType
	viewer.Username = req.Viewer.Username
	viewer.Email = req.Viewer.Email

	total, err := h.env.Repos.Search.Count(req, viewer)
	if err != nil {
		return nil, err
	}

	return &graphpb.SearchCountResponse{
		Total: total,
	}, nil
}

// Counts is how many each tab finds, by scope, in one reading.
func (h *searchHandler) Counts(ctx context.Context, req *graphpb.SearchCountRequest) (*graphpb.SearchCountsResponse, error) {
	viewer := entities.NewViewer()
	if req.Viewer != nil {
		viewer.ID = req.Viewer.Id
		viewer.PersonType = req.Viewer.PersonType
		viewer.Username = req.Viewer.Username
		viewer.Email = req.Viewer.Email
	}

	totals, err := h.env.Repos.Search.Counts(req, viewer)
	if err != nil {
		return nil, err
	}

	return &graphpb.SearchCountsResponse{Totals: totals}, nil
}

// Browse return a list of search results
func (h *searchHandler) Browse(ctx context.Context, req *graphpb.SearchBrowseRequest) (*graphpb.SearchBrowseResponse, error) {

	viewer := entities.NewViewer()
	viewer.ID = req.Viewer.Id
	viewer.PersonType = req.Viewer.PersonType
	viewer.Username = req.Viewer.Username
	viewer.Email = req.Viewer.Email

	nodes, err := h.env.Repos.Search.Browse(req, viewer)
	if err != nil {
		return nil, err
	}
	decoratePosts(h.env, viewer.ID, nodes, includes{Place: entities.FilterPlacePublic})

	return &graphpb.SearchBrowseResponse{
		Nodes: services.NodesToGrpc(nodes),
	}, nil
}

// ReadPreferences is the viewer's own steps for Most relevant.
func (h *searchHandler) ReadPreferences(ctx context.Context, req *graphpb.SearchPreferencesReadRequest) (*graphpb.SearchPreferences, error) {
	if req.Viewer == nil || req.Viewer.Id <= 0 {
		return &graphpb.SearchPreferences{Steps: map[string]float64{}}, nil
	}
	steps, err := h.env.Repos.Search.ReadPreferences(req.Viewer.Id)
	if err != nil {
		return nil, err
	}
	return &graphpb.SearchPreferences{Steps: steps}, nil
}

// SavePreferences keeps the viewer's own steps, and answers with what was
// kept: a name that may not be set, or a value that is not a step, is not.
func (h *searchHandler) SavePreferences(ctx context.Context, req *graphpb.SearchPreferencesSaveRequest) (*graphpb.SearchPreferences, error) {
	if req.Viewer == nil || req.Viewer.Id <= 0 {
		return &graphpb.SearchPreferences{Steps: map[string]float64{}}, nil
	}
	steps, err := h.env.Repos.Search.SavePreferences(req.Viewer.Id, req.Steps)
	if err != nil {
		return nil, err
	}
	return &graphpb.SearchPreferences{Steps: steps}, nil
}
