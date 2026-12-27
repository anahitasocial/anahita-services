package main

import (
	"net/http"

	"translation/cmd/api/handlers"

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

	translations.POST("/profiles", r.handler.Translations.TranslateProfile, r.authorize).
		Summary("Translate a profile").
		Describe("Its About text: a person's, a group's, an event's or a channel's, from here or "+
			"from another server. Its language is detected, and is its owner's own where it cannot "+
			"be told; a profile that is not open to everybody is translated only by a translator "+
			"the server runs itself.").
		Viewer(apidoc.SignedIn).
		Scope(libs_constants.OAuthScopeMediaRead).
		Takes(&handlers.TranslateProfileRequest{}).
		Sends(http.StatusOK, handlers.ProfileTranslation{}).
		Sends(http.StatusBadRequest, libs_responses.Refusal{}, "`language_invalid`").
		Refuses(http.StatusNotFound, "there is no such profile, or the reader may not see it").
		Sends(http.StatusUnprocessableEntity, libs_responses.Refusal{},
			"`language_unknown`, which language it is in cannot be told; `same_language`; or "+
				"`pair_unsupported`, no translator here has the two languages, or it has no About text").
		Refuses(http.StatusTooManyRequests, "the reader has asked for too many lately").
		Sends(http.StatusServiceUnavailable, libs_responses.Refusal{},
			"`unavailable`, every translator that could have failed")

	translations.GET("/detections", r.handler.Translations.BrowseDetections, r.authorize).
		Summary("Languages of posts and profiles").
		Describe("The language each post and profile asked about is in, where it is known: a "+
			"post's as its author gave it, or detected where they did not; a profile's About text "+
			"as detected, or its owner's own. A client offers Translate under one whose language "+
			"is in `from` of Languages and is not the reader's. One the reader may not see, or "+
			"whose language is not known, is left out.").
		Viewer(apidoc.SignedIn).
		Scope(libs_constants.OAuthScopeMediaRead).
		Takes(&handlers.DetectionsRequest{}).
		Sends(http.StatusOK, []handlers.Detection{}).
		Refuses(http.StatusBadRequest, "an id is not a number, or there are more than 50").
		Refuses(http.StatusTooManyRequests, "the reader has asked about too many lately")

	translations.GET("/languages", r.handler.Translations.Languages, r.authorize).
		Summary("Languages").
		Describe("What may be translated here: from any language of `from` into any of `to`, "+
			"other than a language into itself. A client offers Translate under a post in one of "+
			"`from`, for a reader whose language is in `to`; under a message by `private`, what a "+
			"translator the server runs itself has, for a message goes to no other.").
		Viewer(apidoc.SignedIn).
		Sends(http.StatusOK, handlers.LanguagesAnswer{})

	return doc
}
