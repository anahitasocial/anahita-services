package handlers

import (
	"context"
	"time"

	"translation/config"
	"translation/data/services"
	"translation/providers"

	"anahita-libs/data/entities"
	an_mw "anahita-libs/middleware"
	"anahita-libs/ratelimit"

	"github.com/labstack/echo/v4"
)

// Translator is what translates: providers.Chain; a test has another.
type Translator interface {
	Languages(ctx context.Context) providers.Languages
	LocalLanguages(ctx context.Context) providers.Languages
	Translate(ctx context.Context, texts []string, from, to string, open bool) (providers.Translated, error)
}

// Detector tells which language a text is in, among those given:
// detect.Detector; a test has another. "" where it cannot tell for sure.
type Detector interface {
	Language(texts []string, among []string) string
}

// Cache keeps translations made: sessions.CacheInterface.
type Cache interface {
	Get(key string) (string, bool, error)
	Set(key string, value string, ttl time.Duration) error
}

type Env struct {
	Config     *config.Config
	Srv        *services.Services
	Translator Translator
	Detector   Detector
	Cache      Cache
	Limiter    ratelimit.Counter
	// MembersOnly is whether the server serves nothing to people who are
	// not signed in (policy.MembersOnly): then no post is open to
	// everybody, and none goes to a provider that is not Local.
	MembersOnly bool
}

type Handlers struct {
	Translations *translationsHandler
	Internal     *InternalHandler
}

func NewHandlers(env *Env) *Handlers {
	return &Handlers{
		Translations: &translationsHandler{env},
		Internal:     &InternalHandler{env},
	}
}

func getViewer(c echo.Context) *entities.Viewer {
	return an_mw.GetViewer(c)
}
