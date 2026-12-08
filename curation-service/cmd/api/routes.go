package main

import (
	"net/http"

	"curation/cmd/api/handlers"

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
// the descriptions: docs/api/curation-service.json is made of them.
func (r *Routes) Init(e *echo.Echo) *apidoc.Service {
	doc := apidoc.NewService("curation-service", "Collections",
		"Posts gathered and put in order by somebody: each a post of its own, with a title, a "+
			"description and a cover, holding up to 100 posts of any kind (collections.md).")
	api := doc.On(e)

	// write is the scope every route that changes a collection asks for.
	write := libs_constants.OAuthScopeMediaWrite

	// media holds what each route takes, shared by every kind of post.
	media := requests.NewMediumRequest()

	// --- Collections ---
	// The reads are public: no token is needed, and when one is sent the
	// caller is known (r.setViewer), so that what is answered is what the
	// viewer may see. Everything else needs a token (r.authorize).
	collections := api.Group("collections")

	collections.GET("/:owner_id/", r.handler.Collection.Browse, r.setViewer).
		Summary("A profile's collections").
		Describe("Those the viewer may see, without their posts. A draft is in none of them: "+
			"`drafts=1` lists the viewer's own drafts here instead.").
		Viewer(apidoc.Anyone).
		Takes(media.Browse).
		Sends(http.StatusOK, responses.List[*responses.MediumNodeItem]{})

	collections.GET("/:id", r.handler.Collection.Read, r.setViewer).
		Summary("One collection").
		Describe("Without its posts, which are read with `GET /collections/{id}/items`.").
		Viewer(apidoc.Anyone).
		Takes(media.Read).
		Sends(http.StatusOK, responses.MediumNode{}).
		Refuses(http.StatusForbidden, "the viewer may not see it").
		Refuses(http.StatusNotFound, "there is no such collection")

	collections.POST("/:owner_id/", r.handler.Collection.Add, r.authorize).
		Summary("Make a collection").
		Describe("Empty, with a title and, if it says, what it gathers: posts are put in it "+
			"afterwards, one at a time. Its cover is put up as any post's is "+
			"(`POST /covers/{id}/`). With `draft`, it is seen by whoever made it alone, and "+
			"nobody is told of it and nothing of it is sent to other servers until it is "+
			"published (`POST /collections/{id}/publish`).").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(handlers.NewCollectionAddRequest()).
		Sends(http.StatusCreated, responses.MediumNode{}).
		Refuses(http.StatusForbidden, "the viewer may not make one here").
		Refuses(http.StatusNotFound, "there is no such profile")

	collections.POST("/:id/publish", r.handler.Collection.Publish, r.authorize).
		Summary("Publish a draft collection").
		Describe("From now, seen by whoever its audience says, and dated now. Its profile's "+
			"followers' servers are sent it when it is public, and the authors of the posts in "+
			"it are told of it once. Whoever made it alone may. `access` sets its audience; "+
			"left out, the one it was made with.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&requests.MediumPublishRequest{}).
		Sends(http.StatusOK, responses.MediumNode{}).
		Refuses(http.StatusForbidden, "the viewer may not publish it").
		Refuses(http.StatusNotFound, "no such draft of theirs").
		Refuses(http.StatusConflict, "it is published already")

	collections.PATCH("/:id", r.handler.Collection.Edit, r.authorize).
		Summary("Change a collection's title and description").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.CollectionEditRequest{}).
		Sends(http.StatusOK, responses.MediumNode{}).
		Refuses(http.StatusForbidden, "the viewer may not change it").
		Refuses(http.StatusNotFound, "there is no such collection")

	collections.DELETE("/:id", r.handler.Collection.Delete, r.authorize).
		Summary("Delete a collection").
		Describe("The posts in it are left alone.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(media.Delete).
		SendsNothing(http.StatusOK, "it is gone").
		Refuses(http.StatusForbidden, "the viewer may not delete it").
		Refuses(http.StatusNotFound, "there is no such collection")

	// --- What is in it ---
	// Each post in a collection cites it: the post lists it under Cited by.
	collections.GET("/:id/items", r.handler.Collection.Items, r.setViewer).
		Summary("The posts in a collection").
		Describe("In its order, each only to somebody who could see it anyway: a public "+
			"collection holding a followers-only post shows that post to followers alone. The "+
			"total is of the ones the viewer can see.").
		Viewer(apidoc.Anyone).
		Takes(&handlers.ItemsRequest{}).
		Sends(http.StatusOK, responses.List[*responses.MediumNodeItem]{}).
		Refuses(http.StatusForbidden, "the viewer may not see it").
		Refuses(http.StatusNotFound, "there is no such collection")

	// --- Pinned to the top of a profile's Collections tab ---
	collections.GET("/:owner_id/pins", r.handler.Collection.Pins, r.setViewer).
		Summary("A profile's pinned collections").
		Describe("In the order it chose, of the ones the viewer may see: the web app puts them "+
			"first in the Collections tab. Apart from the profile's one pinned post.").
		Viewer(apidoc.Anyone).
		Takes(&handlers.PinsRequest{}).
		Sends(http.StatusOK, responses.Unpaged[*responses.MediumNodeItem]{})

	collections.PUT("/:owner_id/pins", r.handler.Collection.EditPins, r.authorize).
		Summary("Pin a profile's collections, in order").
		Describe("The whole list, which pins, unpins and orders them: up to six of the "+
			"profile's own collections. For whoever runs the profile. Answers with the list.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.PinsEditRequest{}).
		Sends(http.StatusOK, responses.Unpaged[*responses.MediumNodeItem]{}).
		Refuses(http.StatusForbidden, "the viewer does not run the profile").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{},
			"`too_many_pins`: more than six; `pin_not_allowed`: one is not a collection of the profile's")

	collections.GET("/for/:post_id", r.handler.Collection.Holders, r.authorize).
		Summary("Which of a profile's collections hold a post").
		Describe("The ids of the ones the viewer may see, of the viewer's own unless "+
			"`owner_id` names another profile: what Add to collection ticks.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.HoldersRequest{}).
		Sends(http.StatusOK, handlers.HoldersResponse{})

	collections.GET("/suggested/:post_id", r.handler.Collection.Suggested, r.authorize).
		Summary("Which of a profile's collections suit a post").
		Describe("The ids of at most three, the best first: those holding posts with its "+
			"hashtags, then those holding its author's posts, the viewer's latest first among "+
			"equals; none holding it already. Of the ones the viewer may see, of the viewer's "+
			"own unless `owner_id` names another profile: what Add to collection marks "+
			"Suggested. Worked out from the profile's collections and the post alone.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.HoldersRequest{}).
		Sends(http.StatusOK, handlers.HoldersResponse{})

	collections.PUT("/:id/items/:post_id", r.handler.Collection.PutItem, r.authorize).
		Summary("Put a post in a collection").
		Describe("At the end. Any post the viewer can see, of any kind, but a reply or a "+
			"collection; one in it already stays where it is. For whoever may change the "+
			"collection, and on a group whoever the group lets post collections there.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ItemRequest{}).
		SendsNothing(http.StatusOK, "it is in the collection").
		Refuses(http.StatusForbidden, "the viewer may not put posts in the collection").
		Refuses(http.StatusNotFound, "there is no such collection or post that the viewer may see").
		Refuses(http.StatusTooManyRequests, "the viewer put in 200 posts in the last hour").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{},
			"`item_not_allowed`: a reply or a collection; `collection_full`: it holds 100 posts")

	collections.DELETE("/:id/items/:post_id", r.handler.Collection.DeleteItem, r.authorize).
		Summary("Take a post out of a collection").
		Describe("For whoever may change the collection, and for the post's author, who may "+
			"always take their post out.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.ItemRequest{}).
		SendsNothing(http.StatusOK, "it is out").
		Refuses(http.StatusForbidden, "the viewer may not take it out").
		Refuses(http.StatusNotFound, "there is no such collection, or the post is not in it")

	collections.PATCH("/:id/items", r.handler.Collection.EditOrder, r.authorize).
		Summary("Put a collection's posts in a new order").
		Describe("Every post it holds, each once, in the order they are to be in.").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&handlers.OrderRequest{}).
		SendsNothing(http.StatusOK, "they are in the new order").
		Refuses(http.StatusForbidden, "the viewer may not change it").
		Refuses(http.StatusNotFound, "there is no such collection").
		Sends(http.StatusUnprocessableEntity, responses.Refusal{},
			"`order_mismatch`: it does not name each post the collection holds, once")

	// --- Settings ---
	// What may be changed of a collection besides its words, as of any
	// post. Every route needs a token (r.authorize).
	collections.PATCH("/:id/access", r.handler.Collection.EditAccess, r.authorize).
		Summary("Change who may see it").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(media.EditAccess).
		Sends(http.StatusOK, responses.MediumNode{}).
		Refuses(http.StatusForbidden,
			"the viewer may not change it, or it may not be shown to them").
		Refuses(http.StatusNotFound, "there is no such collection")

	collections.PATCH("/:id/comment-status", r.handler.Collection.EditCommentStatus, r.authorize).
		Summary("Open or close replies").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(media.EditCommentStatus).
		Sends(http.StatusOK, responses.MediumNode{}).
		Refuses(http.StatusForbidden, "the viewer may not change it").
		Refuses(http.StatusNotFound, "there is no such collection")

	collections.PATCH("/:id/reply-access", r.handler.Collection.EditReplyAccess, r.authorize).
		Summary("Change who may reply").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&requests.MediumEditReplyAccessRequest{}).
		Sends(http.StatusOK, responses.MediumNode{}).
		Sends(http.StatusBadRequest, responses.Refusal{},
			"`reply_access_invalid`, or not well formed").
		Refuses(http.StatusForbidden, "the viewer may not change it").
		Refuses(http.StatusNotFound, "there is no such collection")

	collections.PATCH("/:id/quote-policy", r.handler.Collection.EditQuotePolicy, r.authorize).
		Summary("Change who may quote it").
		Viewer(apidoc.SignedIn).
		Scope(write).
		Takes(&requests.MediumEditQuotePolicyRequest{}).
		Sends(http.StatusOK, responses.MediumNode{}).
		Sends(http.StatusBadRequest, responses.Refusal{},
			"`quote_policy_invalid`, or not well formed").
		Refuses(http.StatusForbidden, "the viewer may not change it").
		Refuses(http.StatusNotFound, "there is no such collection")

	collections.PATCH("/:id/warning", r.handler.Collection.EditWarning, r.authorize).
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
		Refuses(http.StatusNotFound, "there is no such collection")

	// --- Pins ---
	// pin describes pinning a collection and taking the pin off, which
	// differ only in their summary.
	pin := func(what string) func(*apidoc.Route) {
		return func(route *apidoc.Route) {
			route.
				Summary(what).
				Describe("A profile has one pinned post, which a collection can be: pinning "+
					"another moves it (permissions.md). Answers with the collection.").
				Viewer(apidoc.SignedIn).
				Scope(write).
				Takes(media.Read).
				Sends(http.StatusOK, responses.MediumNode{}).
				Refuses(http.StatusForbidden, "the viewer may not pin it").
				Refuses(http.StatusNotFound, "there is no such collection")
		}
	}

	collections.PUT("/:id/pin", r.handler.Collection.Pin, r.authorize).
		With(pin("Pin it to the profile it is on"))

	collections.DELETE("/:id/pin", r.handler.Collection.Unpin, r.authorize).
		With(pin("Take its pin off"))

	return doc
}
