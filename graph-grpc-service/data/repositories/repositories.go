package repositories

import (
	"anahita-libs/federation"
	"database/sql"
)

func NewRepositories(db *sql.DB) *Repositories {
	// The servers limited, remembered as every service that federates
	// remembers them (roadmap row 210).
	limitedServers = federation.NewBlocks(db).Limited

	return &Repositories{
		ActorAdmins:        NewActorAdminRepo(db),
		NodeDeletionLogs:   NewNodeDeletionLogsRepo(db),
		Edges:              NewEdgesRepo(db),
		Events:             NewEventsRepo(db),
		FeedActor:          NewFeedActorRepo(db),
		FeedCustom:         NewFeedCustomRepo(db),
		FeedLeaders:        NewFeedLeadersRepo(db),
		Graph:              NewGraphRepo(db),
		Invites:            NewInvitesRepo(db),
		LikesRel:           NewLikesRelRepo(db),
		Nodes:              NewNodesRepo(db),
		PhotoFiles:         NewPhotoFilesRepo(db),
		HeldPosts:          NewHeldPostsRepo(db),
		GroupRemovals:      NewGroupRemovalsRepo(db),
		ServerStats:        NewServerStatsRepo(db),
		ProfileRules:       NewProfileRulesRepo(db),
		PublicAccess:       NewPublicAccessRepo(db),
		PurgeRequests:      NewPurgeRequestsRepo(db),
		Replies:            NewRepliesRepo(db),
		Quotes:             NewQuotesRepo(db),
		Citations:          NewCitationsRepo(db),
		ContentPreferences: NewContentPreferencesRepo(db),
		WordFilters:        NewWordFiltersRepo(db),
		OldPosts:           NewOldPostsRepo(db),
		Pins:               NewPinsRepo(db),
		Bookmarks:          NewBookmarksRepo(db),
		Reposts:            NewRepostsRepo(db),
		Search:             NewSearchRepo(db),
		HashtagSuggestions: NewHashtagSuggestionsRepo(db),
		// Collections that suit a post (roadmap row 66).
		CollectionSuggestions: NewCollectionSuggestionsRepo(db),
		SocialgraphRel:        NewSocialgraphRelRepo(db),
		ServerBlocks:          NewServerBlocksRepo(db),
		SocialGraphCounts:     NewSocialGraphCountsRepo(db),
		SubscriptionsRel:      NewSubscriptionsRelRepo(db),
		Tags:                  NewTagsRepo(db),
	}
}

type Repositories struct {
	ActorAdmins      ActorAdminRepoInterface
	NodeDeletionLogs NodeDeletionLogsRepoInterface
	Edges            EdgesRepoInterface
	Events           EventsRepoInterface
	FeedActor        FeedActorRepoInterface
	FeedCustom       FeedCustomRepoInterface
	FeedLeaders      FeedLeadersRepoInterface
	Graph            GraphRepoInterface
	Invites          InvitesRepoInterface
	LikesRel         LikesRelInterface
	Nodes            NodesRepoInterface
	PhotoFiles       PhotoFilesRepoInterface
	// HeldPosts are the posts an administrator deleted, kept until the time
	// to appeal ends (roadmap row 158 of anahita-web).
	HeldPosts HeldPostsRepoInterface
	// GroupRemovals are what a group's admins removed that somebody else
	// wrote in it, for telling its author (roadmap row 158, item 9).
	GroupRemovals GroupRemovalsRepoInterface
	// ServerStats counts what the server holds and handles, for NodeInfo
	// (roadmap row 233 of anahita-web).
	ServerStats        ServerStatsRepoInterface
	ProfileRules       ProfileRulesRepoInterface
	PublicAccess       PublicAccessRepoInterface
	PurgeRequests      PurgeRequestsRepoInterface
	Replies            RepliesRepoInterface
	Quotes             QuotesRepoInterface
	Citations          CitationsRepoInterface
	ContentPreferences ContentPreferencesRepoInterface
	WordFilters        WordFiltersRepoInterface
	OldPosts           OldPostsRepoInterface
	Pins               PinsRepoInterface
	Bookmarks          BookmarksRepoInterface
	Reposts            RepostsRepoInterface
	Search             SearchRepoInterface
	HashtagSuggestions HashtagSuggestionsRepoInterface
	// Which of a profile's collections suit a post (roadmap row 66).
	CollectionSuggestions CollectionSuggestionsRepoInterface
	SocialgraphRel        SocialgraphRelInterface
	// The servers each person blocked for themselves (roadmap row 152).
	ServerBlocks      ServerBlocksInterface
	SocialGraphCounts SocialGraphCountsInterface
	SubscriptionsRel  SubscriptionsRelInterface
	Tags              TagsRepoInterface
}
