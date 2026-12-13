package handlers

import (
	"log"
	"time"

	an_entities "anahita-libs/data/entities"
	"anahita-libs/wordfilters"
	"notification/data/entities"
)

// A reader's word filters on their notifications (roadmap row 211 of
// anahita-web): matched against the post each notification is about, the
// reply itself for a reply, never against the reader's own posts. One a
// Hide filter matches is left out; the rest carry what matched, to be
// folded or blurred. The descriptions of pictures are not read here, as
// they are in feeds: a notification shows a post's words alone.

// filterWords keeps the notifications the reader's filters do not hide,
// each marked with what matched, and says how many went.
func (h *notificationHandler) filterWords(notifications []*entities.Notification, nodes map[int64]*an_entities.AnahitaNode, viewer *an_entities.Viewer) ([]*entities.Notification, int) {
	if viewer == nil || viewer.ID <= 0 || h.Srv.ActorsGRPC == nil {
		return notifications, 0
	}
	filters, err := h.Srv.ActorsGRPC.ReadWordFilters(viewer.ID)
	if err != nil {
		log.Printf("reading the word filters of %d failed: %v", viewer.ID, err)
		return notifications, 0
	}
	set := wordfilters.For(filters, an_entities.FilterPlaceNotifications, time.Now())
	if set == nil {
		return notifications, 0
	}

	kept := notifications[:0]
	hidden := 0
	for _, notification := range notifications {
		post := aboutPost(notification, nodes)
		if post != nil && post.CreatedBy != viewer.ID && post.OwnerID != viewer.ID {
			notification.Filtered = set.Match(post.ID, wordfilters.Text(post, nil))
			if wordfilters.Hides(notification.Filtered) {
				hidden++
				continue
			}
		}
		kept = append(kept, notification)
	}
	return kept, hidden
}

// aboutPost is the post a notification is about: the reply for a reply,
// otherwise its object, when that is a post.
func aboutPost(notification *entities.Notification, nodes map[int64]*an_entities.AnahitaNode) *an_entities.AnahitaNode {
	if notification.CommentID > 0 {
		if reply, ok := nodes[notification.CommentID]; ok && reply.IsMedium() {
			return reply
		}
	}
	if notification.Object != nil && notification.Object.ID > 0 && notification.Object.IsMedium() {
		return notification.Object
	}
	return nil
}
