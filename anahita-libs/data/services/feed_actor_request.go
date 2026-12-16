package services

import (
	"anahita-libs/constants"
)

type FeedActorRequest struct {
	Browse *FeedActorBrowseRequest
}

func NewFeedActorRequest() *FeedActorRequest {
	return &FeedActorRequest{
		Browse: &FeedActorBrowseRequest{
			MediumEntityTypes: []string{},
			IncludeLiked:      false,
			IncludeReposts:    true,
			ActorID:           0,
			Offset:            0,
			Limit:             constants.RequestLimitDefault,
		},
	}
}

type FeedActorBrowseRequest struct {
	// Which of the profile's lists. See constants.FeedFilter*.
	Filter            string
	IncludeLiked      bool
	IncludeReposts    bool
	MediumEntityTypes []string
	ActorID           int64
	Offset            uint64
	Limit             uint64
}
