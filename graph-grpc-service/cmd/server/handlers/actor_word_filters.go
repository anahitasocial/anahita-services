package handlers

import (
	"anahita-libs/data/services"
	"anahita-libs/proto/graphpb"
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// A person's word filters (roadmap row 211 of anahita-web). Whose they may
// read or change is the caller's to ask: their own alone. What is saved is
// checked by the caller too (actor-service).

func (h *actorHandler) ReadWordFilters(ctx context.Context, req *graphpb.WordFiltersReadRequest) (*graphpb.WordFilters, error) {
	if req.GetPersonId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "a person is required")
	}
	filters, err := h.env.Repos.WordFilters.Read(req.PersonId)
	if err != nil {
		return nil, err
	}
	return &graphpb.WordFilters{Filters: services.WordFiltersToGrpc(filters)}, nil
}

func (h *actorHandler) SaveWordFilters(ctx context.Context, req *graphpb.WordFiltersSaveRequest) (*graphpb.WordFilters, error) {
	if req.GetPersonId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "a person is required")
	}
	filters, err := h.env.Repos.WordFilters.Save(req.PersonId, services.WordFiltersFromGrpc(req.GetFilters()))
	if err != nil {
		return nil, err
	}
	return &graphpb.WordFilters{Filters: services.WordFiltersToGrpc(filters)}, nil
}
