package main

import (
	"net/http"

	"activitypub/cmd/api/handlers"
	"activitypub/data/repositories"

	"anahita-libs/apidoc"
	"anahita-libs/federation"
	"anahita-libs/responses"
)

// --- Servers refused and limited ---
// The servers this installation refuses or limits (roadmap rows 108 and
// 210 of anahita-web), and those it alone federates with when only chosen
// servers are (row 209). Every route needs a token
// (r.authorize, on the group), and the handlers check that the viewer is
// a super administrator.
func (r *Routes) refusalRoutes(activitypub *apidoc.Router) {
	activitypub.GET("/blocks", r.handler.BrowseBlocks).
		Summary("The servers refused and limited").
		Describe("Each with its `severity`: `refuse` or `limit`.").
		Viewer(apidoc.SuperAdmin).
		Takes(&handlers.BlocksBrowse{}).
		Unbound().
		Sends(http.StatusOK, responses.List[*federation.DomainBlock]{})

	activitypub.POST("/blocks", r.handler.AddBlock).
		Summary("Refuse or limit a server, or change which, or why").
		Describe("`severity` is `refuse` unless `limit` is said. Nothing from a refused server is "+
			"taken, and nothing is sent to it. A limited server's posts reach only those who "+
			"follow its profiles, and a follow from it waits for approval.").
		Viewer(apidoc.SuperAdmin).
		Takes(&handlers.BlockRequest{}).
		Sends(http.StatusCreated, federation.DomainBlock{}).
		Sends(http.StatusBadRequest, responses.Refusal{},
			"`domain_required`: the request names no server; `domain_unreadable`: it is not a "+
				"server's name; `domain_is_here`: it is this installation; `severity_unknown`: "+
				"neither `refuse` nor `limit`")

	activitypub.POST("/blocks/import", r.handler.ImportBlocks).
		Summary("Refuse and limit servers from a file").
		Describe("Mastodon's CSV (`#domain,#severity,…`, as shared lists are) or one name a line, "+
			"at most 10,000 lines and 1 MB. `suspend`, or no severity, is a refusal; `silence` is "+
			"a limit; `noop` is left out. Without `apply` nothing changes and the answer says what "+
			"would: how many are new to refuse, new to limit, on the list already, left out for "+
			"their severity, and not names, with a few of each. With `apply=true` the new ones "+
			"are refused or limited in one go, each with the file's public comment, or the "+
			"file's name and the date, as its reason; those on the list already stay as they are.").
		Viewer(apidoc.SuperAdmin).
		Takes(&handlers.BlocksImportRequest{}).
		Unbound().
		Sends(http.StatusOK, handlers.BlocksImport{}).
		Sends(http.StatusBadRequest, responses.Refusal{},
			"`file_empty`: no file, or nothing in it; `file_too_large`: over 1 MB; "+
				"`too_many_lines`: over 10,000 lines")

	activitypub.GET("/blocks/export", r.handler.ExportBlocks).
		Summary("The servers refused and limited, as a file").
		Describe("Mastodon's CSV, a refused server `suspend` and a limited one `silence`, its "+
			"reason as the public comment: to share, or to take to another server.").
		Viewer(apidoc.SuperAdmin).
		Unbound().
		Media("text/csv").
		Sends(http.StatusOK, apidoc.File{}, "the file")

	// --- Accounts refused ---
	// The accounts refused one by one, on the fediverse and on Bluesky
	// (docs/plans/done/refused-accounts.md), and who from other networks is
	// kept here to choose them from. Every route needs a token (r.authorize,
	// on the group), and the handlers check that the viewer is an
	// administrator.
	activitypub.GET("/known-profiles", r.handler.BrowseKnownProfiles).
		Summary("Who from other servers is kept here").
		Describe("Newest first. `q` narrows it to the names and handles it is found in. For "+
			"administrators: these people did not ask to be listed.").
		Viewer(apidoc.Admin).
		Takes(&handlers.BlocksBrowse{}).
		Unbound().
		Sends(http.StatusOK, responses.List[*repositories.KnownProfile]{})

	activitypub.GET("/refused-accounts", r.handler.BrowseRefusedAccounts).
		Summary("The accounts refused").
		Describe("Newest first. `q` narrows it to the names, handles and reasons it is found in.").
		Viewer(apidoc.Admin).
		Takes(&handlers.BlocksBrowse{}).
		Unbound().
		Sends(http.StatusOK, responses.List[*federation.RefusedAccount]{})

	activitypub.POST("/refused-accounts", r.handler.RefuseAccount).
		Summary("Refuse an account from another server").
		Describe("By the profile kept here (`actor_id`), or by a handle or an address "+
			"(`address`): `@user@server`, an actor's address, a Bluesky handle or a DID. Nothing "+
			"from it is taken, nothing is sent to it, it cannot be looked up or followed, and "+
			"what is here of it is removed: at once on the fediverse, within a minute on Bluesky.").
		Viewer(apidoc.Admin).
		Takes(&handlers.RefuseAccountRequest{}).
		Sends(http.StatusCreated, federation.RefusedAccount{}).
		Sends(http.StatusBadRequest, responses.Refusal{}, "`account_required`: the request names "+
			"no account; `account_unreadable`: the address is not one").
		Sends(http.StatusNotFound, responses.Refusal{}, "`account_not_found`").
		Sends(http.StatusConflict, responses.Refusal{}, "`is_local`: the profile is this "+
			"installation's own; `already_refused`: it, or its server, is refused already")

	activitypub.DELETE("/refused-accounts/:id", r.handler.LetAccountBack).
		Summary("Stop refusing an account").
		Describe("What was removed does not come back: the account can be looked up and followed "+
			"again.").
		Viewer(apidoc.Admin).
		Takes(&handlers.RefusedAccountRef{}).
		Unbound().
		SendsNothing(http.StatusNoContent, "done").
		Refuses(http.StatusNotFound, "it is not refused")

	// Letting a server back belongs with the servers refused above. It is
	// registered last so that the API reference keeps its order.
	activitypub.DELETE("/blocks/:domain", r.handler.DeleteBlock).
		Summary("Stop refusing or limiting a server").
		Viewer(apidoc.SuperAdmin).
		Takes(&handlers.DomainRef{}).
		Unbound().
		SendsNothing(http.StatusNoContent, "done").
		Refuses(http.StatusNotFound, "it is not on the list")

	// --- Servers allowed ---
	// Only chosen servers (roadmap row 209 of anahita-web): with the switch
	// on, every server not on this list is refused.
	activitypub.GET("/allows", r.handler.BrowseAllows).
		Summary("The servers allowed").
		Describe("By name, and `only`: whether only these are federated with. `bsky.app` is "+
			"Bluesky, as a whole.").
		Viewer(apidoc.SuperAdmin).
		Takes(&handlers.BlocksBrowse{}).
		Unbound().
		Sends(http.StatusOK, handlers.AllowsList{})

	activitypub.POST("/allows", r.handler.AddAllow).
		Summary("Allow a server").
		Describe("Federated with while only chosen servers are. `bsky.app` allows Bluesky.").
		Viewer(apidoc.SuperAdmin).
		Takes(&handlers.AllowRequest{}).
		Sends(http.StatusCreated, federation.DomainAllow{}).
		Sends(http.StatusBadRequest, responses.Refusal{},
			"`domain_required`: the request names no server; `domain_unreadable`: it is not a "+
				"server's name; `domain_is_here`: it is this installation")

	activitypub.PUT("/allows/only", r.handler.EditOnlyAllowed).
		Summary("Federate only with the servers allowed, or with every server").
		Describe("With `only` true, every server not on the list is refused as a refused server "+
			"is, within half a minute. What already came from them stays.").
		Viewer(apidoc.SuperAdmin).
		Takes(&handlers.OnlyAllowedRequest{}).
		Sends(http.StatusOK, handlers.OnlyAllowedRequest{}).
		Sends(http.StatusConflict, responses.Refusal{},
			"`allowlist_empty`: no server is allowed yet")

	activitypub.DELETE("/allows/:domain", r.handler.DeleteAllow).
		Summary("Stop allowing a server").
		Viewer(apidoc.SuperAdmin).
		Takes(&handlers.DomainRef{}).
		Unbound().
		SendsNothing(http.StatusNoContent, "done").
		Sends(http.StatusConflict, responses.Refusal{},
			"`allowlist_last`: the last one, while only the servers allowed are federated with")
}
