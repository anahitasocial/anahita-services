package handlers

import (
	"log"

	an_constants "anahita-libs/constants"
	an_entities "anahita-libs/data/entities"
	libs_services "anahita-libs/data/services"

	"notification/data/entities"
)

// What a reader can do from a notification (roadmap row 97, part 2), worked
// out as the list is read, from the graph as it is now, never from the row:
// a request answered since has nothing left to answer, and somebody
// followed since is not offered again.
const (
	// Accept or decline a request to follow that is still waiting.
	ActionAnswerRequest = "answer_request"
	// Follow whoever did it, when the reader does not.
	ActionFollow = "follow"
	// Answer it: a reply, a mention or a quote.
	ActionReply = "reply"
	// Accept or decline being tagged in a post, while the tag waits
	// (roadmap row 103).
	ActionAnswerTag = "answer_tag"
	// Approve or decline a post waiting to go in a collection, while it
	// waits (roadmap row 66, decision 60).
	ActionAnswerItem = "answer_item"
	// Stop being told of a profile's new posts, still following it
	// (roadmap row 146): the subscription to it ends.
	ActionNotifyOff = "notify_off"
)

// replyable are the kinds a reader can answer from where they read them.
// What tells of a new post on a profile one is subscribed to.
var postNews = map[string]bool{
	"note_add":    true,
	"article_add": true,
	"photo_add":   true,
	"topic_add":   true,
	"video_add":   true,
	"audio_add":   true,
	// A collection made on a profile one is subscribed to.
	"collection_add": true,
	"timeline_add":   true,
}

var replyable = map[string]bool{
	NotificationTypeReplyAdd:            true,
	NotificationTypeActorMention:        true,
	NotificationTypeActorMentionReply:   true,
	NotificationTypeProfileMention:      true,
	NotificationTypeProfileMentionReply: true,
	NotificationTypeQuoteAdd:            true,
}

// setActions gives each notification what its reader can do from it. One
// question to the graph for all the follows; one for each request, of
// which there are few. When the graph cannot be asked, a notification has
// no actions, and is shown all the same.
func (h *notificationHandler) setActions(items []*entities.Notification, viewer *an_entities.Viewer) {
	var followers []int64
	for _, item := range items {
		if item.Type == NotificationTypeActorFollow && item.Subject.ID > 0 && item.Subject.ID != viewer.ID {
			followers = append(followers, item.Subject.ID)
		}
	}
	var relations map[int64]*an_entities.ActorRelation
	if len(followers) > 0 {
		var err error
		relations, err = h.Srv.SocialgraphGRPC.Browse(followers, viewer.ID)
		if err != nil {
			log.Println("notifications: asking whom the viewer follows:", err)
		}
	}

	// The profiles whose new posts the reader is still told of: Turn off is
	// offered on those (roadmap row 146).
	var postedOn []int64
	for _, item := range items {
		if postNews[item.Type] && item.Target.ID > 0 {
			postedOn = append(postedOn, item.Target.ID)
		}
	}
	subscribed := map[int64]bool{}
	if len(postedOn) > 0 && h.Srv.SubscriptionsGRPC != nil {
		var err error
		if subscribed, err = h.Srv.SubscriptionsGRPC.IsSubscribedToMany(viewer.ID, postedOn); err != nil {
			log.Println("notifications: asking what the viewer is subscribed to:", err)
			subscribed = map[int64]bool{}
		}
	}

	for _, item := range items {
		switch {
		case postNews[item.Type]:
			if subscribed[item.Target.ID] {
				item.Actions = []string{ActionNotifyOff}
			}
		case replyable[item.Type]:
			item.Actions = []string{ActionReply}
		case item.Type == NotificationTypeActorFollow:
			// Followed by somebody the reader does not follow: + Follow. Not
			// on a line of several, which would not say whom.
			if len(item.Others) > 0 {
				continue
			}
			rel, known := relations[item.Subject.ID]
			if known && rel != nil && !rel.IsLeading {
				item.Actions = []string{ActionFollow}
			}
		case item.Type == NotificationTypeActorTagRequest:
			if h.tagWaiting(item.Target.ID, item.Object.ID) {
				item.Actions = []string{ActionAnswerTag}
			}
		case item.Type == NotificationTypeCollectionItemRequest:
			if h.itemWaiting(item.Object.ID, item.Target.ID) {
				item.Actions = []string{ActionAnswerItem}
			}
		case item.Type == NotificationTypeActorFollowRequest:
			// Still waiting: the asker has asked the profile (the viewer, or
			// a group or an event they administer) and has no answer yet.
			rel, err := h.Srv.SocialgraphGRPC.Read(item.Target.ID, item.Subject.ID)
			if err != nil {
				log.Println("notifications: asking whether a request is waiting:", err)
				continue
			}
			if rel != nil && rel.HasRequested {
				item.Actions = []string{ActionAnswerRequest}
			}
		}
	}
}

// tagWaiting is whether a person's tag in a post still waits for them.
func (h *notificationHandler) tagWaiting(personID, postID int64) bool {
	if h.Srv.GraphEdgeGRPC == nil {
		return false
	}
	req := libs_services.NewGraphEdgeRequest().BatchReadByFilters
	req.Types = []string{an_constants.EdgeTagPersonType}
	req.NodeAID = personID
	req.NodeBID = postID
	edges, err := h.Srv.GraphEdgeGRPC.BatchReadByFilters(req)
	if err != nil {
		log.Println("notifications: asking whether a tag is waiting:", err)
		return false
	}
	for _, edge := range edges {
		if edge.Meta == an_constants.TagPending {
			return true
		}
	}
	return false
}

// itemWaiting is whether a post still waits to go in a collection.
func (h *notificationHandler) itemWaiting(collectionID, postID int64) bool {
	if h.Srv.GraphEdgeGRPC == nil {
		return false
	}
	req := libs_services.NewGraphEdgeRequest().BatchReadByFilters
	req.Types = []string{an_constants.EdgeMediumItemRequestType}
	req.NodeAID = collectionID
	req.NodeBID = postID
	edges, err := h.Srv.GraphEdgeGRPC.BatchReadByFilters(req)
	if err != nil {
		log.Println("notifications: asking whether a post waits:", err)
		return false
	}
	return len(edges) > 0
}
