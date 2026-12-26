package handlers

import (
	"text/cmd/api/permissions"
	"text/config"
	"text/data/services"

	an_handlers "anahita-libs/handlers"
	"anahita-libs/linkpreviews"
)

type Env struct {
	Config *config.Config
	Srv    *services.Services
	Perms  *permissions.Permissions
	// Previews of links, as link-preview-service read them. A note that
	// carries one takes its copy from here. Nil where the installation has
	// no cache to read: notes are then saved without.
	Previews *linkpreviews.Store
	// How long a profile's posts may be, where a network it posts to takes
	// less than posts.MaxLength (anahita-web row 224): asked of
	// atproto-service.
	Limits an_handlers.PostLimits
}

type Handlers struct {
	Article  *articleHandler
	Bookmark *bookmarkHandler
	Note     *noteHandler
	Topic    *topicHandler
}

func NewHandlers(env *Env) *Handlers {
	return &Handlers{
		Article:  NewArticleHandler(env),
		Bookmark: NewBookmarkHandler(env),
		Note:     NewNoteHandler(env),
		Topic:    NewTopicHandler(env),
	}
}
