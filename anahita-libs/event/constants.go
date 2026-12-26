package event

const (
	AmqpConnCounts    = 15
	EventExchangeName = "anahita_events"
	QueueMessageTTL   = 86400000 // 1 day

	// Auth events
	EventFormatEntityUserRegister = "entity.auth-service.user.register.v1"

	// Node events
	// Node Format: node.<type>.<service>.<entity>.<action>.<version>
	// Edge Format: edge.<type>.<service>.<action>.<version>

	EventFormatNodeActorAdded   = "node.actor.%s.%s.added.v1"
	EventFormatNodeActorEdited  = "node.actor.%s.%s.edited.v1"
	EventFormatNodeActorDeleted = "node.actor.%s.%s.deleted.v1"

	// Purged is the second half of deletion, published by the sweeper once the
	// grace period has expired and the content is gone for good.
	//
	// Distinct from "deleted", which now means "scheduled": consumers react to
	// the two differently. Deleted revokes credentials but leaves the account
	// restorable; purged removes what is left of it and cannot be undone.
	EventFormatNodeActorPurged = "node.actor.%s.%s.purged.v1"

	// Restored is the third outcome of a deletion: the grace period ended in
	// the account coming back rather than being purged.
	//
	// A consumer that reacted to "deleted" needs this to undo whatever it did.
	// Without it the only way to notice a restore is to poll, and anything
	// that revoked access on the way down stays revoked on the way up.
	EventFormatNodeActorRestored = "node.actor.%s.%s.restored.v1"

	// The reversible switch and the permanent one. Consumers react
	// differently: disabled is temporary and enabled undoes it, while archived
	// is forever and nothing undoes it.
	EventFormatNodeActorArchived = "node.actor.%s.%s.archived.v1"
	EventFormatNodeActorDisabled = "node.actor.%s.%s.disabled.v1"
	EventFormatNodeActorEnabled  = "node.actor.%s.%s.enabled.v1"

	EventFormatNodeMediumAdded   = "node.medium.%s.%s.added.v1"
	EventFormatNodeMediumEdited  = "node.medium.%s.%s.edited.v1"
	EventFormatNodeMediumDeleted = "node.medium.%s.%s.deleted.v1"

	// The site's administrators gave a post a content warning (roadmap row
	// 122, phase 4): the subject is the administrator, the object the post,
	// the target its author. Not under node.medium., whose listeners take
	// any name but deleted for a post to send again.
	EventMediumWarned = "moderation.medium.warned.v1"

	// An administrator of the server made a decision that can be appealed
	// (roadmap row 158 of anahita-web; moderation.Appealable): the object
	// is the entry in the moderation log, of type moderation.EntryType; the
	// target what it was done to; the subject the person it was about; the
	// viewer the administrator. Whoever it was about is told, and the
	// person of an account disabled is sent an email.
	EventModerationDecided = "moderation.decided.v1"

	// An administrator answered an appeal of a decision (roadmap row 158 of
	// anahita-web): the object is the appeal, of type moderation.TargetAppeal;
	// the subject the person who appealed; the viewer the administrator;
	// ModerationID the decision. Whoever appealed is told, under the bell,
	// and by email when their account cannot be signed in to.
	EventAppealAnswered = "moderation.appeal.answered.v1"

	// A group's admins removed a post or a reply that somebody else wrote
	// in it, here or as a group of another server (roadmap row 158 of
	// anahita-web, item 9): the object is the removal, of type
	// moderation.GroupRemovalType; the subject the author; the target the
	// group, or the event; the viewer who removed it. Its author is told,
	// unless they turned removals off. Not a decision of the server, and not
	// appealed here.
	EventGroupPostRemoved = "moderation.group.removed.v1"

	// A profile's verified domain lapsed, its proof gone a week (roadmap row
	// 63 of anahita-web): subject, object and target are the profile, so
	// that it, or its admins, are told.
	EventDomainLapsed = "domain.lapsed.v1"

	// An import from Bluesky ended (atproto-service): a connected account's
	// followers there made followers here, or the accounts it follows there
	// followed here. Subject, object and target are the profile; the viewer
	// is whoever asked for it, who is told.
	EventBlueskyFollowersImported = "bluesky.followers.imported.v1"
	EventBlueskyFollowsImported   = "bluesky.follows.imported.v1"

	// Somebody in a chat of several mentioned somebody else in it
	// (message-service, roadmap row 123 of anahita-web): the subject is who
	// wrote, the object the chat, of type ChatObjectType, the target whoever
	// was mentioned. They are told who and where, never the words.
	EventChatMentioned = "message.chat.mentioned.v1"
	// Somebody read a chat of several to further than before: what told
	// them of being mentioned in it is read. The subject is them, the
	// object the chat.
	EventChatRead = "message.chat.read.v1"
	// Somebody left a chat of several, or was taken out of it: what told
	// them of being mentioned in it goes. The subject is them, the object
	// the chat.
	EventChatLeft = "message.chat.left.v1"
	// Somebody here wrote in a chat with people on other servers, or took
	// a message of theirs back (row 123, phase 2): activitypub-service
	// sends it to them, or a Delete. The subject is who wrote, the object
	// the chat, the target the message's id. Never the words, which
	// activitypub-service asks message-service for (servicecalls).
	EventChatSent           = "message.chat.sent.v1"
	EventChatMessageDeleted = "message.chat.deleted.v1"
	// Somebody here reacted to a message in such a chat, changed their
	// reaction or took it back: activitypub-service sends a Like, or the
	// Undo of the one before. The subject is who reacted, the object the
	// chat, the target the message. Never the emoji, which
	// activitypub-service asks message-service for.
	EventChatReacted = "message.chat.reacted.v1"

	EventFormatNodeRepostAdded   = "node.repost.repost.%s.added.v1"
	EventFormatNodeRepostDeleted = "node.repost.repost.%s.deleted.v1"

	// Edge events
	EventFormatEdgeVoteupAdded   = "edge.voteup.%s.added.v1"
	EventFormatEdgeVoteupDeleted = "edge.voteup.%s.deleted.v1"

	// A post names a profile (actor-service): the subject is who wrote
	// it, the object the post, the target the profile named.
	EventFormatEdgeMentionAdded = "edge.mention.%s.added.v1"
	// A post no longer naming a profile, after an edit.
	EventFormatEdgeMentionDeleted = "edge.mention.%s.deleted.v1"

	// A person in a picture or a video (actor-service, roadmap row 103):
	// the subject is the post's author, the object the post, the target
	// the person. Requested is a tag waiting for their approval, added one
	// made or approved, deleted one taken off by either of them.
	EventFormatEdgeTagRequested = "edge.tag.%s.requested.v1"
	EventFormatEdgeTagAdded     = "edge.tag.%s.added.v1"
	EventFormatEdgeTagDeleted   = "edge.tag.%s.deleted.v1"

	EventFormatEdgeFollowAdded   = "edge.follow.%s.added.v1"
	EventFormatEdgeFollowDeleted = "edge.follow.%s.deleted.v1"

	EventFormatEdgeFollowRequestAdded   = "edge.follow-request.%s.added.v1"
	EventFormatEdgeFollowRequestDeleted = "edge.follow-request.%s.deleted.v1"
	// Accepted, which also publishes Deleted (the request is gone) and
	// EdgeFollowAdded (the follow is made). This one is for telling whoever
	// asked.
	EventFormatEdgeFollowRequestAccepted = "edge.follow-request.%s.accepted.v1"
	// Declined: a profile on another server said no to a follow or a
	// request from here, which is taken away. Only for telling whoever
	// asked; the edge's going is published as Deleted.
	EventFormatEdgeFollowRequestDeclined = "edge.follow-request.%s.declined.v1"

	// Events, the kind people go to. In each the target is the event.
	//
	// Answered: the object is whoever said they are going. For whoever
	// looks after the event.
	// Changed, Cancelled, Reminded: one is published for each person to
	// tell, who is the object. The subject is whoever changed it or called
	// it off, and nobody for a reminder.
	EventFormatEventAnswered  = "event.%s.answered.v1"
	EventFormatEventChanged   = "event.%s.changed.v1"
	EventFormatEventCancelled = "event.%s.cancelled.v1"
	EventFormatEventReminded  = "event.%s.reminded.v1"
	// Saved: an event's own details (when, its zone, its places) written,
	// or the event called off; the object and the target are the event.
	// Once for each change, after the profile's own edit, for whatever
	// tells other servers of the event as it now is (roadmap row 200).
	EventFormatEventSaved = "event.%s.saved.v1"
	// Rsvp: an answer saved or taken back, whatever it is; the object is
	// whoever answered. For whatever tells another server of an answer to
	// its event (roadmap row 200).
	EventFormatEventRsvp = "event.%s.rsvp.v1"

	// Invitations to follow an actor. In each: the object is the person
	// invited, the target the actor, the owner whoever invited them, and
	// the subject whoever did this: the inviter, the invited, or whoever
	// took it back. Deleted is also what the sweep says of one that lapsed.
	EventFormatEdgeInviteAdded    = "edge.invite.%s.added.v1"
	EventFormatEdgeInviteAccepted = "edge.invite.%s.accepted.v1"
	EventFormatEdgeInviteDeclined = "edge.invite.%s.declined.v1"
	EventFormatEdgeInviteDeleted  = "edge.invite.%s.deleted.v1"

	EventFormatEdgeBlockAdded   = "edge.block.%s.added.v1"
	EventFormatEdgeBlockDeleted = "edge.block.%s.deleted.v1"

	// A reply hidden from its thread, or shown again. The object is the
	// reply, the target the post at the top of its thread.
	EventFormatEdgeHiddenReplyAdded   = "edge.hidden-reply.%s.added.v1"
	EventFormatEdgeHiddenReplyDeleted = "edge.hidden-reply.%s.deleted.v1"

	EventFormatEdgeSubscribeAdded   = "edge.subscribe.%s.added.v1"
	EventFormatEdgeSubscribeDeleted = "edge.subscribe.%s.deleted.v1"

	EventFormatEdgeAdminAdded   = "edge.admin.%s.added.v1"
	EventFormatEdgeAdminDeleted = "edge.admin.%s.deleted.v1"

	EventFormatEdgeLocationAdded   = "edge.location.%s.added.v1"
	EventFormatEdgeLocationDeleted = "edge.location.%s.deleted.v1"

	// A post put in a collection, and taken out (roadmap row 66), by
	// curation-service. The subject is whoever put it in, the object the
	// collection, the target the post and the owner its author.
	EventFormatEdgeItemAdded   = "edge.item.%s.added.v1"
	EventFormatEdgeItemDeleted = "edge.item.%s.deleted.v1"

	// A post somebody asked to put in a collection that is not theirs,
	// waiting for approval (roadmap row 66, decision 60), and the request
	// gone, approved, declined or withdrawn. The subject is whoever asked,
	// the object the collection, the target the post and the owner the
	// profile the collection is on.
	EventFormatEdgeItemRequestAdded   = "edge.item-request.%s.added.v1"
	EventFormatEdgeItemRequestDeleted = "edge.item-request.%s.deleted.v1"
)

// ChatObjectType is the object of what message-service tells of: a chat,
// kept there, and no node. Its id is a chat's, never a node's.
const ChatObjectType = "chat"

// ChatMessageObjectType is a message in a chat, as an event's target.
const ChatMessageObjectType = "message"
