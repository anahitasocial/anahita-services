package main

import (
	"net/http"

	"atproto/cmd/api/handlers"

	"anahita-libs/apidoc"
	"anahita-libs/responses"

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
// the descriptions: docs/api/atproto-service.json is made of them.
func (r *Routes) Init(e *echo.Echo) *apidoc.Service {
	doc := apidoc.NewService("atproto-service", "Bluesky",
		"Finding and following people on Bluesky, and a person's own Bluesky account connected, "+
			"which what they do here is written as. Optional: an installation may not run it "+
			"(federation.md, Bluesky).").Federates(apidoc.Bluesky)
	api := doc.On(e)

	// --- Bluesky ---
	// Every route needs a token (r.authorize): each is something the
	// viewer does, or their own account. This first part is finding
	// somebody on Bluesky, and a post's pictures copied here again after
	// they were removed for its age.
	atproto := api.Group("atproto", r.authorize)

	// off is the refusal of every route that writes to Bluesky, when the
	// installation has that turned off.
	off := "`bluesky_writing_off`: this installation does not write to Bluesky"

	atproto.GET("/lookup", r.handler.Lookup).
		Summary("Find somebody on Bluesky").
		Describe("They are kept here, so that they can be followed as anybody is. Thirty lookups "+
			"in ten minutes.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.LookupRequest{}).
		Sends(http.StatusOK, handlers.RemotePerson{}).
		Sends(http.StatusBadRequest, responses.Refusal{},
			"`lookup_unreadable`: not something that names an account").
		Sends(http.StatusNotFound, responses.Refusal{}, "`lookup_not_found`, there is nobody by "+
			"that name; `lookup_is_here`, it is somebody of this installation; `lookup_refused`, "+
			"Bluesky or their name is refused here").
		Sends(http.StatusTooManyRequests, responses.Refusal{}, "`too_many_lookups`").
		Sends(http.StatusBadGateway, responses.Refusal{},
			"`lookup_failed`: Bluesky could not be asked")

	atproto.POST("/people/:id/refresh", r.handler.RefreshPerson).
		Summary("Read the latest posts of somebody on Bluesky").
		Describe("For somebody nobody here follows: their three latest posts, their own, no "+
			"reply and no repost, read from Bluesky's public reader and kept; not for somebody "+
			"who asks not to be shown to people who are not signed in. Asked by the web app when "+
			"their profile is opened. Once a day for a profile, and thirty times in ten minutes "+
			"for one person. Waits five seconds at most: `kept` is how many posts were kept, and "+
			"`done` is false when the reading goes on. A failure there leaves what was kept, and "+
			"says nothing.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.PersonRequest{}).
		Sends(http.StatusOK, handlers.PersonRefreshed{}).
		Sends(http.StatusNotFound, responses.Refusal{}, "`profile_not_kept`: nobody from "+
			"Bluesky is kept under that id")

	atproto.POST("/threads/:id/refresh", r.handler.RefreshThread).
		Summary("Read a thread's replies from Bluesky").
		Describe("For a post from Bluesky, or a reply in its thread: everybody's replies, ten "+
			"levels deep, read from Bluesky's public reader and kept, with whoever wrote them; "+
			"not those of somebody who asks not to be shown to people who are not signed in. "+
			"Asked by the web app when such a thread is opened. Once every fifteen minutes for a "+
			"thread, and thirty times in ten minutes for one person; at most 200 replies. Waits "+
			"ten seconds at most: `kept` is how many replies were kept that were not here, and "+
			"`done` is false when the reading goes on. A failure there leaves what was kept, and "+
			"says nothing.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.ThreadRequest{}).
		Sends(http.StatusOK, handlers.ThreadRefreshed{}).
		Sends(http.StatusNotFound, responses.Refusal{}, "`thread_not_kept`: there is no post "+
			"from Bluesky the viewer may see under that id")

	atproto.POST("/posts/:id/pictures", r.handler.RestorePictures).
		Summary("Copy a post's pictures here again").
		Describe("The pictures of a post from Bluesky that has been left alone a while are "+
			"removed from storage, and the post says so (`media_removed`). Asked here, they are "+
			"read again from Bluesky and copied as they were. For anybody signed in who may see "+
			"the post.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.PostPicturesRequest{}).
		Sends(http.StatusOK, responses.PicturesRestored{}).
		Sends(http.StatusNotFound, responses.Refusal{}, "`media_not_removed`: there is no such "+
			"post the viewer may see, or its pictures are here").
		Sends(http.StatusGone, responses.Refusal{},
			"`media_gone`: they are not on Bluesky any more").
		Sends(http.StatusTooManyRequests, responses.Refusal{}, "`too_many_requests`").
		Sends(http.StatusBadGateway, responses.Refusal{},
			"`media_failed`: Bluesky could not be asked")

	// --- The viewer's Bluesky account ---
	// A person's own Bluesky account, connected or not; or, with
	// profile_id, a channel's the viewer looks after (docs/channels.md).
	// Then following here whoever they follow on Bluesky already. Every
	// route needs a token (r.authorize), as above.

	// notYours is the refusal when profile_id names a channel the viewer
	// does not look after.
	notYours := "`bluesky_not_yours`: profile_id is not a channel the viewer is an administrator of"

	atproto.GET("/settings", r.handler.ReadSettings).
		Summary("The viewer's Bluesky account").
		Describe("Or a channel's, with `profile_id`, for one of its administrators.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.SettingsRequest{}).
		Sends(http.StatusOK, handlers.Settings{}).
		Sends(http.StatusForbidden, responses.Refusal{}, notYours).
		Sends(http.StatusNotFound, responses.Refusal{}, off+"; `bluesky_not_yours`, there is no "+
			"such channel")

	atproto.PUT("/settings", r.handler.EditSettings).
		Summary("Connect the viewer's Bluesky account").
		Describe("With an app password, which is exchanged for a token and not kept. Ten tries in "+
			"ten minutes. With `profile_id`, a channel's account, for one of its administrators: "+
			"its notes then go to Bluesky as that account, and what the account posts there "+
			"itself is not made a post of the channel.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.SettingsRequest{}).
		Takes(&handlers.ConnectRequest{}).
		Sends(http.StatusOK, handlers.Settings{}).
		Sends(http.StatusBadRequest, responses.Refusal{}, "`bluesky_unreadable`").
		Sends(http.StatusForbidden, responses.Refusal{},
			"`bluesky_denied`: the password is not taken").
		Sends(http.StatusNotFound, responses.Refusal{}, off+"; `bluesky_not_found`, there is no "+
			"such account; `lookup_refused`, Bluesky is refused here").
		Sends(http.StatusConflict, responses.Refusal{},
			"`bluesky_taken`: somebody else here connected that account").
		Sends(http.StatusTooManyRequests, responses.Refusal{}, "`too_many_tries`").
		Sends(http.StatusBadGateway, responses.Refusal{}, "`bluesky_failed`")

	atproto.DELETE("/settings", r.handler.DeleteSettings).
		Summary("Disconnect it").
		Describe("The token is forgotten. What was written stays on Bluesky. With `profile_id`, a "+
			"channel's.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.SettingsRequest{}).
		Sends(http.StatusOK, handlers.Settings{}).
		Sends(http.StatusNotFound, responses.Refusal{}, off)

	atproto.GET("/settings/import-follows", r.handler.ImportPreview).
		Summary("What following here whoever the viewer follows on Bluesky would do").
		Viewer(apidoc.SignedIn).
		Sends(http.StatusOK, handlers.ImportPreview{}).
		Sends(http.StatusNotFound, responses.Refusal{}, off).
		Sends(http.StatusConflict, responses.Refusal{}, "`bluesky_not_connected`").
		Sends(http.StatusBadGateway, responses.Refusal{}, "`bluesky_failed`")

	atproto.POST("/settings/import-follows", r.handler.ImportFollows).
		Summary("Follow here whoever the viewer follows on Bluesky").
		Describe("The ones followed most lately first, leaving out whoever is refused or blocked. "+
			"Answered at once and carried on with afterwards. Nothing is written to Bluesky. "+
			"Three times an hour.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.ImportRequest{}).
		Sends(http.StatusAccepted, handlers.ImportStarted{}).
		Sends(http.StatusNotFound, responses.Refusal{}, off).
		Sends(http.StatusConflict, responses.Refusal{}, "`bluesky_not_connected`; `import_running`, one is going already").
		Sends(http.StatusTooManyRequests, responses.Refusal{}, "`too_many_tries`").
		Sends(http.StatusBadGateway, responses.Refusal{}, "`bluesky_failed`")

	atproto.GET("/settings/import-progress", r.handler.ImportProgressOf).
		Summary("How far each import from Bluesky has got").
		Describe("The viewer's, or with `profile_id` a channel's they look after: `followers` and "+
			"`follows`, each null when none was asked for in the last day. A run that has not moved "+
			"for two minutes is `stopped`.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.SettingsRequest{}).
		Sends(http.StatusOK, handlers.ImportProgresses{}).
		Sends(http.StatusForbidden, responses.Refusal{}, notYours).
		Sends(http.StatusNotFound, responses.Refusal{}, off+"; `bluesky_not_yours`, there is no "+
			"such channel")

	atproto.GET("/settings/import-followers", r.handler.ImportFollowersPreview).
		Summary("How many follow the viewer's Bluesky account, before they are brought here").
		Describe("With `profile_id`, a channel's account the viewer looks after.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.SettingsRequest{}).
		Sends(http.StatusOK, handlers.FollowersPreview{}).
		Sends(http.StatusForbidden, responses.Refusal{}, notYours).
		Sends(http.StatusNotFound, responses.Refusal{}, off+"; `bluesky_not_yours`, there is no "+
			"such channel").
		Sends(http.StatusConflict, responses.Refusal{}, "`bluesky_not_connected`").
		Sends(http.StatusBadGateway, responses.Refusal{}, "`bluesky_failed`")

	atproto.POST("/settings/import-followers", r.handler.ImportFollowers).
		Summary("Make whoever follows the viewer's Bluesky account a follower here").
		Describe("With `profile_id`, a channel's account the viewer looks after. Each follow is the "+
			"follower's own record on Bluesky, and is checked there now and then. Leaves out whoever "+
			"is refused or blocked, and tells nobody of each follow. Answered at once and carried on "+
			"with afterwards. Nothing is written to Bluesky. Three times an hour.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.SettingsRequest{}).
		Sends(http.StatusAccepted, handlers.ImportStarted{}).
		Sends(http.StatusForbidden, responses.Refusal{}, notYours).
		Sends(http.StatusNotFound, responses.Refusal{}, off+"; `bluesky_not_yours`, there is no "+
			"such channel").
		Sends(http.StatusConflict, responses.Refusal{}, "`bluesky_not_connected`; `import_running`, one is going already").
		Sends(http.StatusTooManyRequests, responses.Refusal{}, "`too_many_tries`").
		Sends(http.StatusBadGateway, responses.Refusal{}, "`bluesky_failed`")

	return doc
}
