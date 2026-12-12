package main

import (
	"net/http"

	"socialgraph/cmd/api/handlers"
	"socialgraph/requests"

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
// the descriptions: docs/api/socialgraph-service.json is made of them.
func (r *Routes) Init(e *echo.Echo) *apidoc.Service {
	doc := apidoc.NewService("socialgraph-service", "Following, blocking and muting",
		"Who follows whom, asking to follow a profile that is not open to all, invitations to "+
			"follow a group or an event, blocks, and mutes (permissions.md).").Federates(apidoc.Fediverse, apidoc.Bluesky)
	api := doc.On(e)

	// sg holds what each route takes.
	sg := requests.NewSocialgraphRequest()

	// actors is what the routes that answer with a list of profiles send.
	actors := responses.List[*responses.ActorNodeItem]{}

	// The group carries no middleware: each route names its own.
	socialgraph := api.Group("socialgraph")

	// --- Followers ---
	// Who follows a profile and whom it follows are public: no token is
	// needed, and when one is sent the caller is known (r.setViewer), so
	// that the lists are what the viewer may see. They are not part of a
	// preview, though (an_mw.MembersInPreview): a visitor is shown the
	// counts on a profile, and has to sign in for the names. Following and
	// unfollowing, and mutual followers, need a token (r.authorize).
	socialgraph.GET("/:actor_id/followers/", r.handler.Follower.Browse,
		r.setViewer, an_mw.MembersInPreview()).
		Summary("Who follows a profile").
		Describe("Those the viewer may see, each saying how they stand with the viewer. On an "+
			"installation in preview, only for somebody signed in.").
		Viewer(apidoc.Anyone).
		Takes(sg.Browse).
		Sends(http.StatusOK, actors).
		Refuses(http.StatusUnauthorized,
			"the installation is in preview and the viewer is not signed in").
		Refuses(http.StatusForbidden, "the viewer may not see who follows it").
		Refuses(http.StatusNotFound, "there is no such profile")

	socialgraph.GET("/:actor_id/leaders/", r.handler.Leader.Browse,
		r.setViewer, an_mw.MembersInPreview()).
		Summary("Whom a profile follows").
		Describe("As who follows it.").
		Viewer(apidoc.Anyone).
		Takes(sg.Browse).
		Sends(http.StatusOK, actors).
		Refuses(http.StatusUnauthorized,
			"the installation is in preview and the viewer is not signed in").
		Refuses(http.StatusForbidden, "the viewer may not see whom it follows").
		Refuses(http.StatusNotFound, "there is no such profile")

	socialgraph.POST("/:target_id/followers/:source_id", r.handler.Follower.Add, r.authorize).
		Summary("Follow a profile").
		Describe("`source_id` follows `target_id`: the viewer, or a follower a profile's "+
			"administrator adds. Answers with the profile followed. To a profile that is not open "+
			"to the viewer, or to somebody elsewhere who approves their followers, ask instead "+
			"(`POST .../follow-requests/...`).").
		Viewer(apidoc.SignedIn).
		Takes(sg.Add).
		Sends(http.StatusCreated, responses.ActorNodeItem{}).
		Refuses(http.StatusForbidden, "the viewer may not make this follow").
		Sends(http.StatusConflict, responses.Refusal{}, "`rules_not_agreed`: it is a group or an "+
			"event with rules the viewer has not agreed to; tick each and agree (`POST "+
			"/groups|events/:id/rules/agree`), then ask again").
		Refuses(http.StatusNotFound, "there is no such profile")

	socialgraph.DELETE("/:target_id/followers/:source_id", r.handler.Follower.Delete, r.authorize).
		Summary("Stop following, or remove a follower").
		Describe("By the follower, or by whoever looks after the profile followed. Answers with "+
			"the profile.").
		Viewer(apidoc.SignedIn).
		Takes(sg.Delete).
		Sends(http.StatusOK, responses.ActorNodeItem{}).
		Refuses(http.StatusForbidden, "the viewer may not end this follow").
		Refuses(http.StatusNotFound, "there is no such profile")

	socialgraph.GET("/:actor_id/mutuals/", r.handler.Mutual.Browse, r.authorize).
		Summary("Followers in common").
		Describe("The people the viewer follows who also follow the profile.").
		Viewer(apidoc.SignedIn).
		Takes(sg.Browse).
		Sends(http.StatusOK, actors).
		Refuses(http.StatusForbidden, "the viewer may not see its followers").
		Refuses(http.StatusNotFound, "there is no such profile")

	// --- Follow requests ---
	// Asking to follow a profile that is not open to all. Every route
	// needs a token (r.authorize).
	socialgraph.GET("/:actor_id/follow-requests/", r.handler.FollowRequest.Browse, r.authorize).
		Summary("Who asks to follow a profile").
		Describe("For whoever looks after it.").
		Viewer(apidoc.SignedIn).
		Takes(sg.Browse).
		Sends(http.StatusOK, actors).
		Refuses(http.StatusForbidden, "the viewer does not look after it").
		Refuses(http.StatusNotFound, "there is no such profile")

	socialgraph.PATCH("/:target_id/follow-requests/:source_id", r.handler.FollowRequest.Edit,
		r.authorize).
		Summary("Let somebody who asked follow").
		Describe("The request becomes a follow. Answers with the profile followed.").
		Viewer(apidoc.SignedIn).
		Takes(sg.Edit).
		Sends(http.StatusOK, responses.ActorNodeItem{}).
		Refuses(http.StatusForbidden, "the viewer does not look after the profile").
		Refuses(http.StatusNotFound, "there is no such profile or request")

	socialgraph.POST("/:target_id/follow-requests/:source_id", r.handler.FollowRequest.Add,
		r.authorize).
		Summary("Ask to follow a profile").
		Describe("For a profile that lets people ask. Answers with what a stranger is shown of it.").
		Viewer(apidoc.SignedIn).
		Takes(sg.Add).
		Sends(http.StatusCreated, responses.LimitedActor{}).
		Refuses(http.StatusForbidden,
			"the viewer may not ask: the profile does not let people ask, or has blocked them").
		Sends(http.StatusConflict, responses.Refusal{}, "`rules_not_agreed`: it is a group or an "+
			"event with rules the viewer has not agreed to; tick each and agree (`POST "+
			"/groups|events/:id/rules/agree`), then ask again").
		Refuses(http.StatusNotFound, "there is no such profile")

	socialgraph.DELETE("/:target_id/follow-requests/:source_id", r.handler.FollowRequest.Delete,
		r.authorize).
		Summary("Withdraw a request, or turn one down").
		Describe("By whoever asked, who is answered with what a stranger is shown of the profile; "+
			"or by whoever looks after the profile, answered with it.").
		Viewer(apidoc.SignedIn).
		Takes(sg.Delete).
		Sends(http.StatusOK, responses.ActorNodeItem{}).
		Refuses(http.StatusForbidden, "the viewer may not").
		Refuses(http.StatusNotFound, "there is no such profile or request")

	// --- Invitations ---
	// Invitations to follow a group. The viewer's own first: it has no
	// actor in its address. Every route needs a token (r.authorize).
	socialgraph.GET("/invites/", r.handler.Invite.Mine, r.authorize).
		Summary("The viewer's invitations").
		Describe("To follow a group or an event.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.InviteMineRequest{Limit: 20}).
		Sends(http.StatusOK, responses.List[*handlers.InviteItem]{})

	socialgraph.GET("/:actor_id/invites/", r.handler.Invite.Browse, r.authorize).
		Summary("Who is invited to follow a group or an event").
		Describe("For whoever looks after it.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.InviteActorRequest{Limit: 20}).
		Sends(http.StatusOK, responses.List[*handlers.InviteItem]{}).
		Refuses(http.StatusForbidden, "the viewer does not look after it")

	socialgraph.GET("/:actor_id/invites/candidates/", r.handler.Invite.BrowseCandidates, r.authorize).
		Summary("Who could be invited to follow a group or an event").
		Describe("The viewer's followers with an account here who neither follow it nor have asked to, the latest "+
			"follower first. Whoever has an invitation waiting, or declined lately, is listed "+
			"with why they cannot be invited again yet.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.InviteCandidatesRequest{Limit: 20}).
		Sends(http.StatusOK, responses.List[*handlers.InviteCandidate]{}).
		Refuses(http.StatusForbidden, "the viewer may not invite people to it")

	socialgraph.POST("/:actor_id/invites", r.handler.Invite.Add, r.authorize).
		Summary("Invite people to follow a group or an event").
		Describe("People who follow the viewer. Each is told, and chooses. Answers with what "+
			"became of each, in the order they were named: somebody who cannot be invited does "+
			"not stop the others.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.InviteAddRequest{}).
		Sends(http.StatusOK, responses.Unpaged[handlers.InviteResult]{}).
		Refuses(http.StatusForbidden, "the viewer may not invite people to it").
		Refuses(http.StatusTooManyRequests, "too many invitations lately")

	socialgraph.POST("/:actor_id/invites/accept", r.handler.Invite.Accept, r.authorize).
		Summary("Accept an invitation").
		Describe("The viewer follows it from now on.").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.InviteActorRequest{}).
		Sends(http.StatusOK, handlers.InviteAnswer{}).
		Refuses(http.StatusForbidden, "the viewer may not follow it").
		Sends(http.StatusConflict, responses.Refusal{}, "`rules_not_agreed`: it is a group or an "+
			"event with rules the viewer has not agreed to; tick each and agree (`POST "+
			"/groups|events/:id/rules/agree`), then ask again").
		Refuses(http.StatusNotFound, "the viewer has no invitation to it")

	socialgraph.POST("/:actor_id/invites/decline", r.handler.Invite.Decline, r.authorize).
		Summary("Turn an invitation down").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.InviteActorRequest{}).
		Sends(http.StatusOK, handlers.InviteAnswer{}).
		Refuses(http.StatusForbidden, "the viewer may not").
		Refuses(http.StatusNotFound, "the viewer has no invitation to it")

	socialgraph.DELETE("/:actor_id/invites/:person_id", r.handler.Invite.Delete, r.authorize).
		Summary("Take an invitation back").
		Viewer(apidoc.SignedIn).
		Takes(&handlers.InvitePersonRequest{}).
		SendsNothing(http.StatusNoContent, "taken back").
		Refuses(http.StatusForbidden, "the viewer does not look after it").
		Refuses(http.StatusNotFound, "there is no such invitation")

	// --- Blocks ---
	// Every route needs a token (r.authorize).
	socialgraph.GET("/:actor_id/blocks/", r.handler.Block.Browse, r.authorize).
		Summary("Whom a profile has blocked").
		Describe("A person's own, for them; a group's or an event's, for whoever looks after it, "+
			"and the server's administrators.").
		Viewer(apidoc.SignedIn).
		Takes(sg.Browse).
		Sends(http.StatusOK, actors).
		Refuses(http.StatusForbidden, "the viewer may not see them").
		Refuses(http.StatusNotFound, "there is no such profile")

	socialgraph.POST("/:target_id/blocks/:source_id", r.handler.Block.Add, r.authorize).
		Summary("Block somebody").
		Describe("`source_id` blocks `target_id`: the viewer, or a group or an event they look "+
			"after (permissions.md, what a block hides). Answers with whoever is blocked.").
		Viewer(apidoc.SignedIn).
		Takes(sg.Add).
		Sends(http.StatusCreated, responses.ActorNodeItem{}).
		Refuses(http.StatusForbidden,
			"the viewer may not make this block, or there is one either way already").
		Refuses(http.StatusNotFound, "there is no such profile")

	socialgraph.DELETE("/:target_id/blocks/:source_id", r.handler.Block.Delete, r.authorize).
		Summary("Unblock somebody").
		Describe("Answers with whoever was blocked.").
		Viewer(apidoc.SignedIn).
		Takes(sg.Delete).
		Sends(http.StatusOK, responses.ActorNodeItem{}).
		Refuses(http.StatusForbidden, "the viewer may not lift this block").
		Refuses(http.StatusNotFound, "there is no such profile")

	// --- Blocked servers ---
	// The servers a person blocked for themselves (roadmap row 152). Every
	// route needs a token (r.authorize).
	socialgraph.GET("/:actor_id/blocked-servers/", r.handler.ServerBlock.Browse, r.authorize).
		Summary("Which servers a person has blocked").
		Describe("Theirs alone, most lately blocked first. Nothing from a server blocked, or one "+
			"under it, is shown to them, and no follow crosses (permissions.md, Blocking a "+
			"server).").
		Viewer(apidoc.SignedIn).
		Takes(&requests.ServerBlockBrowseRequest{}).
		Sends(http.StatusOK, responses.List[*handlers.ServerBlock]{}).
		Refuses(http.StatusForbidden, "the viewer is not this person")

	socialgraph.POST("/:actor_id/blocked-servers", r.handler.ServerBlock.Add, r.authorize).
		Summary("Block a server").
		Describe("For the viewer alone: its posts, replies and notifications leave their sight, "+
			"and every follow between them and anybody there ends, either way, as when a follow "+
			"is removed. Nobody there is told of the block. A server on Bluesky cannot be told "+
			"apart; accounts there are blocked one by one.").
		Viewer(apidoc.SignedIn).
		Takes(&requests.ServerBlockAddRequest{}).
		Sends(http.StatusCreated, handlers.ServerBlock{}).
		Sends(http.StatusUnprocessableEntity, responses.Refusal{},
			"`server_invalid`, or `server_on_bluesky`").
		Refuses(http.StatusForbidden, "the viewer is not this person")

	socialgraph.DELETE("/:actor_id/blocked-servers/:domain", r.handler.ServerBlock.Delete, r.authorize).
		Summary("Unblock a server").
		Describe("The follows it ended are not made again.").
		Viewer(apidoc.SignedIn).
		Takes(&requests.ServerBlockDeleteRequest{}).
		Sends(http.StatusNoContent, nil).
		Refuses(http.StatusForbidden, "the viewer is not this person")

	// --- Mutes ---
	// Every route needs a token (r.authorize).
	socialgraph.GET("/:actor_id/mutes/", r.handler.Mute.Browse, r.authorize).
		Summary("Whom a person has muted").
		Describe("Theirs alone, most lately muted first, each with `mute_ends_at` (absent for "+
			"until unmuted) and `mute_hides_notifications`. A mute that has ended is not in it.").
		Viewer(apidoc.SignedIn).
		Takes(sg.Browse).
		Sends(http.StatusOK, actors).
		Refuses(http.StatusForbidden, "the viewer is not this person").
		Refuses(http.StatusNotFound, "there is no such profile")

	socialgraph.POST("/:target_id/mutes/:source_id", r.handler.Mute.Add, r.authorize).
		Summary("Mute somebody, or change a mute").
		Describe("The viewer, `source_id`, stops seeing the posts, reposts and replies of "+
			"`target_id`, a person, in their lists, and their notifications when "+
			"`hide_notifications` is true or not sent; for a `day`, a `week`, a `month`, or until "+
			"unmuted when `for` is empty (permissions.md, what a mute hides). Nobody is told. "+
			"Answers with whoever is muted.").
		Viewer(apidoc.SignedIn).
		Takes(&requests.MuteAddRequest{}).
		Sends(http.StatusCreated, responses.ActorNodeItem{}).
		Refuses(http.StatusForbidden,
			"the viewer is not the source, the target is not a person, or one blocks the other").
		Refuses(http.StatusNotFound, "there is no such profile")

	socialgraph.DELETE("/:target_id/mutes/:source_id", r.handler.Mute.Delete, r.authorize).
		Summary("Unmute somebody").
		Describe("Answers with whoever was muted.").
		Viewer(apidoc.SignedIn).
		Takes(sg.Delete).
		Sends(http.StatusOK, responses.ActorNodeItem{}).
		Refuses(http.StatusForbidden, "the viewer is not the source").
		Refuses(http.StatusNotFound, "there is no such profile")

	return doc
}
