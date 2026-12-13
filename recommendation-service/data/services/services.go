package services

import (
	"recommendation/config"

	"anahita-libs/data/services"
)

func NewServices(config *config.Config) *Services {
	return &Services{
		ActorsGRPC:    services.NewActorsGRPC(config),
		EventsGRPC:    services.NewEventsGRPC(config),
		FilesGRPC:     services.NewFilesGRPC(config),
		GraphNodeGRPC: services.NewGraphNodeGRPC(config),
		LikesGRPC:     services.NewLikesGRPC(config),
		MediaGRPC:     services.NewMediaGRPC(config),
		RepostGRPC:    services.NewRepostGRPC(config),
		// How the viewer stands with the people a reason names, for who
		// may see whom they follow (roadmap row 151).
		SocialgraphGRPC: services.NewSocialgraphGRPC(config),
	}
}

type Services struct {
	// Reads the profiles that are suggested, as the viewer is sent them
	// anywhere else.
	ActorsGRPC services.ActorsGRPCInterface
	// Reads when a suggested event is, and how many are going.
	EventsGRPC services.EventsGRPCInterface
	// Signs the addresses of their pictures.
	FilesGRPC services.FilesGRPCInterface
	// Says which of the profiles found the viewer may see, and reads what a
	// reason names: a hashtag, the people who follow somebody.
	GraphNodeGRPC services.GraphNodeGRPCInterface
	// Says which related posts the viewer likes, for their cards.
	LikesGRPC services.LikesGRPCInterface
	// Reads the pictures of a related photo post (roadmap row 215).
	MediaGRPC services.MediaGRPCInterface
	// Says which related posts the viewer reposted, for their cards.
	RepostGRPC services.RepostGRPCInterface
	// Reads how the viewer stands with the people a reason names.
	SocialgraphGRPC services.SocialgraphGRPCInterface
}
