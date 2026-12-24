package handlers

import (
	an_handlers "anahita-libs/handlers"
	"anahita-libs/ratelimit"
	"video/cmd/api/permissions"
	"video/config"
	"video/data/repositories"
	"video/data/services"
)

type Env struct {
	Config *config.Config
	Srv    *services.Services
	Perms  *permissions.Permissions
	// Counts downloads, so that one person cannot ask for them without end.
	// nil where there is nothing to count with: downloads are then not
	// limited.
	Limiter ratelimit.Counter
	// Videos from other networks copied here when played (elsewhere.go),
	// and whether a server is one this site refuses.
	Elsewhere repositories.ElsewhereInterface
	Refused   func(host string) bool
	// How long a profile's posts may be, where a network it posts to takes
	// less than posts.MaxLength (anahita-web row 224), and how large its
	// videos' caption files (row 231): asked of atproto-service.
	Limits an_handlers.PostLimits
}

type Handlers struct {
	Video *videoHandler
}

func NewHandlers(env *Env) *Handlers {
	return &Handlers{
		Video: NewVideoHandler(env),
	}
}
