package handlers

import (
	an_handlers "anahita-libs/handlers"
	"anahita-libs/ratelimit"
	"photo/cmd/api/permissions"
	"photo/config"
	"photo/data/services"
)

type Env struct {
	Config *config.Config
	Srv    *services.Services
	Perms  *permissions.Permissions
	// Counts downloads, so that one person cannot ask for them without end.
	// nil where there is nothing to count with: downloads are then not
	// limited.
	Limiter ratelimit.Counter
	// How long a profile's posts may be, where a network it posts to takes
	// less than posts.MaxLength (anahita-web row 224): asked of
	// atproto-service.
	Limits an_handlers.PostLimits
}

type Handlers struct {
	Photo *photoHandler
}

func NewHandlers(env *Env) *Handlers {
	return &Handlers{
		Photo: NewPhotoHandler(env),
	}
}
