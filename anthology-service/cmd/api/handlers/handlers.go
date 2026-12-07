package handlers

import (
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/event"
	an_mw "anahita-libs/middleware"
	"anahita-libs/ratelimit"
	"anthology/cmd/api/permissions"
	"anthology/config"
	anthology "anthology/data/services"

	"github.com/labstack/echo/v4"
)

type Env struct {
	Config *config.Config
	Srv    *anthology.Services
	Perms  *permissions.Permissions
	// The bus, for telling a post's author it was put in a collection.
	Publisher *event.Publisher
	// Counts posts put in, against ItemsPerHour.
	Limiter ratelimit.Counter
}

type Handlers struct {
	Collection *collectionHandler
}

func NewHandlers(env *Env) *Handlers {
	return &Handlers{
		Collection: &collectionHandler{env},
	}
}

// getViewer is who asks, from the token; never nil.
func getViewer(c echo.Context) *entities.Viewer {
	return an_mw.GetViewer(c)
}

// batchPresignPaths signs the pictures of these posts: a collection's
// cover, and every picture of the posts in it.
func batchPresignPaths(env *Env, items []*entities.AnahitaNode) {
	var portraitNodes []entities.AnahitaNodePortraitInterface
	var ownerAvatarNodes []entities.AnahitaNodeAvatarInterface
	var authorAvatarNodes []entities.AnahitaNodeAvatarInterface
	for _, item := range items {
		portraitNodes = append(portraitNodes, item)
		ownerAvatarNodes = append(ownerAvatarNodes, item.Owner)
		authorAvatarNodes = append(authorAvatarNodes, item.Author)
	}

	services.AttachPhotoFiles(env.Srv.MediaGRPC, items)
	services.BatchPresignPhotoFiles(env.Srv.FilesGRPC, items)

	services.BatchPresignPortrait(env.Srv.FilesGRPC, portraitNodes)
	services.BatchPresignAvatar(env.Srv.FilesGRPC, ownerAvatarNodes)
	services.BatchPresignAvatar(env.Srv.FilesGRPC, authorAvatarNodes)
}
