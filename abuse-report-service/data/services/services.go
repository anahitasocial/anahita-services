package services

import (
	"abusereport/config"

	"anahita-libs/data/services"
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
	// ActorsGRPC reads a group's or an event's rules, to check the one a
	// report says was broken.
	ActorsGRPC services.ActorsGRPCInterface
	// FilesGRPC signs the image links on the nodes shown to administrators.
	FilesGRPC services.FilesGRPCInterface
	// GraphNodeGRPC reads what was reported, and answers whether the
	// reporter may see it.
	GraphNodeGRPC services.GraphNodeGRPCInterface
	// MediaGRPC undoes a decision about a post, when an appeal of it is
	// accepted: shows a held post again, or takes off a warning.
	MediaGRPC services.MediaGRPCInterface
	// SocialgraphGRPC answers whether the viewer administers a group or an
	// event, for its own reports.
	SocialgraphGRPC services.SocialgraphGRPCInterface
}
