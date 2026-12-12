package services

import "anahita-libs/data/entities"

type SocialgraphFollowRequest struct {
	Edit   *SocialgraphFollowEditRequest
	Add    *SocialgraphFollowAddRequest
	Delete *SocialgraphFollowDeleteRequest
}

func NewSocialgraphFollowRequest() *SocialgraphFollowRequest {
	return &SocialgraphFollowRequest{
		Edit: &SocialgraphFollowEditRequest{
			AcceptFollowRequest: false,
		},
		Add: &SocialgraphFollowAddRequest{
			IsFollowRequest: false,
		},
		Delete: &SocialgraphFollowDeleteRequest{},
	}
}

type SocialgraphFollowEditRequest struct {
	Source              *entities.AnahitaNode
	Target              *entities.AnahitaNode
	Viewer              *entities.Viewer
	AcceptFollowRequest bool
}

type SocialgraphFollowAddRequest struct {
	Source          *entities.AnahitaNode
	Target          *entities.AnahitaNode
	Viewer          *entities.Viewer
	IsFollowRequest bool
	// Nobody is told of the follow: one of many brought in at once, as a
	// person's followers on Bluesky are.
	Quiet bool
}

type SocialgraphFollowDeleteRequest struct {
	Source *entities.AnahitaNode
	Target *entities.AnahitaNode
	Viewer *entities.Viewer
	// The request to follow is what goes, not a follow.
	IsFollowRequest bool
}
