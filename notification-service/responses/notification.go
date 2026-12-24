package responses

import (
	an_entities "anahita-libs/data/entities"
	"anahita-libs/responses"
	"notification/data/entities"
	"time"
)

// Subject is who did what a notification tells of.
type Subject struct {
	// Its id.
	ID int64 `json:"id"`
	// What kind of thing it is.
	Type string `json:"type,omitempty"`
	// Its handle, or its short name.
	Alias string `json:"alias,omitempty"`
	// Its name, or its title.
	Name string `json:"name,omitempty"`
	// Their picture, in each size there is.
	Avatar map[string]responses.Image `json:"avatar_urls,omitempty"`
}

// Object is what was done: a post, a reply, a like.
type Object struct {
	// Its id.
	ID int64 `json:"id"`
	// What kind of thing it is.
	Type string `json:"type"`
	// The service it belongs to.
	Service string `json:"service,omitempty"`
	// A profile's name. Left out on a post, which has a title instead.
	Name string `json:"name,omitempty"`
	// A post's title, where it has one.
	Title string `json:"title,omitempty"`
	// Its handle, or its short name.
	Alias string `json:"alias,omitempty"`
	// A profile's description. Left out on a post, whose words are its
	// content.
	Body string `json:"body,omitempty"`
	// A post's words, as Markdown.
	Content string `json:"content,omitempty"`
	// A photo post's first picture, in each size there is.
	Portrait map[string]responses.Image `json:"portrait_urls,omitempty"`
}

// Target is what it was done to: the viewer's post, or the viewer.
type Target struct {
	// Its id.
	ID int64 `json:"id"`
	// What kind of thing it is.
	Type string `json:"type,omitempty"`
	// Its handle, or its short name.
	Alias string `json:"alias,omitempty"`
	// A profile's name. Left out on a post, which has a title instead.
	Name string `json:"name,omitempty"`
	// A post's title, where it has one.
	Title string `json:"title,omitempty"`
}

// Decision is what the server's administrators decided, that a
// notification of type `moderated` or `appeal_answered` tells of (roadmap row 158 of
// anahita-web). Who decided is not said.
type Decision struct {
	// Its id: the entry's in the moderation log.
	ID int64 `json:"id"`
	// What was decided: `post-deleted`, `warning-set`, `profile-disabled`,
	// `profile-deleted` or `profile-archived`.
	Action string `json:"action"`
	// What kind of thing it was done to.
	TargetType string `json:"target_type"`
	// Its id: a post given a warning is there still; one taken down is
	// not.
	TargetID int64 `json:"target_id,omitempty"`
	// What it was called then: a profile's handle, a post's title or its
	// opening words.
	TargetName string `json:"target_name,omitempty"`
	// Why, in the administrator's words, when they said.
	Reason string `json:"reason,omitempty"`
	// The server's rule it broke, when they chose one.
	Rule string `json:"rule,omitempty"`
	// When it was decided.
	CreatedAt time.Time `json:"created_at"`
	// Its appeal, once there is one: `open`, `accepted` or `rejected`.
	Appeal string `json:"appeal,omitempty"`
	// What the administrator said in answer to it.
	AppealNote string `json:"appeal_note,omitempty"`
}

// NotificationItem is something the viewer is told of.
type NotificationItem struct {
	// Its id.
	ID int64 `json:"id"`
	// What it tells of, as the event that made it is named.
	Type string `json:"type"`
	// The service that told it.
	Service     string `json:"service"`
	RecipientID int64  `json:"-"`
	// Who did it.
	Subject *Subject `json:"subject"`
	// What was done.
	Object *Object `json:"object"`
	// What it was done to.
	Target *Target `json:"target"`
	// The reply or the repost that holds what was done, where it is not the
	// object: the reply to answer, for a reply.
	CommentID int64 `json:"comment_id,omitempty"`
	// The reader's word filters that the post it is about matches, each
	// with the words of it the post has: folded, or its pictures blurred.
	// One a Hide filter matches is not sent (roadmap row 211 of
	// anahita-web).
	Filtered []an_entities.FilterMatch `json:"filtered,omitempty"`
	// The decision it tells of, for one of type `moderated` or
	// `appeal_answered`; its object is then the decision's entry, of type
	// `moderation-log`.
	Decision *Decision `json:"decision,omitempty"`
	// What a group's admins removed, for one of type `removed_by_group`;
	// its object is then the removal, of type `group-removal`, and its
	// target the group or the event.
	Removal *Removal `json:"removal,omitempty"`
	// When it was made.
	CreatedAt time.Time `json:"created_at"`
	// When it last changed: when it was read, for one.
	UpdatedAt time.Time `json:"updated_at"`
	// Whether the viewer has read it.
	IsRead bool `json:"is_read"`
	// Grouped with it (likes of one post, reposts of one post, follows of
	// one profile): every notification's id, this one's first. Reading or
	// deleting it is reading or deleting them all.
	IDs []int64 `json:"ids,omitempty"`
	// Whoever else did the same, newest first, at most two.
	Others []*Subject `json:"others,omitempty"`
	// How many more did it than are named.
	OthersCount int `json:"others_count,omitempty"`
	// What the viewer can do from it, now: `answer_request` (accept or
	// decline a request to follow that is still waiting), `follow` (they
	// do not follow whoever did it), `reply`. Left out when nothing.
	Actions []string `json:"actions,omitempty"`
}

// MarkedRead is how many notifications Mark all read marked.
type MarkedRead struct {
	// How many were unread, and are read now.
	Count int64 `json:"count"`
}

// UnreadCount is how many notifications the viewer has not read.
type UnreadCount struct {
	// How many.
	Count uint64 `json:"count"`
	// When the newest of all their notifications, read or not, was told:
	// changed, there is something new to fetch. Left out when they have none.
	NewestAt *time.Time `json:"newest_at,omitempty"`
}

type NotificationResponse struct{}

func (r *NotificationResponse) MapNotificationItem(item *entities.Notification) *NotificationItem {
	if item == nil {
		return nil
	}

	return &NotificationItem{
		ID:          item.ID,
		Type:        item.Type,
		Service:     item.Service,
		RecipientID: item.RecipientID,
		Subject:     r.MapSubject(item.Subject),
		Object:      r.MapObject(item.Object),
		Target:      r.MapTarget(item.Target),
		CommentID:   item.CommentID,
		Filtered:    item.Filtered,
		Decision:    mapDecision(item.Decision),
		Removal:     mapRemoval(item.Removal),
		CreatedAt:   item.CreatedAt,
		UpdatedAt:   item.UpdatedAt,
		IsRead:      item.IsRead,
		Actions:     item.Actions,
		IDs:         item.IDs,
		Others:      r.mapOthers(item.Others),
		OthersCount: item.OthersCount,
	}
}

func (r *NotificationResponse) mapOthers(others []*an_entities.AnahitaNode) []*Subject {
	if len(others) == 0 {
		return nil
	}
	out := make([]*Subject, 0, len(others))
	for _, other := range others {
		out = append(out, r.MapSubject(other))
	}
	return out
}

func (r *NotificationResponse) MapSubject(subject *an_entities.AnahitaNode) *Subject {
	if subject == nil {
		return nil
	}

	return &Subject{
		ID:    subject.ID,
		Type:  subject.Type,
		Alias: subject.Alias,
		Name:  subject.Name,
		Avatar: func() map[string]responses.Image {
			if subject.Avatar != nil {
				return responses.NewAvatar(subject.Avatar)
			}
			return nil
		}(),
	}
}

func (r *NotificationResponse) MapObject(object *an_entities.AnahitaNode) *Object {
	if object == nil {
		return nil
	}

	dto := &Object{
		ID:      object.ID,
		Type:    object.Type,
		Service: object.Service,
		Alias:   object.Alias,
		Portrait: func() map[string]responses.Image {
			if object.Portrait != nil {
				return responses.NewPortrait(object.Portrait)
			}
			return nil
		}(),
	}
	if responses.IsPost(object.Type) {
		dto.Title, dto.Content = object.Name, object.Body
	} else {
		dto.Name, dto.Body = object.Name, object.Body
	}
	return dto
}

func (r *NotificationResponse) MapTarget(target *an_entities.AnahitaNode) *Target {
	if target == nil {
		return nil
	}

	dto := &Target{
		ID:    target.ID,
		Type:  target.Type,
		Alias: target.Alias,
	}
	if responses.IsPost(target.Type) {
		dto.Title = target.Name
	} else {
		dto.Name = target.Name
	}
	return dto
}

func (r *NotificationResponse) MapNotificationItems(items []*entities.Notification) []*NotificationItem {
	var responseItems []*NotificationItem
	for _, item := range items {
		responseItems = append(responseItems, r.MapNotificationItem(item))
	}
	return responseItems
}

// TopicChoice is whether a person is told about one kind of thing.
type TopicChoice struct {
	// The kind of thing: likes, reposts, replies, mentions, follows, posts,
	// events or invitations.
	Topic string `json:"topic"`
	// Whether they are told about it.
	On bool `json:"on"`
}

// Settings are what a person is told about, every kind of thing in order.
type Settings struct {
	Topics []TopicChoice `json:"topics"`
}

// Removal is a group's admins having removed what the reader wrote in it
// (roadmap row 158 of anahita-web, item 9). Not appealed here.
type Removal struct {
	// Its id.
	ID int64 `json:"id"`
	// The post's opening words, as it was.
	TargetName string `json:"target_name,omitempty"`
	// Why, as a group of another server said it.
	Reason string `json:"reason,omitempty"`
	// When it was removed.
	CreatedAt time.Time `json:"created_at"`
}

func mapRemoval(removal *entities.GroupRemoval) *Removal {
	if removal == nil {
		return nil
	}
	return &Removal{
		ID:         removal.ID,
		TargetName: removal.TargetName,
		Reason:     removal.Reason,
		CreatedAt:  removal.CreatedAt,
	}
}

func mapDecision(decision *entities.Decision) *Decision {
	if decision == nil {
		return nil
	}
	return &Decision{
		ID:         decision.ID,
		Action:     decision.Action,
		TargetType: decision.TargetType,
		TargetID:   decision.TargetID,
		TargetName: decision.TargetName,
		Reason:     decision.Reason,
		Rule:       decision.Rule,
		CreatedAt:  decision.CreatedAt,
		Appeal:     decision.AppealStatus,
		AppealNote: decision.AppealNote,
	}
}
