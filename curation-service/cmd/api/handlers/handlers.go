package handlers

import (
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/event"
	an_mw "anahita-libs/middleware"
	"anahita-libs/ratelimit"
	"curation/cmd/api/permissions"
	"curation/config"
	"curation/constants"
	"curation/data/repositories"
	curation "curation/data/services"

	"github.com/labstack/echo/v4"
)

type Env struct {
	Config *config.Config
	Srv    *curation.Services
	Perms  *permissions.Permissions
	// The bus, for telling a post's author it was put in a collection.
	Publisher *event.Publisher
	// Counts posts put in, against ItemsPerHour.
	Limiter ratelimit.Counter
	// The timelines being recorded (recording.go).
	Recordings repositories.RecordingsInterface
}

// Handlers serves each kind of collection at its own path, with the same
// handlers, each given its kind.
type Handlers struct {
	Collection *CollectionHandler
	Timeline   *CollectionHandler
}

func NewHandlers(env *Env) *Handlers {
	return &Handlers{
		Collection: &CollectionHandler{Env: env, kind: constants.Collection},
		Timeline:   &CollectionHandler{Env: env, kind: constants.Timeline},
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
	var coverNodes []entities.AnahitaNodeCoverInterface
	var ownerAvatarNodes []entities.AnahitaNodeAvatarInterface
	var authorAvatarNodes []entities.AnahitaNodeAvatarInterface
	for _, item := range items {
		portraitNodes = append(portraitNodes, item)
		// A collection's cover, or an article's in it.
		if item.CoverFilename != "" {
			coverNodes = append(coverNodes, item)
		}
		ownerAvatarNodes = append(ownerAvatarNodes, item.Owner)
		authorAvatarNodes = append(authorAvatarNodes, item.Author)
	}

	services.AttachPhotoFiles(env.Srv.MediaGRPC, items)
	services.BatchPresignPhotoFiles(env.Srv.FilesGRPC, items)

	services.BatchPresignPortrait(env.Srv.FilesGRPC, portraitNodes)
	if len(coverNodes) > 0 {
		services.BatchPresignCover(env.Srv.FilesGRPC, coverNodes)
	}
	services.BatchPresignAvatar(env.Srv.FilesGRPC, ownerAvatarNodes)
	services.BatchPresignAvatar(env.Srv.FilesGRPC, authorAvatarNodes)
}
