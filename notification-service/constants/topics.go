package constants

// The kinds of thing a person may choose not to be told about (roadmap row
// 97, part 5), each some of the kinds of notification. Everything is on to
// begin with; one turned off is a row in notifications_off.
const (
	TopicLikes       = "likes"
	TopicReposts     = "reposts"
	TopicReplies     = "replies"
	TopicMentions    = "mentions"
	TopicFollows     = "follows"
	TopicPosts       = "posts"
	TopicEvents      = "events"
	TopicInvitations = "invitations"
	// A group's or an event's admins removing what the reader wrote in it
	// (roadmap row 158 of anahita-web, item 9).
	TopicRemovals = "removals"
	// Being mentioned in a chat (roadmap row 123 of anahita-web).
	TopicChats = "chats"
)

// Topics are all of them, in the order they are offered.
var Topics = []string{
	TopicLikes,
	TopicReposts,
	TopicReplies,
	TopicMentions,
	TopicFollows,
	TopicPosts,
	TopicEvents,
	TopicInvitations,
	TopicRemovals,
	TopicChats,
}

var topicOf = map[string]string{
	"voteup":                       TopicLikes,
	"repost_add":                   TopicReposts,
	"quote_add":                    TopicReposts,
	"collection_item_add":          TopicReposts,
	"collection_item_request":      TopicReposts,
	"reply_add":                    TopicReplies,
	"actor_mention":                TopicMentions,
	"actor_mention_reply":          TopicMentions,
	"profile_mention":              TopicMentions,
	"profile_mention_reply":        TopicMentions,
	"actor_tag_request":            TopicMentions,
	"actor_tag":                    TopicMentions,
	"actor_tag_accept":             TopicMentions,
	"actor_follow":                 TopicFollows,
	"actor_follow_request":         TopicFollows,
	"actor_follow_request_accept":  TopicFollows,
	"actor_follow_request_decline": TopicFollows,
	"actor_moved":                  TopicFollows,
	"actor_moved_asked":            TopicFollows,
	"note_add":                     TopicPosts,
	"article_add":                  TopicPosts,
	"photo_add":                    TopicPosts,
	"topic_add":                    TopicPosts,
	"video_add":                    TopicPosts,
	"audio_add":                    TopicPosts,
	"collection_add":               TopicPosts,
	"timeline_add":                 TopicPosts,
	"event_rsvp":                   TopicEvents,
	"event_changed":                TopicEvents,
	"event_cancelled":              TopicEvents,
	"event_reminder":               TopicEvents,
	"actor_invite":                 TopicInvitations,
	"actor_invite_accept":          TopicInvitations,
	"admin_add":                    TopicInvitations,
	"removed_by_group":             TopicRemovals,
	"chat_mention":                 TopicChats,
}

// TopicOf is the kind of thing a notification is about, or "" for one no
// choice turns off.
func TopicOf(notificationType string) string {
	return topicOf[notificationType]
}

// IsTopic says whether it is one of them.
func IsTopic(topic string) bool {
	for _, each := range Topics {
		if each == topic {
			return true
		}
	}
	return false
}
