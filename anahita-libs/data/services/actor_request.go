package services

import (
	"anahita-libs/constants"
)

type ActorGRPCRequest struct {
	Browse    *ActorGRPCBrowseRequest
	BatchRead *ActorGRPCBatchReadRequest
}

func NewActorGRPCRequest() *ActorGRPCRequest {
	return &ActorGRPCRequest{
		Browse: &ActorGRPCBrowseRequest{
			Offset:    0,
			Limit:     constants.RequestLimitDefault,
			Direction: "desc",
			Ordering:  "updated_at",
			Search:    "",
		},
		BatchRead: &ActorGRPCBatchReadRequest{
			IDs:       []int64{},
			Ordering:  "updated_at",
			Direction: "desc",
		},
	}
}

type ActorGRPCBrowseRequest struct {
	Types     []string `validate:"required,min=1,dive,required"`
	Search    string   `validate:"max=100,omitempty,search_query"`
	Ordering  string   `validate:"max=15,omitempty,oneof=created_at updated_at enabled"`
	Direction string   `validate:"max=4,omitempty,oneof=asc desc"`
	Disabled  bool     `validate:"omitempty"`
	// Only featured actors. An empty Ordering then means most recently
	// featured first.
	Featured bool `validate:"omitempty"`
	// Only those that chose to be discovered (roadmap row 185 of
	// anahita-web).
	Discoverable bool
	// Not the viewer, nor whoever they follow or asked to follow: Explore,
	// for somebody signed in (the user, 2026-11-30).
	Unfollowed bool
	// Only those filled in, as Explore lists them: a profile photo, and a
	// bio or a cover photo; and, for a profile here, at least
	// ExploreMinFollowers followers. One from another server needs no
	// count: only its followers here are known (the user, 2026-11-30).
	Explore             bool
	ExploreMinFollowers uint32
	// Also list the actors the viewer may not see but may ask to follow.
	// They come back marked Restricted, with a name and a picture only.
	IncludeAskable bool
	// Only those this person is an admin of, when not 0.
	AdministeredBy int64
	// Only those this person follows, when not 0.
	FollowedBy int64
	// One from another server only when somebody here follows it.
	FollowedHereIfRemote bool
	Offset               uint64
	Limit                uint64
}

type ActorGRPCBatchReadRequest struct {
	IDs       []int64 `validate:"required,dive,required,numeric"`
	Ordering  string  `validate:"max=15,omitempty,oneof=created_at updated_at enabled"`
	Direction string  `validate:"max=4,omitempty,oneof=asc desc"`
}
