package services

import (
	"anahita-libs/data/services"
	"curation/config"
)

func NewServices(config *config.Config) *Services {
	return &Services{
		ActorsGRPC:      services.NewActorsGRPC(config),
		FeedCustomGRPC:  services.NewFeedCustomGRPC(config),
		FilesGRPC:       services.NewFilesGRPC(config),
		GraphNodeGRPC:   services.NewGraphNodeGRPC(config),
		GraphEdgeGRPC:   services.NewGraphEdgeGRPC(config),
		GraphGRPC:       services.NewGraphGRPC(config),
		MediaGRPC:       services.NewMediaGRPC(config),
		SocialgraphGRPC: services.NewSocialgraphGRPC(config),
	}
}

type Services struct {
	ActorsGRPC services.ActorsGRPCInterface
	// Generated timelines: a custom feed's terms read between two times.
	FeedCustomGRPC services.FeedCustomGRPCInterface
	FilesGRPC      services.FilesGRPCInterface
	// Asked whether a viewer may see a post.
	GraphNodeGRPC services.GraphNodeGRPCInterface
	// A collection's items: a citation edge from it to each post.
	GraphEdgeGRPC services.GraphEdgeGRPCInterface
	// The items in order, as a viewer may see them; and what the instance
	// offers (roadmap row 139).
	GraphGRPC       services.GraphGRPCInterface
	MediaGRPC       services.MediaGRPCInterface
	SocialgraphGRPC services.SocialgraphGRPCInterface
}
