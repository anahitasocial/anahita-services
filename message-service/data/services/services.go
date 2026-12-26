package services

import (
	"anahita-libs/data/services"
	"message/config"
)

func NewServices(config *config.Config) *Services {
	return &Services{
		ActorAdminsGRPC:       services.NewActorAdminsGRPC(config),
		ActorsGRPC:            services.NewActorsGRPC(config),
		FilesGRPC:             services.NewFilesGRPC(config),
		GraphNodeGRPC:         services.NewGraphNodeGRPC(config),
		MediaGRPC:             services.NewMediaGRPC(config),
		SocialgraphFollowGRPC: services.NewSocialgraphFollowGRPC(config),
		SocialgraphGRPC:       services.NewSocialgraphGRPC(config),
	}
}

type Services struct {
	// A chat becoming a group: its admins become the group's.
	ActorAdminsGRPC services.ActorAdminsGRPCInterface
	// The people in a chat: who they are, and their pictures.
	ActorsGRPC services.ActorsGRPCInterface
	FilesGRPC  services.FilesGRPCInterface
	// Whether somebody may see a post they share.
	GraphNodeGRPC services.GraphNodeGRPCInterface
	// A chat's messages, kept as it becomes a group.
	MediaGRPC services.MediaGRPCInterface
	// A chat becoming a group: its followers follow the group.
	SocialgraphFollowGRPC services.SocialgraphFollowGRPCInterface
	// Who follows and who blocks whom: who may message whom.
	SocialgraphGRPC services.SocialgraphGRPCInterface
}
