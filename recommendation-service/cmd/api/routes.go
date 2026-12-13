package main

import (
	"net/http"

	"recommendation/cmd/api/handlers"
	"recommendation/data/repositories"

	"anahita-libs/apidoc"
	an_mw "anahita-libs/middleware"
	"anahita-libs/responses"

	"github.com/labstack/echo/v4"
)

type Routes struct {
	handler   *handlers.Handlers
	authorize echo.MiddlewareFunc
	setViewer echo.MiddlewareFunc
}

func NewRoutes(handler *handlers.Handlers, authorize, setViewer echo.MiddlewareFunc) *Routes {
	return &Routes{handler: handler, authorize: authorize, setViewer: setViewer}
}

// Init registers the routes. A suggestion needs somebody signed in: it is
// made to a person, about that person. What goes with a post or a profile
// is the same for everybody, and is for whoever may read the server.
//
// These paths are the contract. An installation that wants its suggestions
// chosen another way runs another service that answers them. See
// docs/recommendations.md.
func (r *Routes) Init(e *echo.Echo) *apidoc.Service {
	doc := apidoc.NewService("recommendation-service", "Recommendations",
		"Who the viewer might follow, with the reasons, worked out from the graph by rules and no "+
			"model; and the viewer's own choices about it. The posts related to a post, and the "+
			"profiles similar to a profile, the same way. Optional: an installation may not run it, "+
			"or may run another service that answers these routes (recommendations.md).").Federates(apidoc.Here)
	api := doc.On(e)

	// --- Recommendations ---
	// Every route needs a token (r.authorize): what is suggested, the
	// viewer's weights for it, and the profiles they have dismissed.
	recommendations := api.Group("recommendations", r.authorize)

	recommendations.GET("/actors", r.handler.Actors.Browse).
		Summary("Who the viewer might follow").
		Describe("People, groups and events, best first, each with why. Nobody the viewer follows "+
			"already, nobody on either side of a block with them, nobody they dismissed, and "+
			"nobody who asked not to be suggested: the whole list is under Who is never suggested "+
			"in recommendations.md.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.ActorsRequest{}).
		Sends(http.StatusOK, handlers.ActorsResponse{})

	// The hashtags offered in the Interests step of signing up.
	recommendations.GET("/interests", r.handler.Interests.Browse).
		Summary("Hashtags to pick from when signing up").
		Describe("The ones on the most public posts lately, the most used first, looking further "+
			"back until enough are found: the last three months, then the year, then all of it.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.InterestsRequest{}).
		Sends(http.StatusOK, responses.Unpaged[repositories.Interest]{})

	recommendations.GET("/preferences", r.handler.Preferences.Read).
		Summary("The viewer's choices").
		Viewer(apidoc.SignedIn).
		Sends(http.StatusOK, handlers.PreferencesResponse{})

	recommendations.PUT("/preferences", r.handler.Preferences.Edit).
		Summary("Change the viewer's choices").
		Describe("What is sent is set, and what is left out is left as it is. Answers with them "+
			"all.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.PreferencesRequest{}).
		Sends(http.StatusOK, handlers.PreferencesResponse{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, "`invalid_weight`: a reason "+
			"there is not, or a weight out of range; nothing is changed")

	recommendations.GET("/dismissals", r.handler.Dismissals.Browse).
		Summary("Whom the viewer is not interested in").
		Viewer(apidoc.SignedIn).
		Sends(http.StatusOK, responses.Unpaged[*responses.ActorBrief]{})

	recommendations.POST("/dismissals", r.handler.Dismissals.Add).
		Summary("Not interested in this one").
		Describe("They are not suggested to the viewer again.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.DismissalAddRequest{}).
		SendsNothing(http.StatusNoContent, "done")

	recommendations.DELETE("/dismissals/:actor_id", r.handler.Dismissals.Delete).
		Summary("Take that back").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.DismissalRemoveRequest{}).
		SendsNothing(http.StatusNoContent, "done")

	// --- Related posts and similar profiles ---
	// For anybody who may read the server: what goes with a post or a
	// profile is the same for everybody. Left out of a preview, as the
	// lists of who follows whom are.
	related := api.Group("recommendations", r.setViewer, an_mw.MembersInPreview())

	related.GET("/related/posts/:id", r.handler.Similar.RelatedPosts).
		Summary("The posts related to a post").
		Describe("A page of them, nine unless `limit` says otherwise, of a hundred at most, "+
			"with the `total` the viewer may see; of any kind, or `kind=photo` for the photo posts alone, `kind=other` for the rest, best first, each with why: in the same collections, "+
			"cited by the same articles, citing the same posts, carrying the same hashtags (the "+
			"rarer the more) or at the same location; then, only to fill, by the same writer. "+
			"Only posts open to anybody, or to anybody signed in, by profiles that chose to be "+
			"discovered, and of those the ones the viewer may see and has not muted or blocked. "+
			"No penalty for age. Worked out once an hour for each post. Empty for a post that "+
			"is not open to them (recommendations.md).").
		Viewer(apidoc.Anyone).
		Takes(&handlers.SimilarRequest{}).
		Sends(http.StatusOK, handlers.RelatedPostsResponse{}).
		Refuses(http.StatusUnauthorized,
			"the installation is in preview and the viewer is not signed in").
		Refuses(http.StatusNotFound, "there is no such post that the viewer may see")

	related.GET("/similar/profiles/:id", r.handler.Similar.SimilarProfiles).
		Summary("The profiles similar to a profile").
		Describe("Up to six of its own kind, people for a person, groups for a group, events "+
			"still to come for an event, channels for a channel, here and on other servers, best "+
			"first, each with why: posts of both in the same collections or cited by the same "+
			"articles, posting with the same hashtags, admins in common, or the same locations. "+
			"Only profiles open to anybody, or to anybody signed in, that chose to be "+
			"discovered, and of those the ones the viewer may see and has not muted or blocked; "+
			"never the viewer. Worked out once a day for each profile (recommendations.md).").
		Viewer(apidoc.Anyone).
		Takes(&handlers.SimilarRequest{}).
		Sends(http.StatusOK, handlers.SimilarProfilesResponse{}).
		Refuses(http.StatusUnauthorized,
			"the installation is in preview and the viewer is not signed in").
		Refuses(http.StatusNotFound, "there is no such profile that the viewer may see")

	return doc
}
