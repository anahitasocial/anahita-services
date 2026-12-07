package main

import (
	"net/http"
	"strings"

	"anthology/cmd/api/handlers"

	"anahita-libs/apidoc"
	libs_constants "anahita-libs/constants"
	"anahita-libs/requests"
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
// the descriptions: docs/api/anthology-service.json is made of them.
func (r *Routes) Init(e *echo.Echo) *apidoc.Service {
	doc := apidoc.NewService("anthology-service", "Collections",
		"Posts gathered and put in order by somebody: each a post of its own, with a title, a "+
			"description and a cover, holding up to 100 posts of any kind (collections.md).")
	api := doc.On(e)

	// write is the scope every route that changes a collection asks for.
	write := libs_constants.OAuthScopeMediaWrite

	// media holds what each route takes, shared by every kind of post.
	media := requests.NewMediumRequest()

	// Each kind of collection at its own path, in a section of its own,
	// served by the same handlers, each given its kind (decision 23).
	doc.Section("collections", "Collections",
		"Posts of any kind, gathered and put in order.").
		Section("albums", "Albums",
			"Photo posts alone, gathered and put in order, read as their pictures. The same routes as "+
				"a collection's, at `/albums`.")
	r.kindRoutes(r.handler.Collection, write, media, nil)(api.Group("collections").In("collections"))
	r.kindRoutes(r.handler.Album, write, media, strings.NewReplacer(
		"a collection", "an album", "Collections", "Albums", "collections", "albums",
		"Collection", "Album", "collection", "album"),
	)(api.Group("albums").In("albums"))

	return doc
}

// kindRoutes registers the routes of one kind of collection, described in
// its own words: words turns "collection" into "album". A collection's are
// described as they are written, with words nil.
func (r *Routes) kindRoutes(h *handlers.CollectionHandler, write string, media *requests.MediumRequest,
	words *strings.Replacer) func(*apidoc.Router) {
	say := func(text string) string {
		if words == nil {
			return text
		}
		return words.Replace(text)
	}
	return func(g *apidoc.Router) {
		// --- Collections ---
		// The reads are public: no token is needed, and when one is sent the
		// caller is known (r.setViewer), so that what is answered is what the
		// viewer may see. Everything else needs a token (r.authorize).

		g.GET("/:owner_id/", h.Browse, r.setViewer).
			Summary(say("A profile's collections")).
			Describe("Those the viewer may see, without their posts.").
			Viewer(apidoc.Anyone).
			Takes(media.Browse).
			Sends(http.StatusOK, responses.List[*responses.MediumNodeItem]{})

		g.GET("/:id", h.Read, r.setViewer).
			Summary(say("One collection")).
			Describe(say("Without its posts, which are read with `GET /collections/{id}/items`.")).
			Viewer(apidoc.Anyone).
			Takes(media.Read).
			Sends(http.StatusOK, responses.MediumNode{}).
			Refuses(http.StatusForbidden, "the viewer may not see it").
			Refuses(http.StatusNotFound, say("there is no such collection"))

		g.POST("/:owner_id/", h.Add, r.authorize).
			Summary(say("Make a collection")).
			Describe("Empty, with a title and, if it says, what it gathers: posts are put in it "+
				"afterwards, one at a time. Its cover is put up as any post's is "+
				"(`POST /covers/{id}/`).").
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(handlers.NewCollectionAddRequest()).
			Sends(http.StatusCreated, responses.MediumNode{}).
			Refuses(http.StatusForbidden, "the viewer may not make one here").
			Refuses(http.StatusNotFound, "there is no such profile")

		g.PATCH("/:id", h.Edit, r.authorize).
			Summary(say("Change a collection's title and description")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&handlers.CollectionEditRequest{}).
			Sends(http.StatusOK, responses.MediumNode{}).
			Refuses(http.StatusForbidden, "the viewer may not change it").
			Refuses(http.StatusNotFound, say("there is no such collection"))

		g.DELETE("/:id", h.Delete, r.authorize).
			Summary(say("Delete a collection")).
			Describe("The posts in it are left alone.").
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(media.Delete).
			SendsNothing(http.StatusOK, "it is gone").
			Refuses(http.StatusForbidden, "the viewer may not delete it").
			Refuses(http.StatusNotFound, say("there is no such collection"))

		// --- What is in it ---
		// Each post in a collection cites it: the post lists it under Cited by.
		g.GET("/:id/items", h.Items, r.setViewer).
			Summary(say("The posts in a collection")).
			Describe("In its order, each only to somebody who could see it anyway: a public "+
				say("collection holding a followers-only post shows that post to followers alone. The ")+
				"total is of the ones the viewer can see.").
			Viewer(apidoc.Anyone).
			Takes(&handlers.ItemsRequest{}).
			Sends(http.StatusOK, responses.List[*responses.MediumNodeItem]{}).
			Refuses(http.StatusForbidden, "the viewer may not see it").
			Refuses(http.StatusNotFound, say("there is no such collection"))

		// --- Pinned to the top of a profile's Collections tab ---
		g.GET("/:owner_id/pins", h.Pins, r.setViewer).
			Summary(say("A profile's pinned collections")).
			Describe("In the order it chose, of the ones the viewer may see: the web app puts them "+
				say("first in the Collections tab. Apart from the profile's one pinned post.")).
			Viewer(apidoc.Anyone).
			Takes(&handlers.PinsRequest{}).
			Sends(http.StatusOK, responses.Unpaged[*responses.MediumNodeItem]{})

		g.PUT("/:owner_id/pins", h.EditPins, r.authorize).
			Summary(say("Pin a profile's collections, in order")).
			Describe("The whole list, which pins, unpins and orders them: up to six of the "+
				"profile's own g. For whoever runs the profile. Answers with the list.").
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&handlers.PinsEditRequest{}).
			Sends(http.StatusOK, responses.Unpaged[*responses.MediumNodeItem]{}).
			Refuses(http.StatusForbidden, "the viewer does not run the profile").
			Sends(http.StatusUnprocessableEntity, responses.Refusal{},
				say("`too_many_pins`: more than six; `pin_not_allowed`: one is not a collection of the profile's"))

		g.GET("/for/:post_id", h.Holders, r.authorize).
			Summary(say("Which of a profile's collections hold a post")).
			Describe("The ids of the ones the viewer may see, of the viewer's own unless "+
				say("`owner_id` names another profile: what Add to collection ticks.")).
			Viewer(apidoc.SignedIn).
			Takes(&handlers.HoldersRequest{}).
			Sends(http.StatusOK, handlers.HoldersResponse{})

		g.PUT("/:id/items/:post_id", h.PutItem, r.authorize).
			Summary(say("Put a post in a collection")).
			Describe("At the end. Any post the viewer can see that it holds, but a reply or a "+
				"collection of any kind: a collection holds every other kind of post, an album photo "+
				"posts alone. One in it already stays where it is. For whoever may change "+
				say("the collection, and on a group whoever the group lets post collections there.")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&handlers.ItemRequest{}).
			SendsNothing(http.StatusOK, say("it is in the collection")).
			Refuses(http.StatusForbidden, say("the viewer may not put posts in the collection")).
			Refuses(http.StatusNotFound, say("there is no such collection or post that the viewer may see")).
			Refuses(http.StatusTooManyRequests, "the viewer put in 200 posts in the last hour").
			Sends(http.StatusUnprocessableEntity, responses.Refusal{},
				"`item_not_allowed`: a reply, a collection of any kind, or a post it does not hold; "+
					"`collection_full`: it holds 100 posts")

		g.DELETE("/:id/items/:post_id", h.DeleteItem, r.authorize).
			Summary(say("Take a post out of a collection")).
			Describe(say("For whoever may change the collection, and for the post's author, who may ")+
				"always take their post out.").
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&handlers.ItemRequest{}).
			SendsNothing(http.StatusOK, "it is out").
			Refuses(http.StatusForbidden, "the viewer may not take it out").
			Refuses(http.StatusNotFound, say("there is no such collection, or the post is not in it"))

		g.PATCH("/:id/items", h.EditOrder, r.authorize).
			Summary(say("Put a collection's posts in a new order")).
			Describe("Every post it holds, each once, in the order they are to be in.").
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&handlers.OrderRequest{}).
			SendsNothing(http.StatusOK, "they are in the new order").
			Refuses(http.StatusForbidden, "the viewer may not change it").
			Refuses(http.StatusNotFound, say("there is no such collection")).
			Sends(http.StatusUnprocessableEntity, responses.Refusal{},
				say("`order_mismatch`: it does not name each post the collection holds, once"))

		// --- Settings ---
		// What may be changed of a collection besides its words, as of any
		// post. Every route needs a token (r.authorize).
		g.PATCH("/:id/access", h.EditAccess, r.authorize).
			Summary("Change who may see it").
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(media.EditAccess).
			Sends(http.StatusOK, responses.MediumNode{}).
			Refuses(http.StatusForbidden,
				"the viewer may not change it, or it may not be shown to them").
			Refuses(http.StatusNotFound, say("there is no such collection"))

		g.PATCH("/:id/comment-status", h.EditCommentStatus, r.authorize).
			Summary("Open or close replies").
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(media.EditCommentStatus).
			Sends(http.StatusOK, responses.MediumNode{}).
			Refuses(http.StatusForbidden, "the viewer may not change it").
			Refuses(http.StatusNotFound, say("there is no such collection"))

		g.PATCH("/:id/reply-access", h.EditReplyAccess, r.authorize).
			Summary("Change who may reply").
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&requests.MediumEditReplyAccessRequest{}).
			Sends(http.StatusOK, responses.MediumNode{}).
			Sends(http.StatusBadRequest, responses.Refusal{},
				"`reply_access_invalid`, or not well formed").
			Refuses(http.StatusForbidden, "the viewer may not change it").
			Refuses(http.StatusNotFound, say("there is no such collection"))

		g.PATCH("/:id/quote-policy", h.EditQuotePolicy, r.authorize).
			Summary("Change who may quote it").
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&requests.MediumEditQuotePolicyRequest{}).
			Sends(http.StatusOK, responses.MediumNode{}).
			Sends(http.StatusBadRequest, responses.Refusal{},
				"`quote_policy_invalid`, or not well formed").
			Refuses(http.StatusForbidden, "the viewer may not change it").
			Refuses(http.StatusNotFound, say("there is no such collection"))

		g.PATCH("/:id/warning", h.EditWarning, r.authorize).
			Summary("Give it a content warning, or take it off").
			Describe("As for any post: its kind, and for `other` its words. An empty `warning` "+
				"takes it off.").
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&requests.MediumEditWarningRequest{}).
			Sends(http.StatusOK, responses.MediumNode{}).
			Sends(http.StatusBadRequest, responses.Refusal{}, "`warning_invalid`, or not well formed").
			Refuses(http.StatusForbidden, "the viewer may not change it").
			Sends(http.StatusForbidden, responses.Refusal{},
				"`warning_not_allowed`: a moderator gave it").
			Refuses(http.StatusNotFound, say("there is no such collection"))

		// --- Pins ---
		// pin describes pinning a collection and taking the pin off, which
		// differ only in their summary.
		pin := func(what string) func(*apidoc.Route) {
			return func(route *apidoc.Route) {
				route.
					Summary(what).
					Describe(say("A profile has one pinned post, which a collection can be: pinning ")+
						say("another moves it (permissions.md). Answers with the collection.")).
					Viewer(apidoc.SignedIn).
					Scope(write).
					Takes(media.Read).
					Sends(http.StatusOK, responses.MediumNode{}).
					Refuses(http.StatusForbidden, "the viewer may not pin it").
					Refuses(http.StatusNotFound, say("there is no such collection"))
			}
		}

		g.PUT("/:id/pin", h.Pin, r.authorize).
			With(pin("Pin it to the profile it is on"))

		g.DELETE("/:id/pin", h.Unpin, r.authorize).
			With(pin("Take its pin off"))
	}
}
