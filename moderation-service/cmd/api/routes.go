package main

import (
	"net/http"

	"moderation/cmd/api/handlers"
	"moderation/requests"
	"moderation/responses"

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

// Init registers the routes. Every one needs a signed-in viewer: only
// members report, and only administrators read what was reported. Which of
// the two a route is for is checked in its handler.
func (r *Routes) Init(e *echo.Echo) *apidoc.Service {
	doc := apidoc.NewService("moderation-service", "Moderation",
		"Reporting a post, a reply or a profile, the administrators' queue of what was "+
			"reported, appeals of their decisions, and the moderation log of what they have "+
			"done. Optional: an installation may not run it (abuse-reports.md).").Federates(apidoc.Fediverse, apidoc.Bluesky)
	api := doc.On(e)

	// The scope each kind of route asks for: making a report is the
	// reporter's own, reading cases and deciding them are an
	// administrator's.
	report := libs_constants.OAuthScopeAccountWrite
	readCases := libs_constants.OAuthScopeActorsRead
	decide := libs_constants.OAuthScopeActorsWrite

	// --- Reporting ---
	// Every route in the group needs a token (r.authorize). These are for
	// any member: what may be reported, and the report itself.
	reports := api.Group("abuse-reports", r.authorize)

	reports.GET("/reasons", r.handler.Reasons.Browse).
		Summary("What a thing may be reported for").
		Describe("The installation's list, worded in the language asked for.").
		Viewer(apidoc.SignedIn).
		Scope(report).
		Takes(&requests.ReasonsBrowse{}).
		Sends(http.StatusOK, libs_responses.Unpaged[responses.Reason]{})

	// add describes making a report, which is registered twice, with and
	// without the trailing slash.
	add := func(route *apidoc.Route) {
		route.
			Summary("Report something").
			Describe("Nobody is told: the person reported never learns of the report or who made "+
				"it, and administrators find it in their queue. A thing the viewer cannot see "+
				"answers exactly as one that does not exist, so that reporting is no way to find "+
				"out what is hidden. Twenty reports an hour at most. With `reason_key` `rule`, it "+
				"breaks one of the rules everybody ticked, named by its title in `rule`: the "+
				"server's (`rule_profile_id` 0, from `GET /site`) or those of the group or event it "+
				"is in, or is (its id). With `forward`, a post or a profile from another server on "+
				"the fediverse is reported there too, by this server, as a `Flag` with the reason "+
				"in English and the reporter's words, never their name; one from Bluesky, to "+
				"Bluesky's moderators from the reporter's own connected account, which they see "+
				"(`forwarded_to` is then `bsky.app`). With `messages`, the target is a person on "+
				"this server and the messages are theirs, at most 10 picked in a conversation the "+
				"viewer is in: those and the five before them are copied into the report, sealed "+
				"under the server's key, for the administrators alone ([Messages](messages.md)).").
			Viewer(apidoc.SignedIn).
			Scope(report).
			Takes(&requests.ReportAdd{}).
			Sends(http.StatusCreated, responses.Reported{}, "reported; `forwarded_to` is where it "+
				"was sent on as well, with `forward`, and empty when it was not, or could not be").
			Sends(http.StatusOK, responses.Reported{},
				"the viewer had reported it already; their report was updated").
			Sends(http.StatusBadRequest, libs_responses.Refusal{}, "`own_content`, it is the "+
				"viewer's own; `reason_not_applicable`, the reason is not for this kind of thing; "+
				"`details_required`, the reason needs the reporter's own words; `rule_required`, "+
				"`rule` is empty; `rule_not_applicable`, it is not one of that profile's rules, "+
				"or the thing is not in that profile; `forward_not_possible`, it is not from "+
				"another server; `messages_not_applicable`, messages with a target that is not a "+
				"person here, or with `forward`; `messages_not_theirs`, the messages picked are "+
				"not all the target's; or not well formed, without a body").
			Refuses(http.StatusNotFound, "there is no such thing that the viewer can see, or no "+
				"such messages in a conversation the viewer is in").
			Refuses(http.StatusTooManyRequests, "too many reports in the last hour").
			Refuses(http.StatusServiceUnavailable, "the messages could not be read or kept: "+
				"message-service is off, or no server key is given")
	}

	reports.POST("", r.handler.Reports.Add).With(add)

	reports.POST("/", r.handler.Reports.Add).With(add)

	// --- Cases ---
	// The queue of what was reported, for the site's administrators, and a
	// group's or an event's own reports for its administrators. Every
	// route needs a token (r.authorize); who may see which is checked in
	// the handlers.
	reports.GET("/cases", r.handler.Cases.Browse).
		Summary("Cases").
		Describe("What was reported, one case for each thing, however many reported it.").
		Viewer(apidoc.Admin).
		Scope(readCases).
		Takes(&requests.CasesBrowse{}).
		Sends(http.StatusOK, libs_responses.List[responses.Case]{})

	// The reports against a group's or an event's rules carry nobody's
	// name (roadmap row 102).
	reports.GET("/profiles/:id/cases", r.handler.Cases.BrowseForProfile).
		Summary("A group's or an event's reports").
		Describe("The cases with a report against a group's or an event's rules, newest first, "+
			"each with those reports: the rule, the reporter's words and when, never who made "+
			"them. For its administrators and the server's. They act on what was reported where it "+
			"is, by deleting or hiding it, which closes its case; deciding the case stays with "+
			"the server's administrators.").
		Viewer(apidoc.SignedIn).
		Scope(readCases).
		Takes(&requests.ProfileCasesBrowse{}).
		Sends(http.StatusOK, libs_responses.List[responses.ProfileCase]{}).
		Refuses(http.StatusForbidden, "the viewer administers neither it nor the server").
		Refuses(http.StatusNotFound, "there is no such group or event")

	// "summary" before ":id", so it is not read as a case's id.
	reports.GET("/cases/summary", r.handler.Cases.Summary).
		Summary("How many cases and appeals are open").
		Viewer(apidoc.Admin).
		Scope(readCases).
		Sends(http.StatusOK, responses.CaseSummary{})

	reports.GET("/cases/:id", r.handler.Cases.Read).
		Summary("One case").
		Describe("With each report, and the earlier cases about the same thing.").
		Viewer(apidoc.Admin).
		Scope(readCases).
		Takes(&requests.CaseRead{}).
		Sends(http.StatusOK, responses.CaseDetail{}).
		Refuses(http.StatusNotFound, "there is no such case")

	reports.GET("/cases/:id/reports/:report_id/messages/:message_id/photos/:n", r.handler.Cases.PhotoRead).
		Summary("A photo in a reported message").
		Describe("The copy a report keeps of a photo in a message its reporter picked, at its "+
			"medium size, opened: there as long as the report is, whatever became of the message "+
			"(anahita-web row 250). `n` is its place among the message's `photos`, from 0. Not kept "+
			"by the browser.").
		Viewer(apidoc.Admin).
		Scope(readCases).
		Takes(&handlers.ReportedPhotoRead{}).
		Media("image/jpeg").
		Sends(http.StatusOK, []byte{}, "the photo: a JPEG, or a PNG with something see-through").
		Refuses(http.StatusNotFound, "there is no such case, report, message or copied photo")

	reports.GET("/cases/:id/reports/:report_id/messages/:message_id/voice-note", r.handler.Cases.VoiceNoteRead).
		Summary("A voice note in a reported message").
		Describe("The copy a report keeps of the voice note in a message its reporter picked, "+
			"opened: there as long as the report is, whatever became of the message "+
			"(anahita-web row 256). Not kept by the browser.").
		Viewer(apidoc.Admin).
		Scope(readCases).
		Takes(&handlers.ReportedVoiceNoteRead{}).
		Media("audio/mp4").
		Sends(http.StatusOK, []byte{}, "the voice note: an M4A").
		Refuses(http.StatusNotFound, "there is no such case, report, message or copied voice note")

	reports.POST("/cases/:id/resolve", r.handler.Cases.Resolve).
		Summary("Decide a case").
		Viewer(apidoc.Admin).
		Scope(decide).
		Takes(&requests.CaseResolve{}).
		SendsNothing(http.StatusNoContent, "decided").
		Refuses(http.StatusNotFound, "there is no such case").
		Sends(http.StatusConflict, libs_responses.Refusal{}, "`already_decided`")

	reports.POST("/cases/:id/reopen", r.handler.Cases.Reopen).
		Summary("Reopen a case").
		Viewer(apidoc.Admin).
		Scope(decide).
		Takes(&requests.CaseReopen{}).
		SendsNothing(http.StatusNoContent, "open again").
		Refuses(http.StatusNotFound, "there is no such case").
		Sends(http.StatusConflict, libs_responses.Refusal{}, "`already_open`; or "+
			"`newer_case_open`, a later case about the same thing is open")

	// --- Appeals ---
	// The decisions about somebody, and their appeal of one (roadmap row
	// 158 of anahita-web): for the person, and a group's, an event's or a
	// channel's admins. Then the administrators' queue of appeals.
	reports.GET("/decisions", r.handler.Appeals.Decisions).
		Summary("Decisions about the viewer").
		Describe("The administrators' decisions that can be appealed, newest first: a post "+
			"deleted or given a warning, a profile disabled, deleted or archived. The viewer's own, "+
			"and those about the groups, events and channels they administer, or one of these "+
			"alone with `profile_id`. Each with the reason, until when it can be appealed "+
			"(`APPEAL_DAYS`), and its appeal. Never who decided.").
		Viewer(apidoc.SignedIn).
		Scope(report).
		Takes(&requests.DecisionsBrowse{}).
		Sends(http.StatusOK, libs_responses.List[responses.Decision]{}).
		Refuses(http.StatusForbidden, "with `profile_id`, the viewer is not one of its admins")

	reports.POST("/appeals", r.handler.Appeals.Add).
		Summary("Appeal a decision").
		Describe("Once for each decision, within `APPEAL_DAYS` of it, in up to 1,000 characters. "+
			"By the person it was about, or for a group, an event or a channel, by one of its "+
			"admins. The administrators find it beside the reports; an administrator does not "+
			"answer an appeal of their own decision while there is another.").
		Viewer(apidoc.SignedIn).
		Scope(report).
		Takes(&requests.AppealAdd{}).
		Sends(http.StatusCreated, responses.AppealAnswer{}).
		Sends(http.StatusBadRequest, libs_responses.Refusal{}, "`appeal_closed`, the time to "+
			"appeal is over; or not well formed, without words").
		Refuses(http.StatusNotFound, "there is no such decision about the viewer, or it cannot "+
			"be appealed: removal as spam").
		Sends(http.StatusConflict, libs_responses.Refusal{}, "`appealed_already`")

	reports.GET("/appeals", r.handler.Appeals.Browse).
		Summary("Appeals").
		Describe("The appeals of one status, newest first, each with its decision, who made it, "+
			"and who appealed.").
		Viewer(apidoc.Admin).
		Scope(readCases).
		Takes(&requests.AppealsBrowse{}).
		Sends(http.StatusOK, libs_responses.List[responses.Appeal]{})

	reports.GET("/appeals/:id", r.handler.Appeals.Read).
		Summary("One appeal").
		Viewer(apidoc.Admin).
		Scope(readCases).
		Takes(&requests.AppealRead{}).
		Sends(http.StatusOK, responses.Appeal{}).
		Refuses(http.StatusNotFound, "there is no such appeal")

	reports.POST("/appeals/:id/accept", r.handler.Appeals.Accept).
		Summary("Accept an appeal").
		Describe("Undoes the decision, then records the appeal accepted: a post deleted is shown "+
			"again, on this server only, for other servers were sent the Delete; a warning is "+
			"taken off, and other servers are sent the edit; a profile turned off is turned on, "+
			"one deleted is restored, one archived is brought back. Whoever appealed is told, "+
			"with the note.").
		Viewer(apidoc.Admin).
		Scope(decide).
		Takes(&requests.AppealAnswer{}).
		SendsNothing(http.StatusNoContent, "accepted, and the decision undone").
		Sends(http.StatusForbidden, libs_responses.Refusal{}, "`own_appeal`, the viewer "+
			"appealed, as a group's admin; `own_decision`, the viewer made the decision, and "+
			"another administrator answers it").
		Refuses(http.StatusNotFound, "there is no such appeal").
		Sends(http.StatusConflict, libs_responses.Refusal{}, "`answered_already`; or `gone`, "+
			"what the decision was about is no longer there to bring back")

	reports.POST("/appeals/:id/reject", r.handler.Appeals.Reject).
		Summary("Reject an appeal").
		Describe("The decision stands. Whoever appealed is told, with the note.").
		Viewer(apidoc.Admin).
		Scope(decide).
		Takes(&requests.AppealAnswer{}).
		SendsNothing(http.StatusNoContent, "rejected").
		Sends(http.StatusForbidden, libs_responses.Refusal{}, "`own_appeal`, the viewer "+
			"appealed, as a group's admin; `own_decision`, the viewer made the decision, and "+
			"another administrator answers it").
		Refuses(http.StatusNotFound, "there is no such appeal").
		Sends(http.StatusConflict, libs_responses.Refusal{}, "`answered_already`")

	// --- The moderation log ---
	// What administrators do, kept for good (roadmap row 232 of anahita-web):
	// every administrator reads the whole of it. Every service writes it.
	moderationLog := api.Group("moderation-log", r.authorize)

	moderationLog.GET("", r.handler.ModerationLog.Browse).
		Summary("What administrators have done").
		Describe("Newest first. Each entry says who did what to what, about whom, and when. "+
			"What it was done to keeps its name from then; `target.node` is there while it is.").
		Viewer(apidoc.Admin).
		Scope(readCases).
		Takes(&requests.ModerationLogBrowse{}).
		Unbound().
		Sends(http.StatusOK, libs_responses.List[*responses.ModerationLogItem]{}).
		Sends(http.StatusBadRequest, libs_responses.Refusal{}, "`kind_unknown`")

	moderationLog.GET("/actors", r.handler.ModerationLog.Actors).
		Summary("Who appears in the moderation log").
		Describe("The administrators who have done something in it, the most recent first: "+
			"for choosing whose actions to read.").
		Viewer(apidoc.Admin).
		Scope(readCases).
		Sends(http.StatusOK, libs_responses.List[*libs_responses.NodeItem]{})

	return doc
}
