package handlers

import (
	"context"

	"anahita-libs/proto/graphpb"
)

// SuggestCollections is which of a profile's collections suit a post, for
// Add to collection (roadmap row 66, decision 52): those holding posts with
// its hashtags, then its author's, the viewer's latest first among equals.
// The services that answer with them read each through the gate.
func (h *graphHandler) SuggestCollections(ctx context.Context, req *graphpb.SuggestCollectionsRequest) (*graphpb.SuggestCollectionsResponse, error) {
	viewerID := int64(0)
	if req.GetViewer() != nil {
		viewerID = req.GetViewer().GetId()
	}
	ids, err := h.env.Repos.CollectionSuggestions.Suggest(req.GetOwnerId(), req.GetPostId(), viewerID, req.GetType(), req.GetLimit())
	if err != nil {
		return nil, err
	}
	return &graphpb.SuggestCollectionsResponse{Ids: ids}, nil
}
