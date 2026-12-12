package handlers

import (
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/permissions"
)

func TestAReplyUnderAChannelsPostIsTheChannels(t *testing.T) {
	channel := entities.NewAnahitaNode()
	channel.ID, channel.Type = 900, constants.NodeActorChannelEntityType
	root := entities.NewAnahitaNode()
	root.ID, root.OwnerID, root.Owner = 10, 900, channel

	viewer := entities.NewViewer()
	viewer.ID, viewer.Authenticated = 7, true
	thread := &permissions.ReplyAccessContext{Viewer: viewer, Root: root, RootOwnerViewerRel: &entities.ActorRelation{HasAdmin: true}}

	reply := entities.NewAnahitaNode()
	reply.Meta = []byte(`{"link_preview":{"url":"https://example.com"}}`)
	OwnReply(thread, reply, viewer)
	if reply.OwnerID != 900 || reply.OwnerType != constants.NodeActorChannelEntityType || reply.CreatedBy != 900 || reply.ModifiedBy != 7 {
		t.Errorf("the reply: owner %d (%s), author %d, changed by %d", reply.OwnerID, reply.OwnerType, reply.CreatedBy, reply.ModifiedBy)
	}
	if WrittenBy(reply.Meta) != 7 || len(reply.Meta) < 40 {
		t.Errorf("who wrote it is not kept beside what was there: %s", reply.Meta)
	}

	thread.RootOwnerViewerRel = &entities.ActorRelation{}
	theirs := entities.NewAnahitaNode()
	OwnReply(thread, theirs, viewer)
	if theirs.OwnerID != 7 || theirs.OwnerType != constants.NodeActorPersonEntityType || theirs.CreatedBy != 7 || WrittenBy(theirs.Meta) != 0 {
		t.Errorf("somebody else's reply: %+v", theirs)
	}
}

func TestAPostOnAChannelIsTheChannels(t *testing.T) {
	post := entities.NewAnahitaNode()
	post.OwnerID, post.OwnerType, post.CreatedBy = 900, constants.NodeActorChannelEntityType, 7
	post.Meta = []byte(`{"link_preview":{"url":"https://example.com"}}`)
	OwnPost(post, 7)
	if post.CreatedBy != 900 || post.ModifiedBy != 7 || WrittenBy(post.Meta) != 7 || len(post.Meta) < 40 {
		t.Errorf("the post: author %d, changed by %d, meta %s", post.CreatedBy, post.ModifiedBy, post.Meta)
	}

	mine := entities.NewAnahitaNode()
	mine.OwnerID, mine.OwnerType, mine.CreatedBy = 7, constants.NodeActorPersonEntityType, 7
	OwnPost(mine, 7)
	if mine.CreatedBy != 7 || WrittenBy(mine.Meta) != 0 {
		t.Errorf("a person's own post was changed: author %d, meta %s", mine.CreatedBy, mine.Meta)
	}

	reply := entities.NewAnahitaNode()
	reply.OwnerID, reply.OwnerType, reply.CreatedBy, reply.ParentID = 900, constants.NodeActorChannelEntityType, 900, 10
	OwnPost(reply, 7)
	if WrittenBy(reply.Meta) != 0 {
		t.Errorf("a reply is OwnReply's, not OwnPost's: %s", reply.Meta)
	}
}

// A draft made on a channel, a timeline, a collection, an article or a
// topic, stays its writer's until it is published: a draft is seen by its
// author alone, and made the channel's at once it was seen by nobody, the
// admin who had just made it included (banu.io, 2026-12-12: a timeline made
// on a channel answered 403 the moment its page opened).
func TestAChannelsDraftIsItsWritersUntilPublished(t *testing.T) {
	channel := entities.NewAnahitaNode()
	channel.ID, channel.Type, channel.Access = 900, constants.NodeActorChannelEntityType, constants.AnahitaAccessPublic

	draft := entities.NewAnahitaNode()
	draft.OwnerID, draft.OwnerType, draft.Owner = 900, constants.NodeActorChannelEntityType, channel
	draft.CreatedBy, draft.Access, draft.Draft = 7, constants.AnahitaAccessPublic, true
	OwnPost(draft, 7)
	if draft.CreatedBy != 7 || WrittenBy(draft.Meta) != 0 {
		t.Fatalf("the draft was made the channel's: author %d, meta %s", draft.CreatedBy, draft.Meta)
	}

	admin := entities.NewViewer()
	admin.ID, admin.Authenticated = 7, true
	other := entities.NewViewer()
	other.ID, other.Authenticated = 8, true
	asAdmin := &entities.ActorRelation{HasAdmin: true}
	perms := permissions.NewMediumPermissions()
	if ok, err := perms.CanRead(&permissions.MediumAccessContext{Viewer: admin, Medium: draft, OwnerViewerRel: asAdmin}); !ok {
		t.Errorf("the admin who made the draft may not read it: %v", err)
	}
	if ok, _ := perms.CanRead(&permissions.MediumAccessContext{Viewer: other, Medium: draft, OwnerViewerRel: asAdmin}); ok {
		t.Error("another admin of the channel may read somebody else's draft")
	}

	// Published, it is the channel's, written by the admin.
	draft.Draft = false
	OwnPost(draft, 7)
	if draft.CreatedBy != 900 || draft.ModifiedBy != 7 || WrittenBy(draft.Meta) != 7 {
		t.Errorf("published, the post: author %d, changed by %d, meta %s", draft.CreatedBy, draft.ModifiedBy, draft.Meta)
	}
}

func TestWhoWroteAChannelsPostIsShownToItsAdmins(t *testing.T) {
	post := entities.NewAnahitaNode()
	post.OwnerID, post.OwnerType = 900, constants.NodeActorChannelEntityType
	post.Meta = WithWrittenBy(nil, 7)

	admin := entities.NewViewer()
	admin.ID, admin.Authenticated = 7, true
	follower := entities.NewViewer()
	follower.ID, follower.Authenticated = 8, true

	if got := WriterShown(admin, post, &entities.ActorRelation{HasAdmin: true}); got != 7 {
		t.Errorf("the channel's admin is not shown who wrote it: %d", got)
	}
	if got := WriterShown(follower, post, &entities.ActorRelation{IsLeading: true}); got != 0 {
		t.Errorf("a follower is shown who wrote it: %d", got)
	}
	if got := WriterShown(entities.NewViewer(), post, nil); got != 0 {
		t.Errorf("somebody signed out is shown who wrote it: %d", got)
	}
	mine := entities.NewAnahitaNode()
	mine.OwnerID, mine.OwnerType = 7, constants.NodeActorPersonEntityType
	mine.Meta = WithWrittenBy(nil, 7)
	if got := WriterShown(admin, mine, &entities.ActorRelation{HasAdmin: true}); got != 0 {
		t.Errorf("a post not a channel's names a writer: %d", got)
	}
}
