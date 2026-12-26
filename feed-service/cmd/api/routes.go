package main

import (
	"net/http"

	"feed/cmd/api/handlers"
	"feed/requests"

	"anahita-libs/apidoc"
	libs_constants "anahita-libs/constants"
	"anahita-libs/responses"

	"github.com/labstack/echo/v4"
)

type Routes struct {
	handler   *handlers.Handlers
	authorize echo.MiddlewareFunc
	setViewer echo.MiddlewareFunc
}

func NewRoutes(
	handler *handlers.Handlers,
	authorize echo.MiddlewareFunc,
	setViewer echo.MiddlewareFunc,
) *Routes {
	return &Routes{
		handler:   handler,
		authorize: authorize,
		setViewer: setViewer,
	}
}

// Init registers the routes, each with its description, and answers with
// the descriptions: docs/api/feed-service.json is made of them.
func (r *Routes) Init(e *echo.Echo) *apidoc.Service {
	doc := apidoc.NewService("feed-service", "Feeds",
		"The home feed and a profile's posts, custom feeds that a person makes and names "+
			"(feeds.md), and reposts.").Federates(apidoc.Fediverse, apidoc.Bluesky)
	api := doc.On(e)

	// definition is the refusal of a custom feed's definition, for every
	// route that takes one.
	definition := "why the definition was refused: `malformed`, `unknown_field`, `too_broad`, " +
		"`too_many_actors`, `too_many_hashtags`, `too_many_keywords`, `too_many_locations`, " +
		"`keyword_length`, `invalid_hashtag`, `unknown_media_type`, `unknown_actor_type`, " +
		"`invalid_actor`, `invalid_location`, `invalid_language`, `invalid_near` (an area's point " +
		"or radius, 1 to 500 km), `unknown_origin`, `invalid_min_reactions` (0 to 1000) or `unknown_order`; and, reading a feed of " +
		"what is near its reader with no `near_latitude` and `near_longitude`, `location_needed`; " +
		"`invalid` for a field"

	// feedList is what the routes that answer with several custom feeds
	// send.
	feedList := responses.Unpaged[*handlers.CustomFeedResponse]{}

	// --- Feeds ---
	// The home feed and a profile's posts. The group carries no
	// middleware: each route names its own. These two are public: no
	// token is needed, and when one is sent the caller is known
	// (r.setViewer), so that what is in them is what the viewer may see.
	feeds := api.Group("feeds")

	feeds.GET("/leaders/", r.handler.FeedLeaders.Browse, r.setViewer).
		Summary("The home feed").
		Describe("Posts from the profiles the viewer follows, and the viewer's own but not their "+
			"reposts, the latest first. In order of time, not ranked: a ranked feed is a custom "+
			"feed the viewer makes.").
		Viewer(apidoc.Anyone).
		Takes(requests.NewFeedLeadersRequest().Browse).
		Sends(http.StatusOK, responses.List[*responses.NodeItem]{})

	feeds.GET("/actor/:actor_id/", r.handler.FeedActor.Browse, r.setViewer).
		Summary("A profile's posts, replies or reposts").
		Describe("The ones the viewer may see, its pin first among its posts. What a person liked "+
			"(`liked`) is sent to that person alone, the latest liked first. Not counted: "+
			"`pagination.has_more` says whether there is a page after this one, and `total` is 0.").
		Viewer(apidoc.Anyone).
		Takes(requests.NewFeedActorRequest().Browse).
		Sends(http.StatusOK, responses.List[*responses.NodeItem]{}).
		Sends(http.StatusUnauthorized, responses.Refusal{},
			"`members_only`: replies are not part of a preview").
		Refuses(http.StatusForbidden,
			"the viewer may not see the profile, or asked for what somebody else liked").
		Refuses(http.StatusNotFound, "there is no such profile")

	// --- Custom feeds ---
	// Making, changing and keeping one need a token (r.authorize); reading
	// one does not, when it is public (r.setViewer). The fixed paths are
	// matched before ":id".
	custom := r.handler.CustomFeed

	feeds.POST("/", custom.Add, r.authorize).
		Summary("Make a custom feed").
		Viewer(apidoc.SignedIn).
		Scope(libs_constants.OAuthScopeMediaWrite).
		Takes(&handlers.CustomFeedFields{}).
		Sends(http.StatusCreated, handlers.CustomFeedResponse{}).
		Refuses(http.StatusForbidden, "the viewer may not make one").
		Sends(http.StatusConflict, responses.Refusal{}, "`too_many_feeds`").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, definition)

	feeds.GET("/mine", custom.Mine, r.authorize).
		Summary("The viewer's custom feeds").
		Viewer(apidoc.SignedIn).
		Sends(http.StatusOK, feedList)

	feeds.GET("/pinned", custom.Pinned, r.authorize).
		Summary("The feeds on the viewer's home page").
		Describe("Theirs and other people's they keep there, in order.").
		Viewer(apidoc.SignedIn).
		Sends(http.StatusOK, feedList)

	feeds.GET("/discover", custom.Discover, r.setViewer).
		Summary("Feeds people have shared").
		Describe("The ones the viewer may see, the newest first and never ranked. Paged by how "+
			"many came before, with no total. With `oid`, one profile's feeds, its Feeds tab, for "+
			"anybody: the ones the viewer may see, and all of them for the profile's own person. "+
			"With `whose`, not with `oid`, for somebody signed in: `everyone`, the same with the "+
			"viewer's own kept to themselves among them; `following`, the feeds of the people they "+
			"follow; `mine`, theirs, all of them.").
		Viewer(apidoc.Anyone).
		Takes(&handlers.CustomFeedDiscoverRequest{}).
		Sends(http.StatusOK, handlers.DiscoverPage{}).
		Refuses(http.StatusBadRequest, "`whose` is not everyone, following or mine, or is given with `oid`").
		Refuses(http.StatusUnauthorized, "`whose` asked for by somebody not signed in")

	feeds.PUT("/pins", custom.EditPins, r.authorize).
		Summary("Set the feeds on the viewer's home page").
		Describe("The whole list, in order. Answers with it.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.CustomFeedPinsRequest{}).
		Sends(http.StatusOK, feedList).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, "`too_many_pins`; or "+
			"`feed_not_found`, one the viewer may not see")

	feeds.POST("/preview", custom.Preview, r.authorize).
		Summary("Try a definition").
		Describe("The first page of what a feed of this definition would show, before it is made.").
		Viewer(apidoc.SignedIn).
		Scope(libs_constants.OAuthScopeMediaWrite).
		Takes(&handlers.CustomFeedPreviewRequest{}).
		Sends(http.StatusOK, handlers.CustomFeedPage{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, definition)

	feeds.GET("/:id", custom.Read, r.setViewer).
		Summary("One custom feed").
		Describe("With the profiles and places its definition names, the ones the viewer may see, "+
			"in `references`.").
		Viewer(apidoc.Anyone).
		Takes(&handlers.CustomFeedIDRequest{}).
		Sends(http.StatusOK, handlers.CustomFeedResponse{}).
		Refuses(http.StatusNotFound, "there is no such feed that the viewer may see")

	feeds.PATCH("/:id", custom.Edit, r.authorize).
		Summary("Change a custom feed").
		Viewer(apidoc.SignedIn).
		Scope(libs_constants.OAuthScopeMediaWrite).
		Takes(&handlers.CustomFeedEditRequest{}).
		Sends(http.StatusOK, handlers.CustomFeedResponse{}).
		Refuses(http.StatusForbidden, "it is not the viewer's").
		Refuses(http.StatusNotFound, "there is no such feed").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, definition)

	feeds.DELETE("/:id", custom.Delete, r.authorize).
		Summary("Delete a custom feed").
		Viewer(apidoc.SignedIn).
		Scope(libs_constants.OAuthScopeMediaWrite).
		Takes(&handlers.CustomFeedIDRequest{}).
		SendsNothing(http.StatusNoContent, "it is gone").
		Refuses(http.StatusForbidden, "it is not the viewer's").
		Refuses(http.StatusNotFound, "there is no such feed")

	feeds.GET("/explore/items", custom.Explore, r.setViewer).
		Summary("A page of Explore's posts").
		Describe("What was written on this server and on other servers it knows, by people who "+
			"chose to be discovered, with at least `EXPLORE_POSTS_MIN_REACTIONS` likes, replies and "+
			"reposts from others that this server knows of (1 unless set), newest first and never "+
			"ranked; no replies. For somebody signed in, not their "+
			"own posts, nor those by or on profiles they follow. As the viewer may see it, and "+
			"paged as a custom feed is, by the `next_cursor` of the page before.").
		Viewer(apidoc.Anyone).
		Takes(&handlers.ExploreItemsRequest{}).
		Sends(http.StatusOK, handlers.CustomFeedPage{}).
		Refuses(http.StatusBadRequest, "the cursor or the limit is not one")

	feeds.GET("/:id/items", custom.Items, r.setViewer).
		Summary("A page of a custom feed").
		Describe("What it shows, as the viewer may see it, the latest first. Paged by what came "+
			"before: the next page is asked for with the `next_cursor` of this one.").
		Viewer(apidoc.Anyone).
		Takes(&handlers.CustomFeedItemsRequest{}).
		Sends(http.StatusOK, handlers.CustomFeedPage{}).
		Refuses(http.StatusNotFound, "there is no such feed that the viewer may see").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{},
			"`malformed`: the cursor is not one")

	feeds.POST("/:id/copy", custom.Copy, r.authorize).
		Summary("Copy a custom feed").
		Describe("A feed of the viewer's own with the same definition, to change.").
		Viewer(apidoc.SignedIn).
		Scope(libs_constants.OAuthScopeMediaWrite).
		Takes(&handlers.CustomFeedCopyRequest{}).
		Sends(http.StatusCreated, handlers.CustomFeedResponse{}).
		Refuses(http.StatusForbidden, "the viewer may not copy it").
		Refuses(http.StatusNotFound, "there is no such feed that the viewer may see").
		Sends(http.StatusConflict, responses.Refusal{}, "`too_many_feeds`").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{}, "`malformed`")

	// pin describes keeping a feed on the viewer's home page and taking it
	// off, which differ only in their summary.
	pin := func(what string) func(*apidoc.Route) {
		return func(route *apidoc.Route) {
			route.
				Summary(what).
				Viewer(apidoc.SignedIn).
				Takes(&handlers.CustomFeedIDRequest{}).
				SendsNothing(http.StatusNoContent, "done").
				Refuses(http.StatusNotFound, "there is no such feed that the viewer may see").
				Sends(http.StatusConflict, responses.Refusal{}, "`too_many_pins`")
		}
	}

	feeds.PUT("/:id/pin", custom.Pin, r.authorize).
		With(pin("Keep a feed on the viewer's home page"))

	feeds.DELETE("/:id/pin", custom.Unpin, r.authorize).
		With(pin("Take it off the viewer's home page"))

	// --- Reposts ---
	// Every route needs a token (r.authorize).
	reposts := api.Group("reposts/", r.authorize)

	reposts.GET(":parent_id/", r.handler.Repost.Browse).
		Summary("Who reposted a post").
		Viewer(apidoc.SignedIn).
		Takes(requests.NewRepostRequest().Browse).
		Sends(http.StatusOK, responses.List[*responses.ActorNodeItem]{}).
		Refuses(http.StatusForbidden, "the viewer may not see it")

	reposts.POST(":parent_id/", r.handler.Repost.Add).
		Summary("Repost a post").
		Describe("Answers with the repost.").
		Viewer(apidoc.SignedIn).
		Takes(requests.NewRepostRequest().Add).
		Sends(http.StatusCreated, responses.NodeItem{}).
		Refuses(http.StatusForbidden, "the viewer may not repost it")

	reposts.DELETE(":parent_id/", r.handler.Repost.Delete).
		Summary("Undo a repost").
		Viewer(apidoc.SignedIn).
		Takes(requests.NewRepostRequest().Delete).
		SendsNothing(http.StatusOK, "undone").
		Refuses(http.StatusForbidden, "the viewer may not undo this repost")

	return doc
}
