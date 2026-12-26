package main

import (
	"net/http"
	"strings"

	"curation/cmd/api/handlers"
	"curation/constants"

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

	// Each kind of collection at its own path, in a section of its own,
	// served by the same handlers, each given its kind (decision 23).
	doc.Section("collections", "Collections",
		"Posts of any kind, gathered and put in the order their editors choose.", apidoc.Fediverse, apidoc.Bluesky).
		Section("timelines", "Timelines",
			"Posts of any kind, each with a date as precise as it is known (a year, a month, a day, "+
				"or a day and a time) and a caption, read in the order of their dates, oldest "+
				"first unless the timeline says `newest_first`. The same routes as a collection's, "+
				"at `/timelines`; putting a post in takes its date and caption, and changes them for "+
				"one in it already.", apidoc.Fediverse)
	r.kindRoutes(r.handler.Collection, constants.Collection, write, media, nil)(api.Group("collections").In("collections"))
	r.kindRoutes(r.handler.Timeline, constants.Timeline, write, media, strings.NewReplacer(
		"a collection", "a timeline", "Collections", "Timelines", "collections", "timelines",
		"Collection", "Timeline", "collection", "timeline"),
	)(api.Group("timelines").In("timelines"))

	return doc
}

// kindRoutes registers the routes of one kind of collection, described in
// its own words: words turns "collection" into "timeline". A collection's
// are described as they are written, with words nil.
func (r *Routes) kindRoutes(h *handlers.CollectionHandler, kind constants.Kind, write string, media *requests.MediumRequest,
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
			Describe(say("Those the viewer may see, without their posts. A draft is in none of them: "+
				"`drafts=1` lists the viewer's own drafts here instead.")).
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
			Refuses(http.StatusNotFound, "there is no such collection")

		add := g.POST("/:owner_id/", h.Add, r.authorize).
			Summary(say("Make a collection")).
			Describe(say("Empty, with a title and, if it says, what it gathers: posts are put in it "+
				"afterwards, one at a time. Its cover is put up as any post's is "+
				"(`POST /covers/{id}/`). With `draft`, it is seen by whoever made it alone, and "+
				"nobody is told of it and nothing of it is sent to other servers until it is "+
				"published (`POST /collections/{id}/publish`).")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(handlers.NewCollectionAddRequest()).
			Sends(http.StatusCreated, responses.MediumNode{}).
			Refuses(http.StatusForbidden, "the viewer may not make one here").
			Refuses(http.StatusNotFound, "there is no such profile")
		if kind.Dated {
			add.
				Describe("Empty, with a title and, if it says, what it gathers: posts are put in it "+
					"afterwards, one at a time; or, with `generate`, it gathers as it is made the posts "+
					"a custom feed's definition finds between a start and an end, as the viewer may see "+
					"them, each at the minute it was posted, and is a draft. It is a recorded timeline: with `days`, "+
					"it is gathered again while it records, for those days or until its end; without, it "+
					"is made stopped, for Record (`POST /timelines/{id}/recording`). The definition is a feed's, "+
					"under the same rules and limits (feeds.md). Its cover is put up as any post's is "+
					"(`POST /covers/{id}/`). With `draft`, it is seen by whoever made it alone, and "+
					"nobody is told of it and nothing of it is sent to other servers until it is "+
					"published (`POST /timelines/{id}/publish`).").
				Refuses(http.StatusTooManyRequests, "the viewer gathered 60 times in the last hour").
				Sends(http.StatusUnprocessableEntity, responses.Refusal{}, refusedGenerate)

			g.POST("/generate/preview", h.PreviewGenerate, r.authorize).
				Summary("How many posts a timeline would gather").
				Describe("What `generate` would gather into a new timeline, counted up to 100, as the "+
					"viewer may see them: past 100, `too_many`, for the terms or the times to be "+
					"narrowed. Counted against the same limit as a timeline made with them.").
				Viewer(apidoc.SignedIn).
				Takes(&handlers.GeneratePreviewRequest{}).
				Sends(http.StatusOK, handlers.GeneratePreviewResponse{}).
				Refuses(http.StatusTooManyRequests, "the viewer gathered 60 times in the last hour").
				Sends(http.StatusUnprocessableEntity, responses.Refusal{}, refusedGenerate)

			g.GET("/recording", h.ReadRecordingLimits, r.setViewer).
				Summary("What a recording may be").
				Describe("How often a recorded timeline, one made with `generate`, is gathered again "+
					"while it records, `hourly`, `daily` or both, hourly where it may; and how many days each "+
					"Record runs at most, as this server allows (`CURATION_RECORDING_EVERY`, "+
					"`CURATION_RECORDING_DAYS`). `every` empty: nothing is recorded here.").
				Viewer(apidoc.Anyone).
				Sends(http.StatusOK, handlers.RecordingLimits{})

			g.GET("/recordings", h.RunningRecordings, r.authorize).
				Summary("Which timelines record").
				Describe("Of the timelines named, by commas in `ids`, at most 50, those recording now, "+
					"with their run's start and end, for whoever may change them: one question for a "+
					"page of a list, for its clocks. Others, and those stopped, are left out.").
				Viewer(apidoc.SignedIn).
				Takes(&handlers.RunningRequest{}).
				Sends(http.StatusOK, handlers.RunningResponse{}).
				Refuses(http.StatusBadRequest, "`ids` missing, not numbers, or more than 50")

			g.GET("/:id/recording", h.ReadRecording, r.authorize).
				Summary("A timeline's recording").
				Describe("Its window, its days, whether it is recording, and its run's start, end and "+
					"next gathering, for whoever may change the timeline.").
				Viewer(apidoc.SignedIn).
				Takes(&handlers.RecordingRequest{}).
				Sends(http.StatusOK, handlers.RecordingResponse{}).
				Refuses(http.StatusNotFound, "no such timeline, not a recorded one, or not the viewer's to change")

			g.POST("/:id/recording", h.StartRecording, r.authorize).
				Summary("Record").
				Describe("Runs it for its days from now, or until its end if that comes first: its whole "+
					"window is gathered at once, what was posted while it was stopped too, then again "+
					"at its times. With `generate`, any timeline the viewer may change, a draft or "+
					"published, made by hand too, records those terms instead, as when a timeline is "+
					"made with them: for `days` from now, or, without, its window gathered once. What "+
					"is in it stays; what was taken out stays out; `publish_when_done` is a draft's "+
					"alone. Counted against the same limit as a timeline made with terms.").
				Viewer(apidoc.SignedIn).
				Scope(write).
				Takes(&handlers.StartRecordingRequest{}).
				Sends(http.StatusOK, handlers.RecordingResponse{}).
				Refuses(http.StatusNotFound, "no such timeline, not a recorded one and no `generate`, or not the viewer's to change").
				Refuses(http.StatusTooManyRequests, "the viewer gathered 60 times in the last hour").
				Sends(http.StatusUnprocessableEntity, responses.Refusal{}, "`every_invalid`: this server records nothing; "+
					"with `generate`, "+refusedGenerate)

			g.DELETE("/:id/recording", h.StopRecording, r.authorize).
				Summary("Stop").
				Describe("Nothing more is gathered until Record; what it gathered stays in it.").
				Viewer(apidoc.SignedIn).
				Scope(write).
				Takes(&handlers.RecordingRequest{}).
				SendsNothing(http.StatusNoContent, "it is stopped").
				Refuses(http.StatusNotFound, "no such timeline, not a recorded one, or not the viewer's to change")
		}

		g.POST("/:id/publish", h.Publish, r.authorize).
			Summary(say("Publish a draft collection")).
			Describe(say("From now, seen by whoever its audience says, and dated now. Its profile's "+
				"followers' servers are sent it when it is public, and the authors of the posts in "+
				"it are told of it once. Whoever made it alone may. `access` sets its audience; "+
				"left out, the one it was made with.")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&requests.MediumPublishRequest{}).
			Sends(http.StatusOK, responses.MediumNode{}).
			Refuses(http.StatusForbidden, "the viewer may not publish it").
			Refuses(http.StatusNotFound, "no such draft of theirs").
			Refuses(http.StatusConflict, "it is published already")

		g.PATCH("/:id", h.Edit, r.authorize).
			Summary(say("Change a collection's title and description")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&handlers.CollectionEditRequest{}).
			Sends(http.StatusOK, responses.MediumNode{}).
			Refuses(http.StatusForbidden, "the viewer may not change it").
			Refuses(http.StatusNotFound, "there is no such collection")

		g.DELETE("/:id", h.Delete, r.authorize).
			Summary(say("Delete a collection")).
			Describe(say("The posts in it are left alone.")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(media.Delete).
			SendsNothing(http.StatusOK, "it is gone").
			Refuses(http.StatusForbidden, "the viewer may not delete it").
			Refuses(http.StatusNotFound, "there is no such collection")

		// --- What is in it ---
		// Each post in a collection cites it: the post lists it under Cited by.
		g.GET("/:id/items", h.Items, r.setViewer).
			Summary(say("The posts in a collection")).
			Describe(say("In its order, each only to somebody who could see it anyway: a public "+
				"collection holding a followers-only post shows that post to followers alone. The "+
				"total is of the ones the viewer can see.")).
			Viewer(apidoc.Anyone).
			Takes(&handlers.ItemsRequest{}).
			Sends(http.StatusOK, responses.List[*responses.MediumNodeItem]{}).
			Refuses(http.StatusForbidden, "the viewer may not see it").
			Refuses(http.StatusNotFound, "there is no such collection")

		// --- Pinned to the top of a profile's Collections tab ---
		g.GET("/:owner_id/pins", h.Pins, r.setViewer).
			Summary(say("A profile's pinned collections")).
			Describe(say("In the order it chose, of the ones the viewer may see: the web app puts them "+
				"first in the Collections tab. Apart from the profile's one pinned post.")).
			Viewer(apidoc.Anyone).
			Takes(&handlers.PinsRequest{}).
			Sends(http.StatusOK, responses.Unpaged[*responses.MediumNodeItem]{})

		g.PUT("/:owner_id/pins", h.EditPins, r.authorize).
			Summary(say("Pin a profile's collections, in order")).
			Describe(say("The whole list, which pins, unpins and orders them: up to six of the "+
				"profile's own g. For whoever runs the profile. Answers with the list.")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&handlers.PinsEditRequest{}).
			Sends(http.StatusOK, responses.Unpaged[*responses.MediumNodeItem]{}).
			Refuses(http.StatusForbidden, "the viewer does not run the profile").
			Sends(http.StatusUnprocessableEntity, responses.Refusal{},
				"`too_many_pins`: more than six; `pin_not_allowed`: one is not a collection of the profile's")

		g.GET("/for/:post_id", h.Holders, r.authorize).
			Summary(say("Which of a profile's collections hold a post")).
			Describe(say("The ids of the ones the viewer may see, of the viewer's own unless "+
				"`owner_id` names another profile: what Add to collection ticks.")).
			Viewer(apidoc.SignedIn).
			Takes(&handlers.HoldersRequest{}).
			Sends(http.StatusOK, handlers.HoldersResponse{})

		g.GET("/suggested/:post_id", h.Suggested, r.authorize).
			Summary(say("Which of a profile's collections suit a post")).
			Describe(say("The ids of at most three, the best first: those holding posts with its "+
				"hashtags, then those holding its author's posts, the viewer's latest first among "+
				"equals; none holding it already. Of the ones the viewer may see, of the viewer's "+
				"own unless `owner_id` names another profile: what Add to collection marks "+
				"Suggested. Worked out from the profile's collections and the post alone.")).
			Viewer(apidoc.SignedIn).
			Takes(&handlers.HoldersRequest{}).
			Sends(http.StatusOK, handlers.HoldersResponse{})

		// A timeline's post goes in at its date, which it carries with its
		// caption: sent, or the post's own.
		put := g.PUT("/:id/items/:post_id", h.PutItem, r.authorize).
			Summary(say("Put a post in a collection"))
		if kind.Dated {
			put.
				Describe("At its date: the one sent, as precise as `precision` says, or else the " +
					"post's own, to the minute; with its caption, if one is sent. Any post the viewer " +
					"can see, of any kind, but a reply, a collection or a timeline. For whoever may " +
					"change the timeline; a follower of the profile it is on, where its setting is " +
					"`approve`, asks, and the post waits for approval with its date and caption (202). " +
					"Sent again for a post in it, by whoever may change the timeline, its date or its " +
					"caption change, and it moves to its new date.").
				Takes(&handlers.PutItemRequest{})
		} else {
			put.
				Describe("At the end. Any post the viewer can see, of any kind, but a reply or a " +
					"collection; one in it already stays where it is. For whoever may change the " +
					"collection; a follower of the profile it is on, where its setting is `approve`, " +
					"asks, and the post waits for approval (202).").
				Takes(&handlers.ItemRequest{})
		}
		put.
			Viewer(apidoc.SignedIn).
			Scope(write).
			SendsNothing(http.StatusOK, say("it is in the collection")).
			Sends(http.StatusAccepted, handlers.WaitingResponse{}, "it waits for approval").
			Refuses(http.StatusForbidden, say("the viewer may not put posts in the collection")).
			Refuses(http.StatusNotFound, say("there is no such collection or post that the viewer may see")).
			Refuses(http.StatusTooManyRequests, "the viewer put in 200 posts in the last hour").
			Sends(http.StatusUnprocessableEntity, responses.Refusal{}, say(refusedItem(kind.Dated)))

		g.DELETE("/:id/items/:post_id", h.DeleteItem, r.authorize).
			Summary(say("Take a post out of a collection")).
			Describe(say("For whoever may change the collection, for whoever put the post in, and "+
				"for the post's author, who may always take their post out.")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&handlers.ItemRequest{}).
			SendsNothing(http.StatusOK, "it is out").
			Refuses(http.StatusForbidden, "the viewer may not take it out").
			Refuses(http.StatusNotFound, "there is no such collection, or the post is not in it")

		// Posts waiting for approval (decision 60).
		g.GET("/:id/requests", h.Requests, r.authorize).
			Summary(say("The posts waiting to go in a collection")).
			Describe(say("Every one, the newest asked first, to whoever may change the collection; "+
				"their own, to anybody else. Each carries who asked (`added_by`) and, in a "+
				"timeline, the date and caption asked for. At most 100.")).
			Viewer(apidoc.SignedIn).
			Takes(&handlers.RequestsRequest{}).
			Sends(http.StatusOK, responses.List[*responses.MediumNodeItem]{}).
			Refuses(http.StatusNotFound, "there is no such collection that the viewer may see")

		g.POST("/:id/requests/:post_id/approve", h.ApproveRequest, r.authorize).
			Summary(say("Approve a post waiting to go in a collection")).
			Describe(say("By whoever may change the collection. It goes in as if whoever asked put "+
				"it in, at the end, or in a timeline at the date asked for, and its author is told.")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&handlers.ItemRequest{}).
			SendsNothing(http.StatusOK, "it is in the collection").
			Refuses(http.StatusForbidden, "the viewer may not change the collection").
			Refuses(http.StatusNotFound, "nothing waits for that post").
			Sends(http.StatusUnprocessableEntity, responses.Refusal{}, "`collection_full`: it holds 100 posts")

		g.DELETE("/:id/requests/:post_id", h.DeleteRequest, r.authorize).
			Summary(say("Decline or withdraw a post waiting to go in a collection")).
			Describe(say("Declined by whoever may change the collection, or withdrawn by whoever asked.")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&handlers.ItemRequest{}).
			SendsNothing(http.StatusNoContent, "it waits no more").
			Refuses(http.StatusNotFound, "nothing waits for that post that the viewer may take away")

		g.PATCH("/:id/items", h.EditOrder, r.authorize).
			Summary(say("Put a collection's posts in a new order")).
			Describe(say("Every post it holds, each once, in the order they are to be in.")).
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
		g.PATCH("/:id/access", h.EditAccess, r.authorize).
			Summary(say("Change who may see it")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(media.EditAccess).
			Sends(http.StatusOK, responses.MediumNode{}).
			Refuses(http.StatusForbidden,
				"the viewer may not change it, or it may not be shown to them").
			Refuses(http.StatusNotFound, "there is no such collection")

		g.PATCH("/:id/comment-status", h.EditCommentStatus, r.authorize).
			Summary(say("Open or close replies")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(media.EditCommentStatus).
			Sends(http.StatusOK, responses.MediumNode{}).
			Refuses(http.StatusForbidden, "the viewer may not change it").
			Refuses(http.StatusNotFound, "there is no such collection")

		g.PATCH("/:id/reply-access", h.EditReplyAccess, r.authorize).
			Summary(say("Change who may reply")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&requests.MediumEditReplyAccessRequest{}).
			Sends(http.StatusOK, responses.MediumNode{}).
			Sends(http.StatusBadRequest, responses.Refusal{},
				"`reply_access_invalid`, or not well formed").
			Refuses(http.StatusForbidden, "the viewer may not change it").
			Refuses(http.StatusNotFound, "there is no such collection")

		g.PATCH("/:id/quote-policy", h.EditQuotePolicy, r.authorize).
			Summary(say("Change who may quote it")).
			Viewer(apidoc.SignedIn).
			Scope(write).
			Takes(&requests.MediumEditQuotePolicyRequest{}).
			Sends(http.StatusOK, responses.MediumNode{}).
			Sends(http.StatusBadRequest, responses.Refusal{},
				"`quote_policy_invalid`, or not well formed").
			Refuses(http.StatusForbidden, "the viewer may not change it").
			Refuses(http.StatusNotFound, "there is no such collection")

		g.PATCH("/:id/warning", h.EditWarning, r.authorize).
			Summary(say("Give it a content warning, or take it off")).
			Describe(say("As for any post: its kind, and for `other` its words. An empty `warning` "+
				"takes it off.")).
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
					Summary(say(what)).
					Describe(say("A profile has one pinned post, which a collection can be: pinning "+
						"another moves it (permissions.md). Answers with the collection.")).
					Viewer(apidoc.SignedIn).
					Scope(write).
					Takes(media.Read).
					Sends(http.StatusOK, responses.MediumNode{}).
					Refuses(http.StatusForbidden, "the viewer may not pin it").
					Refuses(http.StatusNotFound, "there is no such collection")
			}
		}

		g.PUT("/:id/pin", h.Pin, r.authorize).
			With(pin("Pin it to the profile it is on"))

		g.DELETE("/:id/pin", h.Unpin, r.authorize).
			With(pin("Take its pin off"))
	}
}

// refusedGenerate says why a timeline is not generated.
const refusedGenerate = "`times_invalid`: not RFC 3339, an end before the start, or a start still to come; " +
	"`too_many_posts`: more than 100 posts; `near_live`: an area around wherever the reader is; " +
	"`every_invalid`: a way of recording this server does not allow; " +
	"`recording_too_long`: more days than the server lets a recording run; " +
	"or any of a custom feed's reasons (feeds.md), as `too_broad`"

// refusedItem says why a post is refused: in a timeline, its date too.
func refusedItem(dated bool) string {
	refused := "`item_not_allowed`: a reply or a collection; `collection_full`: it holds 100 posts; " +
		"`requests_full`: 100 wait for approval already"
	if dated {
		refused += "; `date_invalid`: a date not of its precision, or a caption longer than 500 letters"
	}
	return refused
}
