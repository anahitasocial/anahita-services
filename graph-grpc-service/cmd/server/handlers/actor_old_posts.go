package handlers

import (
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/proto/graphpb"
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// A person's choice to delete their old posts (roadmap row 132 of
// anahita-web). Whose they may read or change is the caller's to ask:
// their own alone.

// ReadOldPosts is a person's choice, with how many of their posts it takes
// tomorrow. With a choice to try, that one is counted instead, and the one
// saved is left as it is.
func (h *actorHandler) ReadOldPosts(ctx context.Context, req *graphpb.OldPostsReadRequest) (*graphpb.OldPosts, error) {
	if req.GetPersonId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "a person is required")
	}
	choice, err := h.env.Repos.OldPosts.Read(req.PersonId)
	if err != nil {
		return nil, err
	}
	counted := choice
	if req.Trying != nil {
		counted = services.OldPostsFromProto(req.Trying)
		if !entities.IsOldPostsAge(counted.AfterDays) {
			return nil, status.Error(codes.InvalidArgument, "not an age offered")
		}
	}
	return h.oldPosts(req.PersonId, choice, counted)
}

// EditOldPosts saves a person's choice; one that takes other posts than
// before starts a day later.
func (h *actorHandler) EditOldPosts(ctx context.Context, req *graphpb.OldPostsEditRequest) (*graphpb.OldPosts, error) {
	if req.GetPersonId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "a person is required")
	}
	choice := services.OldPostsFromProto(req.Choice)
	if !entities.IsOldPostsAge(choice.AfterDays) {
		return nil, status.Error(codes.InvalidArgument, "not an age offered")
	}
	if choice.MinInteractions < 0 || choice.MinInteractions > entities.OldPostsMaxInteractions {
		return nil, status.Error(codes.InvalidArgument, "too many likes and reposts")
	}
	saved, err := h.env.Repos.OldPosts.Edit(req.PersonId, choice)
	if err != nil {
		return nil, err
	}
	return h.oldPosts(req.PersonId, saved, saved)
}

// oldPosts is a choice with the count of another: how many posts would go
// a day from now.
func (h *actorHandler) oldPosts(personID int64, choice, counted entities.OldPosts) (*graphpb.OldPosts, error) {
	count, err := h.env.Repos.OldPosts.Count(personID, counted, time.Now().Add(entities.OldPostsDelay))
	if err != nil {
		return nil, err
	}
	out := services.OldPostsToProto(choice)
	out.WouldDelete = count
	return out, nil
}
