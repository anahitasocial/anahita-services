package main

import (
	"net/http"

	"abusereport/cmd/api/handlers"
	"abusereport/requests"
	"abusereport/responses"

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
	doc := apidoc.NewService("abuse-report-service", "Abuse reports",
		"Reporting a post, a reply or a profile, and the administrators' queue of what was "+
			"reported. Optional: an installation may not run it (abuse-reports.md).").Federates(apidoc.Fediverse, apidoc.Bluesky)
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
				"(`forwarded_to` is then `bsky.app`).").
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
				"another server; or not well formed, without a body").
			Refuses(http.StatusNotFound, "there is no such thing that the viewer can see").
			Refuses(http.StatusTooManyRequests, "too many reports in the last hour")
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
		Summary("How many cases are open").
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

	return doc
}
