package permissions

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"encoding/json"
	"errors"
)

const (
	ErrMediumInsufficientScope = "insufficient scope"
)

type MediumPermissionsInterface interface {
	CanBrowse(viewer *entities.Viewer) (bool, error)
	CanRead(ctx *MediumAccessContext) (bool, error)
	CanEdit(ctx *MediumAccessContext) (bool, error)
	CanAdd(ctx *MediumAccessContext) (bool, error)
	CanDelete(ctx *MediumAccessContext) (bool, error)
	CanAdministrate(ctx *MediumAccessContext) (bool, error)
}

type MediumPermissions struct{}

func NewMediumPermissions() MediumPermissionsInterface {
	return &MediumPermissions{}
}

func (m *MediumPermissions) CanBrowse(viewer *entities.Viewer) (bool, error) {
	return true, nil
}

// CanRead returns true if the viewer is allowed to read the medium node
//
// TRUE CONDITIONS:
// 1. If the viewer is an admin or super admin
// 2. If the viewer is the same as the medium owner
// 3. If the viewer is the same as the medium author
// 4. If the medium access is public
// 5. If the medium access is registered and the viewer is logged in
// 6. If the medium access is followers and the viewer is following the owner, leading the owner, or is mutual with the owner, or admin of the owner
// 7. If the medium access is leaders and the viewer is leading the owner, is mutual with the owner, or admin of the owner
// 8. If the medium access is mutuals and the viewer is mutual with the owner, or admin of the owner
// 9. If the medium access is admins and the viewer is admin of the owner
// 10. If the medium access is myself and the viewer is the same as the medium owner
func (m *MediumPermissions) CanRead(ctx *MediumAccessContext) (bool, error) {
	// A draft, being written, to its author alone: not to its profile's
	// administrators, nor to the site's (the user, 2026-10-16).
	if draft, ok := ctx.Medium.(interface{ IsDraft() bool }); ok && draft.IsDraft() &&
		ctx.Viewer.ID != ctx.Medium.GetAuthorID() {
		return false, nil
	}

	if ctx.Viewer.IsAdmin() {
		return true, nil
	}

	if ctx.Viewer.ID == ctx.Medium.GetOwnerID() {
		return true, nil
	}

	actorPerm := NewActorPermissions()
	actorPermCtx := &ActorAccessContext{
		Viewer:         ctx.Viewer,
		Actor:          ctx.Medium.GetOwner(),
		ActorViewerRel: ctx.OwnerViewerRel,
	}
	ok, err := actorPerm.CanRead(actorPermCtx)
	if err != nil {
		return false, err
	}
	if ok {
		if ctx.Viewer.ID == ctx.Medium.GetAuthorID() {
			return true, nil
		}

		if ctx.Medium.GetAccess() == constants.AnahitaAccessPublic {
			return true, nil
		}

		if ctx.Medium.GetAccess() == constants.AnahitaAccessRegistered && ctx.Viewer.ID > 0 {
			return true, nil
		}

		if ctx.Medium.GetAccess() == constants.AnahitaAccessFollowers {
			if ctx.OwnerViewerRel.IsLeading || ctx.OwnerViewerRel.IsFollowing || ctx.OwnerViewerRel.IsMutual || ctx.OwnerViewerRel.HasAdmin {
				return true, nil
			}
		}

		if ctx.Medium.GetAccess() == constants.AnahitaAccessLeaders {
			if ctx.OwnerViewerRel.IsFollowing || ctx.OwnerViewerRel.IsMutual || ctx.OwnerViewerRel.HasAdmin {
				return true, nil
			}
		}

		if ctx.Medium.GetAccess() == constants.AnahitaAccessMutuals {
			if ctx.OwnerViewerRel.IsMutual || ctx.OwnerViewerRel.HasAdmin {
				return true, nil
			}
		}

		if ctx.Medium.GetAccess() == constants.AnahitaAccessAdmins {
			if ctx.OwnerViewerRel.HasAdmin {
				return true, nil
			}
		}

		if ctx.Medium.GetAccess() == constants.AnahitaAccessMyself {
			if ctx.Viewer.ID == ctx.Medium.GetOwnerID() {
				return true, nil
			}
		}
	}

	return false, errors.New("you are not allowed to read this medium node")
}

// IsChannelFeedItem says whether a post is one a channel made of its feed: its
// own post, not a reply under one, marked as from its feed when it was
// made (FromFeedMetaKey; the item's channel_feed_items row says the same).
// Nobody changes its words or narrows who sees it, its administrators
// included: it follows the site, which is where it is written
// (docs/channels.md). What its admins write as the channel is theirs to
// change. Deleting it, hiding replies under it, and who may reply or quote
// stay as for any post.
func IsChannelFeedItem(medium *entities.AnahitaNode) bool {
	return medium != nil && medium.OwnerType == constants.NodeActorChannelEntityType &&
		medium.RootID == 0 && medium.ParentID == 0 && FromFeed(medium.Meta)
}

// FromFeedMetaKey is where a channel's post made of an item of its feed is
// marked as such, by syndication-service's worker.
const FromFeedMetaKey = "from_feed"

// FromFeed says whether a post's meta marks it as made of a feed's item.
func FromFeed(meta json.RawMessage) bool {
	var fields map[string]json.RawMessage
	if len(meta) == 0 || json.Unmarshal(meta, &fields) != nil {
		return false
	}
	return string(fields[FromFeedMetaKey]) == "true"
}

// WithFromFeed marks a post as made of a feed's item, beside what its meta
// holds.
func WithFromFeed(meta json.RawMessage) json.RawMessage {
	fields := map[string]json.RawMessage{}
	if len(meta) > 0 {
		_ = json.Unmarshal(meta, &fields)
		if fields == nil {
			fields = map[string]json.RawMessage{}
		}
	}
	fields[FromFeedMetaKey] = json.RawMessage("true")
	out, err := json.Marshal(fields)
	if err != nil {
		return meta
	}
	return out
}

// ChannelFeedItemRefusal is why changing a channel's own post is refused.
const ChannelFeedItemRefusal = "follows_its_website"

// FromChatMetaKey marks a topic made of a chat's messages as the chat
// became a group, and a group made of a chat (anahita-web roadmap row 123,
// plans/done/direct-messages.md, Part 3, item 17).
const FromChatMetaKey = "from_chat"

// ChatArchiveRefusal is why changing who may see or answer a chat's kept
// messages, or who may see a group made of a chat, is refused.
const ChatArchiveRefusal = "kept_for_its_followers"

// FromChat says whether a node's meta marks it as made of a chat.
func FromChat(meta json.RawMessage) bool {
	var fields map[string]json.RawMessage
	if len(meta) == 0 || json.Unmarshal(meta, &fields) != nil {
		return false
	}
	return string(fields[FromChatMetaKey]) == "true"
}

// WithFromChat marks a node as made of a chat, beside what its meta holds.
func WithFromChat(meta json.RawMessage) json.RawMessage {
	fields := map[string]json.RawMessage{}
	if len(meta) > 0 {
		_ = json.Unmarshal(meta, &fields)
		if fields == nil {
			fields = map[string]json.RawMessage{}
		}
	}
	fields[FromChatMetaKey] = json.RawMessage("true")
	out, err := json.Marshal(fields)
	if err != nil {
		return meta
	}
	return out
}

// IsChatArchive says whether a post is the topic a chat's messages were
// kept as: seen by its group's followers alone, with no replies, and kept
// so, whoever asks, admins included.
func IsChatArchive(medium *entities.AnahitaNode) bool {
	return medium != nil && medium.RootID == 0 && medium.ParentID == 0 && FromChat(medium.Meta)
}

// CanEdit returns true if the viewer is allowed to edit the medium node
func (m *MediumPermissions) CanEdit(ctx *MediumAccessContext) (bool, error) {
	if !ctx.Viewer.HasScope(constants.OAuthScopeMediaWrite) {
		return false, errors.New(ErrMediumInsufficientScope)
	}

	// A post from another server is its author's to change, there. Nobody
	// here changes it, an administrator included; one may remove it.
	if ctx.Medium.IsRemote() {
		return false, errors.New("a post from another server is not edited here")
	}

	if ctx.Viewer.IsAdmin() {
		return true, nil
	}

	if ctx.Viewer.ID > 0 && ctx.Viewer.ID == ctx.Medium.GetOwnerID() {
		return true, nil
	}

	actorPerm := NewActorPermissions()
	actorPermCtx := &ActorAccessContext{
		Viewer:         ctx.Viewer,
		Actor:          ctx.Medium.GetOwner(),
		ActorViewerRel: ctx.OwnerViewerRel,
	}
	ok, err := actorPerm.CanRead(actorPermCtx)
	if ok {
		if ctx.OwnerViewerRel.HasAdmin {
			return true, nil
		}

		if ctx.Viewer.ID == ctx.Medium.GetAuthorID() {
			return true, nil
		}
	}

	if err != nil {
		return false, err
	}

	return false, errors.New("you are not allowed to edit this medium node")
}

// CanAdd returns true if the viewer is allowed to add a medium node
func (m *MediumPermissions) CanAdd(ctx *MediumAccessContext) (bool, error) {
	if !ctx.Viewer.HasScope(constants.OAuthScopeMediaWrite) {
		return false, errors.New(ErrMediumInsufficientScope)
	}

	// The rest is CanPostTo, which also answers the composers list the web
	// app is sent, so the two cannot disagree.
	return CanPostTo(ctx.Viewer, ctx.Medium.GetOwner(), ctx.OwnerViewerRel, ctx.Medium.GetService(), ctx.Medium.GetEntityName())
}

// CanDelete returns true if the viewer is allowed to delete the medium node
func (m *MediumPermissions) CanDelete(ctx *MediumAccessContext) (bool, error) {
	if !ctx.Viewer.HasScope(constants.OAuthScopeMediaWrite) {
		return false, errors.New(ErrMediumInsufficientScope)
	}

	if ctx.Viewer.IsAdmin() {
		return true, nil
	}

	if ctx.Viewer.ID > 0 && ctx.Viewer.ID == ctx.Medium.GetOwnerID() {
		return true, nil
	}

	actorPerm := NewActorPermissions()
	actorPermCtx := &ActorAccessContext{
		Viewer:         ctx.Viewer,
		Actor:          ctx.Medium.GetOwner(),
		ActorViewerRel: ctx.OwnerViewerRel,
	}
	ok, err := actorPerm.CanRead(actorPermCtx)
	if ok {
		if ctx.Viewer.ID == ctx.Medium.GetAuthorID() {
			return true, nil
		}

		if ctx.OwnerViewerRel.HasAdmin {
			return true, nil
		}
	}

	if err != nil {
		return false, err
	}

	return false, errors.New("you are not allowed to delete this medium node")
}

// CanAdministrate returns true if the viewer is allowed to administrate the medium node
func (m *MediumPermissions) CanAdministrate(ctx *MediumAccessContext) (bool, error) {
	if !ctx.Viewer.HasScope(constants.OAuthScopeMediaWrite) {
		return false, errors.New(ErrMediumInsufficientScope)
	}

	if ctx.Viewer.IsAdmin() {
		return true, nil
	}

	if ctx.Viewer.ID > 0 && ctx.Viewer.ID == ctx.Medium.GetOwnerID() {
		return true, nil
	}

	if ctx.OwnerViewerRel.HasAdmin {
		return true, nil
	}

	return false, errors.New("you are not allowed to administrate this medium node")
}
