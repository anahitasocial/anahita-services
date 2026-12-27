package services

import (
	"translation/config"

	"anahita-libs/data/services"
)

func NewServices(config *config.Config) *Services {
	return &Services{
		GraphNodeGRPC: services.NewGraphNodeGRPC(config),
		MediaGRPC:     services.NewMediaGRPC(config),
	}
}

type Services struct {
	// GraphNodeGRPC reads the post, and answers whether the reader may read
	// it, and whether anybody may.
	GraphNodeGRPC services.GraphNodeGRPCInterface
	// MediaGRPC reads a photo's descriptions of its pictures.
	MediaGRPC services.MediaGRPCInterface
}
