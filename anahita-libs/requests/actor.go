package requests

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
)

type ActorRequest struct {
	Browse       *ActorBrowseRequest
	Read         *ActorReadRequest
	BatchRead    *ActorBatchReadRequest
	Edit         *ActorEditRequest
	EditAccess   *ActorEditAccessRequest `validate:"omitempty"`
	EditFeatures *ActorEditFeaturesRequest
	Add          *ActorAddRequest
	Delete       *ActorDeleteRequest
}

func NewActorRequest() *ActorRequest {
	return &ActorRequest{
		Browse: &ActorBrowseRequest{
			Offset:    0,
			Limit:     constants.RequestLimitDefault,
			Direction: "desc",
			Ordering:  "updated_at",
			Search:    "",
		},
		Read: &ActorReadRequest{},
		BatchRead: &ActorBatchReadRequest{
			IDs:       []int64{},
			Ordering:  "updated_at",
			Direction: "desc",
		},
		Edit: &ActorEditRequest{},
		EditAccess: &ActorEditAccessRequest{
			Access:             "public",
			AllowFollowRequest: false,
		},
		EditFeatures: &ActorEditFeaturesRequest{
			ID:       0,
			Features: []ActorFeatureRequest{},
		},
		Add: &ActorAddRequest{
			Enabled: true,
		},
		Delete: &ActorDeleteRequest{},
	}
}

type ActorBrowseRequest struct {
	// How many to pass over.
	Offset uint64 `query:"start"`
	// The most to send.
	Limit uint64 `query:"limit"`
	// Words the name, the handle or the description holds.
	Search string `query:"q" validate:"max=100,omitempty,search_query"`
	// What they are ordered by.
	Ordering string `query:"ordering" validate:"max=15,omitempty,oneof=created_at updated_at enabled"`
	// Which way the order runs.
	Direction string `query:"dir" validate:"max=4,omitempty,oneof=asc desc"`
	// Disabled ones as well, for whoever may see them.
	Disabled bool `query:"disabled" validate:"omitempty"`
	// Only the actors the installation features — what onboarding offers a
	// new member to follow. Ordered most recently featured first unless the
	// caller asks for an ordering; see the browse handlers.
	Featured bool `query:"featured" validate:"omitempty"`
	// People and groups: those here, `local`, those from other servers,
	// `remote`, or both in one list, `all`, those here first (2026-12-12). People either way only those that chose to be
	// discovered, or on Bluesky did not ask to be hidden from visitors
	// (roadmap row 185 of anahita-web); a group from another server only
	// when somebody here follows it. Left out, only those here, as before.
	From string `query:"from" validate:"omitempty,oneof=local remote all"`
	// Not the viewer, nor whoever they follow, asked to follow or muted, nor
	// anybody on a server they blocked for themselves, for Explore
	// (2026-11-30). Nothing for a visitor.
	Unfollowed bool `query:"unfollowed" validate:"omitempty"`
	// Only those filled in, as Explore lists them: a profile photo, and a
	// bio or a cover photo; and, for a profile here, at least
	// EXPLORE_PROFILES_MIN_FOLLOWERS followers (2026-11-30).
	Explore bool `query:"explore" validate:"omitempty"`
	IDs     []int64
}

// FollowFilter narrows a list of profiles to one person's: those they look
// after, or those the viewer follows. The web app asks for it with `oid`
// and `filter`.
type FollowFilter struct {
	// The person whose list it is, with `filter`.
	OwnerID int64 `query:"oid" validate:"omitempty,numeric"`
	// `administering`, with `oid`: only the groups or channels that person
	// is an admin of. `following`, with `oid` the viewer's own: only the
	// ones they follow. Left out, or anything else, every one the viewer
	// may see.
	Filter string `query:"filter" validate:"omitempty,max=20"`
}

// GroupBrowseRequest is a list of groups or channels: what any list of
// profiles takes, and a person's Administering and Following tabs (the
// user, 2026-12-12).
type GroupBrowseRequest struct {
	ActorBrowseRequest
	FollowFilter
}

// PersonBrowseRequest is a list of people: what any list of profiles
// takes, and with `filter=following` the people the viewer follows, whom
// they may write to first (roadmap row 123).
type PersonBrowseRequest struct {
	ActorBrowseRequest
	FollowFilter
}

// NewPersonBrowseRequest is a list of people as a handler starts it, with
// a list of profiles' defaults.
func NewPersonBrowseRequest() *PersonBrowseRequest {
	return &PersonBrowseRequest{ActorBrowseRequest: *NewPersonRequest().Browse}
}

// NewGroupBrowseRequest is a list of groups or channels as a handler
// starts it, with a list of profiles' defaults.
func NewGroupBrowseRequest() *GroupBrowseRequest {
	return &GroupBrowseRequest{ActorBrowseRequest: *NewActorRequest().Browse}
}

// FilterAdministering is the Filter that lists what a person looks after.
const FilterAdministering = "administering"

// FilterFollowing is the Filter that lists what the viewer follows.
const FilterFollowing = "following"

// FollowedBy is the person whose followed profiles alone are asked for,
// or 0: the viewer's own, and nobody else's, since who somebody follows is
// theirs to show on their profile.
func (r *FollowFilter) FollowedBy(viewerID int64) int64 {
	if r.Filter != FilterFollowing || r.OwnerID <= 0 || r.OwnerID != viewerID {
		return 0
	}
	return r.OwnerID
}

// AdministeredBy is the person whose administered profiles alone are
// asked for, or 0.
func (r *FollowFilter) AdministeredBy() int64 {
	if r.Filter != FilterAdministering || r.OwnerID <= 0 {
		return 0
	}
	return r.OwnerID
}

// GraphOrdering is the ordering to ask the graph for.
//
// Ordering defaults to updated_at before the query string is bound, so by the
// time a handler sees it there is no telling a default from a choice — and for
// the featured list the default is wrong: the order is the featured date, most
// recent first, which is why that column is a timestamp. orderingGiven is
// whether the caller actually sent one; when they did not, the featured list
// asks for no ordering and the graph applies its own.
func (r *ActorBrowseRequest) GraphOrdering(orderingGiven bool) string {
	if r.Featured && !orderingGiven {
		return ""
	}

	return r.Ordering
}

type ActorReadRequest struct {
	// The profile's id.
	ID int64 `param:"id" validate:"required,numeric"`
}

type ActorBatchReadRequest struct {
	IDs       []int64 `json:"ids" validate:"required,dive,required,numeric"`
	Ordering  string  `query:"ordering" validate:"max=15,omitempty,oneof=created_at updated_at enabled"`
	Direction string  `query:"dir" validate:"max=4,omitempty,oneof=asc desc"`
	Viewer    *entities.Viewer
}

type ActorEditRequest struct {
	// The profile's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// Its name.
	Name string `form:"name" validate:"required,max=64"`
	// What it says of itself.
	//
	// Optional. A profile with no bio is ordinary, and requiring one made
	// editing anything else on such a profile impossible.
	Body string `form:"body" validate:"omitempty,max=500"`
	// Whether it is enabled.
	Enabled bool `form:"enabled" validate:"omitempty"`
	// One link on the profile. A bare `example.com` is taken as https.
	WebsiteURL string `form:"website_url" validate:"omitempty,http_url,max=255"`
	// Normalised before validation so a bare "example.com" is accepted;
	// http_url then enforces the scheme, which is what keeps a
	// javascript: value out of an anchor href on a public profile.
}

type ActorEditAccessRequest struct {
	// The profile's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// Who may see it: `public`, `registered`, `followers` or `admins`.
	Access string `form:"access" validate:"required,oneof=public registered followers admins"`
	// Whether people it is not open to may ask to follow it.
	AllowFollowRequest bool `form:"allow_follow_request" validate:"omitempty"`
}

type ActorEditAddPermission struct {
	// What may be added: a kind of post.
	Entity string `json:"entity" validate:"required,max=100,alphanumunicode"`
	// Who may add it.
	Access string `json:"access" validate:"required,actor_add_permission_access"`
}

type ActorFeatureRequest struct {
	// The service it is.
	Service string `json:"service" validate:"required"`
	// The kinds of post it makes.
	NodeTypes []string `json:"node_types" validate:"required,dive,max=100,alphanumunicode"`
	// The composers it offers.
	Composers []string `json:"composers" validate:"required,dive,max=100,alphanumunicode"`
	// Whether it may be turned off.
	Optional bool `json:"optional"`
	// Whether it is on for this profile.
	Enabled bool `json:"enabled"`
	// Who may add what.
	AddPermissions []ActorEditAddPermission `json:"add_permissions" validate:"dive"`
	// Where it comes among the others.
	Ordering int `json:"ordering" validate:"required,numeric"`
}
type ActorEditFeaturesRequest struct {
	// The profile's id.
	ID int64 `param:"id" validate:"required"`
	// Each feature as it is to be. An empty list goes back to the installation's defaults.
	Features []ActorFeatureRequest `json:"features" validate:"required,dive"`
}

type ActorAddRequest struct {
	// Its name.
	Name string `form:"name" validate:"required,max=64"`
	// What it says of itself.
	Body string `form:"body" validate:"omitempty,max=500"`
	// Whether it is enabled.
	Enabled bool `form:"enabled" validate:"omitempty"`
	// One link on the profile. A bare `example.com` is taken as https.
	WebsiteURL string `form:"website_url" validate:"omitempty,http_url,max=255"`
	// Normalised before validation so a bare "example.com" is accepted;
	// http_url then enforces the scheme, which is what keeps a
	// javascript: value out of an anchor href on a public profile.

	// Who can see it. Left out, only its administrators, until they open it
	// from its settings.
	Access string `form:"access" validate:"omitempty,oneof=public registered followers admins"`
	// A group only: made to take a chat in (anahita-web roadmap row 123).
	// It is seen by its followers alone, and stays so: Access is not
	// asked, and cannot be changed.
	FromChat bool `form:"from_chat" validate:"omitempty"`
}

type ActorDeleteRequest struct {
	// The profile's id.
	ID int64 `param:"id" validate:"required,numeric"`
}

// ActorModeratedRequest deletes or archives a profile: what an
// administrator may do to one not theirs, saying why (roadmap row 158).
type ActorModeratedRequest struct {
	// The profile's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// Why, when an administrator does it to what is not theirs.
	entities.Moderation
}

// ActorEditRepostsOnProfileRequest says whether what a person reposts is
// also shown among the posts on their profile. People only: nothing else
// reposts.
// ActorEditGraphAccessRequest is who may see a profile's followers and whom
// it follows (roadmap row 151).
type ActorEditGraphAccessRequest struct {
	// The profile's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// An access level: `public`, `registered`, `followers`, `leaders` (people
	// it follows) or `mutuals`, for a person only, or `admins`; empty for
	// whoever may see the profile. Never wider than the profile.
	GraphAccess string `json:"graph_access" form:"graph_access" validate:"omitempty,oneof=public registered followers leaders mutuals admins"`
}

// ActorEditSearchEnginesRequest says whether search engines may index a
// profile and its posts (roadmap row 174).
type ActorEditSearchEnginesRequest struct {
	// The profile's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// Whether search engines may index it and its posts.
	SearchEngines bool `json:"search_engines" form:"search_engines"`
}

// PersonEditCameraDetailsRequest says whether a person shares how their
// photos were taken (roadmap row 192 of anahita-web).
type PersonEditCameraDetailsRequest struct {
	// The person's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// Whether they share them: shown on their photos here and sent with
	// them to other servers.
	CameraDetails bool `json:"camera_details" form:"camera_details"`
}

type ActorEditRepostsOnProfileRequest struct {
	// The person's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// Whether what they repost is also among their profile's posts.
	Show bool `json:"show_reposts_on_profile" form:"show_reposts_on_profile"`
}

// PersonEditQuotePolicyRequest says who may quote a person's posts, for the
// posts that do not say themselves.
type PersonEditQuotePolicyRequest struct {
	// The person's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// Who may quote their posts, when a post does not say: `anyone`,
	// `followers` or `nobody`.
	QuotePolicy string `json:"quote_policy" form:"quote_policy" validate:"required,max=16"`
}

// ActorEditDownloadDefaultRequest says what a person's or a group's new
// photos and videos start with: whether they may be downloaded.
type ActorEditDownloadDefaultRequest struct {
	// The profile's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// Whether its new photos and videos start out downloadable.
	Allow bool `json:"allow" form:"allow"`
}

// PersonContentPreferencesRequest names whose choices for content warnings
// are read: the viewer's own.
type PersonContentPreferencesRequest struct {
	// The person's id: the viewer's own.
	ID int64 `param:"id" validate:"required,numeric"`
}

// PersonEditContentPreferencesRequest changes a person's choice of Show,
// Warn or Hide for kinds of content warning (roadmap row 122, phase 2).
type PersonEditContentPreferencesRequest struct {
	// The person's id: the viewer's own.
	ID int64 `param:"id" validate:"required,numeric"`
	// By kind (`adult`, `suggestive`, `graphic`, `nudity`, `other`, `ai`):
	// `show`, `warn` or `hide`. A kind left out stays as it was.
	Choices map[string]string `json:"choices" validate:"required"`
}

// PersonOldPostsRequest reads a person's choice to delete their old posts
// (roadmap row 132 of anahita-web): the viewer's own. Given an age, that
// choice is counted instead, so that the count is seen before it is saved,
// and nothing is saved.
type PersonOldPostsRequest struct {
	// The person's id: the viewer's own.
	ID int64 `param:"id" validate:"required,numeric"`
	// A choice to count: days, as in the change.
	AfterDays int64 `query:"after_days"`
	// What it keeps: any of `pinned`, `saved`, `articles`, `interactions`.
	Keep []string `query:"keep"`
	// The likes and reposts together that keep a post.
	MinInteractions int64 `query:"min_interactions"`
}

// PersonEditOldPostsRequest saves a person's choice to delete their old
// posts. Changed, it starts a day later.
type PersonEditOldPostsRequest struct {
	// The person's id: the viewer's own.
	ID int64 `param:"id" validate:"required,numeric"`
	// Posts older than this many days go: 30, 90, 180, 365 or 730; 0 for
	// off.
	AfterDays int64 `json:"after_days"`
	// What is kept, whatever its age: any of `pinned`, `saved`,
	// `articles` and `interactions`.
	Keep []string `json:"keep"`
	// With `interactions` kept, the likes and reposts together that keep a
	// post, 1 to 10000; 10 when left out.
	MinInteractions int64 `json:"min_interactions"`
}

// PersonWordFiltersRequest names whose word filters are read: the viewer's
// own (roadmap row 211 of anahita-web).
type PersonWordFiltersRequest struct {
	// The person's id: the viewer's own.
	ID int64 `param:"id" validate:"required,numeric"`
}

// PersonWordFilterRequest names one of a person's word filters.
type PersonWordFilterRequest struct {
	// The person's id: the viewer's own.
	ID int64 `param:"id" validate:"required,numeric"`
	// The filter's id among theirs.
	FilterID int64 `param:"filter_id" validate:"required,numeric"`
}

// FilterWordRequest is one word or phrase of a filter.
type FilterWordRequest struct {
	// 2 to 40 characters.
	Text string `json:"text"`
	// Matched only standing alone, with no letter or digit just before or
	// after it; otherwise inside other words too.
	WholeWord bool `json:"whole_word"`
}

// PersonEditWordFilterRequest adds a word filter, or changes one: what is
// left out of a change stays as it was.
type PersonEditWordFilterRequest struct {
	// The person's id: the viewer's own.
	ID int64 `param:"id" validate:"required,numeric"`
	// The filter's id, when one is changed.
	FilterID int64 `param:"filter_id"`
	// What it is called, up to 100 characters.
	Name *string `json:"name"`
	// Its words and phrases, 10 at most; given, they replace the ones it
	// had.
	Words *[]FilterWordRequest `json:"words"`
	// Where it applies: `feeds`, `notifications`, `threads`, `profiles`.
	Places *[]string `json:"places"`
	// What it does: `warn`, `blur` or `hide`.
	Action *string `json:"action"`
	// How long from now it lasts, in seconds: 1800, 3600, 21600, 43200,
	// 86400 or 604800; 0 for never.
	EndsIn *int64 `json:"ends_in"`
	// A post the new filter matches whatever it says, when one is added
	// from the post's menu; left out of a change.
	PostID int64 `json:"post_id"`
}

// PersonWordFilterPostRequest adds a post to a word filter, or takes one
// out.
type PersonWordFilterPostRequest struct {
	// The person's id: the viewer's own.
	ID int64 `param:"id" validate:"required,numeric"`
	// The filter's id among theirs.
	FilterID int64 `param:"filter_id" validate:"required,numeric"`
	// The post, in the path when one is taken out, in the body when one is
	// added.
	PostID int64 `param:"post_id" json:"post_id"`
}
