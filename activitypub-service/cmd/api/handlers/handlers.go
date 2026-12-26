package handlers

import (
	"anahita-libs/moderation"
	"anahita-libs/responses"
	"context"
	"net/http"
	"strings"

	"activitypub/ap"
	"activitypub/data/repositories"
	"activitypub/remote"
	"anahita-libs/constants"
	"anahita-libs/crypt"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/event"
	"anahita-libs/federation"
	an_mw "anahita-libs/middleware"
	"anahita-libs/permissions"
	"anahita-libs/policy"
	"anahita-libs/ratelimit"
	"anahita-libs/servicecalls"
	"anahita-libs/sessions"
	"anahita-libs/site"

	"github.com/labstack/echo/v4"
)

// QuoteDetacher takes a quoted post out of a note that quotes it.
// Listing says whether a person here is listed on Explore and the People
// page, as their Fediverse setting `discoverable` says (roadmap row 185 of
// anahita-web).
type Listing interface {
	EditDiscoverable(id int64, discoverable bool) (bool, error)
}

// GroupAdmins lists a group's admins, for its moderators (roadmap row 73).
type GroupAdmins interface {
	Browse(actorID int64) ([]*entities.AnahitaNode, error)
}

// ProfileReader reads a profile as the graph's actor read has it, with its
// features and their defaults: what a group allows is in them.
type ProfileReader interface {
	ReadOfType(id int64, nodeType string, viewer *entities.Viewer) (*entities.AnahitaNode, error)
}

type QuoteDetacher interface {
	DetachQuote(noteID int64, viewer *entities.Viewer) error
}

// Env is what the handlers work with.
// ServerReports adds a report another server sent, and answers the case
// it joined (anahita-libs/servicecalls).
type ServerReports interface {
	AddServerReport(ctx context.Context, host string, report servicecalls.ServerReport) (int64, error)
}

type Env struct {
	Site     site.Addresses
	Nodes    services.GraphNodeGRPCInterface
	Accounts repositories.AccountsInterface
	Keys     repositories.KeysInterface
	Actors   repositories.ActorsInterface
	Follows  repositories.FollowsInterface
	Objects  repositories.ObjectsInterface
	// Which group here repeated a post made in it (roadmap row 73, phase
	// 3). Nil in tests that are not of it: then no group repeats anything.
	GroupAnnounces repositories.GroupAnnouncesInterface
	// Quotes between servers (roadmap row 156). Nil in tests that are not
	// of quotes: then quotes go as a line that leads to the quoted post.
	Quotes repositories.QuotesInterface
	// Where pictures of people elsewhere are fetched from and kept. Nil for
	// neither, in tests: then nobody's picture is copied.
	Pictures Pictures
	Files    services.FilesGRPCInterface
	// Runs what need not hold up an answer: copying a picture, reading
	// somebody's recent posts. Nil runs it at once, which tests want.
	Later func(func())
	// Lists a person here on Explore and the People page, or not, as their
	// Fediverse setting says. Nil in tests that are not of it.
	Listing Listing
	// A group's admins, and a profile read with its features, for what a
	// group here says of itself (roadmap row 73). Nil in tests that are not
	// of groups: then a group names no moderators and lets anybody post.
	Admins   GroupAdmins
	Profiles ProfileReader
	// Takes a quoted post out of a quote here, when its author on another
	// server refused it (roadmap row 162). Nil in tests that are not of it.
	Detacher QuoteDetacher
	// Where a post's list of pictures is kept. Nil for none, in tests that
	// are not of pictures.
	PhotoFiles PhotoFiles
	// The locations a post was tagged with, which go out with it. Nil for
	// none, in tests that are not of locations.
	Locations Locations
	// Tags a post from elsewhere with the locations it names, when the
	// installation takes them (TakesLocations). Nil for none, in tests.
	Tags           LocationTags
	TakesLocations bool
	// Who is in a photo or a video here, their tags approved (roadmap row
	// 103), named in it as a Mention. Nil for none, in tests.
	PeopleTags PeopleTags
	// The card for a link in a post from elsewhere. Nil for none: in tests,
	// and where there is no link-preview-service.
	Cards Cards
	// Finds what the bus lost. Nil for no sweep, in tests that are not of
	// it.
	Missed repositories.MissedInterface
	// Says on the bus that a post from another server was kept, for the
	// hashtag service to give it its hashtags. Nil says nothing, in tests.
	Announce func(payload *event.EventPayload, name string) error
	// In the federation lab: nothing is sent to a server that is not the
	// lab's own. See Deliver.
	Lab bool
	// The servers that are refused or limited. Nil for none, in tests.
	Blocks repositories.BlocksInterface
	// The servers allowed, and the switch by which only they are
	// federated with (roadmap row 209). The same Blocks as above when
	// running.
	Allows federation.AllowsInterface
	// Where a report another server sent goes: abuse-report-service, at
	// ReportsHost (roadmap row 177). Nil takes none, in tests.
	Reports     ServerReports
	ReportsHost string
	// The accounts refused one by one, on this network and Bluesky
	// (docs/plans/done/refused-accounts.md).
	RefusedAccounts federation.RefusedAccountsInterface
	// Keeps an entry in the moderation log (roadmap row 232 of
	// anahita-web). Nil keeps none, in tests.
	ModerationLog func(entry moderation.Entry)
	// Who from other networks is kept here, for administrators to see.
	KnownProfiles repositories.KnownProfilesInterface
	// The photo posts of somebody from elsewhere, removed with their pictures
	// when they are.
	PhotoPostsOf func(ownerID int64) ([]int64, error)
	// What only an event has (roadmap row 200). Nil in tests that are not
	// of events: then no event goes out.
	Events EventDetailsReader
	// Who likes what, in the graph, as like-service keeps it.
	Likes services.LikesGRPCInterface
	// Reposts, in the graph, as feed-service keeps them.
	Reposts services.RepostGRPCInterface
	// The graph's own record of who follows whom, and who has blocked whom.
	FollowEdges services.SocialgraphFollowGRPCInterface
	Relations   services.SocialgraphGRPCInterface
	// What carries over when somebody moves (moving.go): the graph's
	// edges, among them the one from an old profile to its new one, and
	// blocks and mutes made as by hand.
	Edges      services.GraphEdgeGRPCInterface
	BlockEdges services.SocialgraphBlockGRPCInterface
	MuteEdges  services.SocialgraphMuteGRPCInterface
	// What removes a post made here that a group of another server removed
	// (roadmap row 73), as its deletion here is made: its thread with it,
	// and said to have gone. Nil in tests that are not of it: then it stays.
	Removals Removals
	// Where a person's proof of who they are, just given, is found
	// (step-up): asked before they move their account away.
	Session sessions.KeyValueInterface
	// Messages with the fediverse (anahita-web roadmap row 123, phase 2):
	// each message's ActivityPub id, and message-service, at MessagesHost,
	// which keeps the messages. Nil for neither, in tests that are not of
	// messages: then none goes out or comes in.
	ChatMessages repositories.MessagesInterface
	MessageCalls MessageCalls
	MessagesHost string
	// What other servers say of themselves: whether they keep messages
	// encrypted (servers.go). Nil keeps nothing, in tests that are not of
	// it: then nobody's server does.
	Servers repositories.ServersInterface
	// What is waiting to be sent to other servers, and what sends it.
	Queue  Enqueuer
	Poster Poster
	Crypt  crypt.Crypt
	// What reads from other servers. Signed as the installation.
	Fetcher remote.Fetcher
	// Counts lookups, so that nobody can have this service call the whole
	// internet. Nil for no limit, in tests.
	Limiter ratelimit.Counter
}

type Handlers struct {
	*Env
	addresses ap.Addresses
	signing   signing
	senders   senders
}

func NewHandlers(env *Env) *Handlers {
	return &Handlers{Env: env, addresses: ap.Addresses{Site: env.Site}}
}

// moderated keeps an entry in the moderation log, once what it records has
// succeeded.
func (h *Handlers) moderated(entry moderation.Entry) {
	if h.ModerationLog != nil {
		h.ModerationLog(entry)
	}
}

// serverLogged is an entry about a server, by its name.
func (h *Handlers) serverLogged(by int64, action, domain string, details map[string]any) {
	h.moderated(moderation.Entry{
		ActorID: by, Action: action,
		TargetType: moderation.TargetServer, TargetName: domain, Details: details,
	})
}

func getViewer(c echo.Context) *entities.Viewer {
	return an_mw.GetViewer(c)
}

func refuse(c echo.Context, status int, code string) error {
	return c.JSON(status, responses.Refusal{Error: code})
}

// Why a site, or a person on it, cannot be on the fediverse.
const (
	// The site keeps what is on it to its members, or shows visitors only
	// the start of things. Federating would send it all out.
	reasonSitePrivate = "site_private"
	// The site has no address another server could reach.
	reasonSiteUnreachable = "site_unreachable"
	// Only somebody whose profile is open to everybody can be followed
	// from elsewhere.
	reasonProfileNotPublic = "profile_not_public"
)

// siteFederates says whether this installation speaks to other servers at
// all, and why not when it does not.
//
// Only a site that is open to read federates: on one for members, or one
// that shows visitors a preview, there is nothing that may be sent out
// (see docs/privacy.md). And it has to be somewhere other servers can
// reach.
func (h *Handlers) siteFederates() (bool, string) {
	if policy.SiteReadAccess() != policy.ReadPublic {
		return false, reasonSitePrivate
	}
	if err := h.Site.CanFederate(); err != nil {
		return false, reasonSiteUnreachable
	}
	return true, ""
}

// mayFederate says whether a node is somebody who could be on the
// fediverse: a person or a channel, made here, whose profile anybody may see.
//
// Whether anybody may see it is asked of the graph, as a visitor: it knows
// whether they are disabled, archived or on their way to being deleted. And
// the profile must say of itself that it is public, not merely open to
// whoever has an account.
func (h *Handlers) mayFederate(person *entities.AnahitaNode) bool {
	if person == nil || person.ID == 0 || person.UUID == "" || person.IsRemote() {
		return false
	}
	if !isFederatingType(person.Type) || !person.Enabled || person.DeletedAt != nil {
		return false
	}
	if person.Access != constants.AnahitaAccessPublic {
		return false
	}
	return permissions.CanReadByID(h.Nodes, person.ID, entities.NewViewer())
}

// federating is the person with this UUID if they are on the fediverse now:
// they could be, and they have chosen to be. Nil otherwise, whatever the
// reason: to another server, somebody who has not chosen to be known is
// simply not there.
func (h *Handlers) federating(person *entities.AnahitaNode) *entities.AnahitaNode {
	if ok, _ := h.siteFederates(); !ok {
		return nil
	}
	if !h.mayFederate(person) {
		return nil
	}
	// A person chooses it for themselves, and a channel's administrators
	// for it.
	account, err := h.Accounts.Read(person.ID)
	if err != nil || account == nil || !account.Enabled {
		return nil
	}
	return person
}

// isFederatingType is the kinds of profile here that may be on the
// fediverse: a person, a channel and a group, when they choose to be, or
// their admins for them.
func isFederatingType(nodeType string) bool {
	return nodeType == constants.NodeActorPersonEntityType || nodeType == constants.NodeActorChannelEntityType ||
		nodeType == constants.NodeActorGroupEntityType
}

// profileTypes is the kinds of profile here that are on the fediverse, by
// their handles, which they share: one handle is one of them.
var profileTypes = []string{constants.NodeActorPersonEntityType, constants.NodeActorChannelEntityType, constants.NodeActorGroupEntityType}

func isGroupHere(node *entities.AnahitaNode) bool {
	return node != nil && node.Type == constants.NodeActorGroupEntityType && !node.IsRemote()
}

func isChannel(node *entities.AnahitaNode) bool {
	return node != nil && node.Type == constants.NodeActorChannelEntityType
}

// activityJSON answers in the type a server asked for.
func activityJSON(c echo.Context, body any) error {
	c.Response().Header().Set(echo.HeaderContentType, ap.ContentType)
	c.Response().Header().Set("Vary", "Accept")
	return c.JSON(http.StatusOK, body)
}

// forBrowser says whether a request comes from a person's browser, asking
// for a page, rather than from a server asking for ActivityPub. A server
// names an ActivityPub or a JSON type; a browser names text/html and none
// of them.
func forBrowser(c echo.Context) bool {
	accept := strings.ToLower(c.Request().Header.Get(echo.HeaderAccept))
	if strings.Contains(accept, "activity+json") || strings.Contains(accept, "ld+json") ||
		strings.Contains(accept, "application/json") {
		return false
	}
	return strings.Contains(accept, "text/html")
}

// pageOrActivity answers a browser that opened an actor's or a post's
// address with its page in the web app, and a server with its ActivityPub,
// as Mastodon does: software that links to an actor by its address, as
// Bonfire does, then leads people to the profile and not to its JSON.
func pageOrActivity(c echo.Context, page string, body any) error {
	if page != "" && forBrowser(c) {
		c.Response().Header().Set("Vary", "Accept")
		return c.Redirect(http.StatusFound, page)
	}
	return activityJSON(c, body)
}
