package main

import (
	"net/http"

	"translation/cmd/api/handlers"
	"translation/providers"

	"anahita-libs/apidoc"
	libs_constants "anahita-libs/constants"
	libs_responses "anahita-libs/responses"

	"github.com/labstack/echo/v4"
)

type Routes struct {
	handler   *handlers.Handlers
	authorize echo.MiddlewareFunc
}

func NewRoutes(handler *handlers.Handlers, authorize echo.MiddlewareFunc) *Routes {
	return &Routes{handler: handler, authorize: authorize}
}

// Init registers the routes, each with its description, and answers with
// the descriptions: docs/api/translation-service.json is made of them.
func (r *Routes) Init(e *echo.Echo) *apidoc.Service {
	doc := apidoc.NewService("translation-service", "Translation",
		"A post in the reader's language, translated by this server's own translator or by DeepL, "+
			"whichever the server runs, and kept for everybody who asks next. Optional: a server may "+
			"not run it, and then answers 404 or 502 here (translation.md).").Federates(apidoc.Here)
	api := doc.On(e)

	// Every route needs a token (r.authorize).
	translations := api.Group("translations")

	translate := func(route *apidoc.Route) {
		route.
			Summary("Translate a post").
			Describe("Its words, the title of an article, a topic, a collection or a timeline, and "+
				"a photo's descriptions of its pictures, in one answer. A post that is not open to "+
				"everybody is translated only by a translator the server runs itself.").
			Viewer(apidoc.SignedIn).
			Scope(libs_constants.OAuthScopeMediaRead).
			Takes(&handlers.TranslateRequest{}).
			Sends(http.StatusOK, handlers.Translation{}).
			Sends(http.StatusBadRequest, libs_responses.Refusal{}, "`language_invalid`").
			Refuses(http.StatusNotFound, "there is no such post, or the reader may not read it").
			Sends(http.StatusUnprocessableEntity, libs_responses.Refusal{},
				"`language_unknown`, the post does not say its language; `same_language`; or "+
					"`pair_unsupported`, no translator here has the two languages").
			Refuses(http.StatusTooManyRequests, "the reader has asked for too many lately").
			Sends(http.StatusServiceUnavailable, libs_responses.Refusal{},
				"`unavailable`, every translator that could have failed")
	}
	translations.POST("", r.handler.Translations.Translate, r.authorize).With(translate)
	translations.POST("/", r.handler.Translations.Translate, r.authorize).With(translate)

	translations.GET("/languages", r.handler.Translations.Languages, r.authorize).
		Summary("Languages").
		Describe("What may be translated here: from any language of `from` into any of `to`, "+
			"other than a language into itself. A client offers Translate under a post in one of "+
			"`from`, for a reader whose language is in `to`.").
		Viewer(apidoc.SignedIn).
		Sends(http.StatusOK, providers.Languages{})

	return doc
}
