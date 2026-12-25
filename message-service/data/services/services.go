package services

import (
	"anahita-libs/data/services"
	"message/config"
)

func NewServices(config *config.Config) *Services {
	return &Services{
		ActorsGRPC:      services.NewActorsGRPC(config),
		FilesGRPC:       services.NewFilesGRPC(config),
		GraphNodeGRPC:   services.NewGraphNodeGRPC(config),
		MediaGRPC:       services.NewMediaGRPC(config),
		SocialgraphGRPC: services.NewSocialgraphGRPC(config),
	}
}

type Services struct {
	// The people in a conversation: who they are, and their pictures.
	ActorsGRPC services.ActorsGRPCInterface
	FilesGRPC  services.FilesGRPCInterface
	// Whether somebody may see a post they share.
	GraphNodeGRPC services.GraphNodeGRPCInterface
	MediaGRPC     services.MediaGRPCInterface
	// Who follows and who blocks whom: who may message whom.
	SocialgraphGRPC services.SocialgraphGRPCInterface
}
