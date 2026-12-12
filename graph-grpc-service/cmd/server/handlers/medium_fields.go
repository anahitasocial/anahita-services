package handlers

import (
	"encoding/json"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/proto/graphpb"
)

// What a caller may set on a post, in one place for creating and one for
// editing, as actor_fields.go is for actors.
//
// Both copy a list of fields, so a field left off the list is dropped
// without a word: the request succeeds and the column keeps what it had. A
// post's language did exactly that. It was accepted by the services, carried
// in the request, written by the repository, and never copied here, so every
// post was saved with none. The tests beside this file walk the lists, so
// the next field is covered by adding its name there.

// applyEditableMediumFields copies onto an existing post what an edit may
// change.
func applyEditableMediumFields(node *entities.AnahitaNode, req *graphpb.Node) {
	if node == nil || req == nil {
		return
	}

	node.Enabled = req.Enabled
	node.Access = req.Access
	node.Name = req.Name
	node.Alias = req.Alias
	node.Body = req.Body
	node.Filename = req.Filename
	node.CoverFilename = req.CoverFilename
	// Where its cover's subject is (roadmap row 136 of anahita-web).
	node.CoverFocalPoint = req.CoverFocalPoint
	node.Meta = json.RawMessage(req.Meta)
	node.ModifiedBy = req.ModifiedBy
	node.CommentStatus = req.CommentStatus
	node.ReplyAccess = req.ReplyAccess
	node.QuotePolicy = req.QuotePolicy
	// Whether it may be downloaded. An edit of anything else carries what
	// was read, and leaves it as it was.
	node.AllowDownload = req.AllowDownload
	// Its content warning, written whichever way it is, so that it can be
	// taken off; the services refuse an author's taking off a moderator's.
	node.Warning = req.Warning
	node.WarningText = req.WarningText
	node.WarningByModerator = req.WarningByModerator
	node.CommentCount = req.CommentCount
	// Kept as it is when the request carries none: the repository writes
	// it only when it is set.
	node.Language = req.Language
	// A draft is only ever published by an edit, never made one again: a
	// post that was announced cannot be taken back into being written.
	node.Draft = node.Draft && req.Draft
}

// newMediumFromRequest builds a new post: what an edit may change, and what
// is set once.
func newMediumFromRequest(req *graphpb.Node) *entities.AnahitaNode {
	node := entities.NewAnahitaNode()
	if req == nil {
		return node
	}

	applyEditableMediumFields(node, req)

	node.OwnerID = req.OwnerId
	node.OwnerType = req.OwnerType
	node.Type = req.Type
	node.Service = req.Service
	node.Mimetype = req.Mimetype
	node.CreatedBy = req.CreatedBy
	// What it quotes, which is said once and never changed.
	node.QuoteID = req.QuoteId
	// In its author's media library only, which is said once too: a post
	// once announced cannot be taken back into the library.
	node.LibraryOnly = req.LibraryOnly
	// Whether it is begun as a draft.
	node.Draft = req.Draft
	// When it was written, for a post a service brings from elsewhere; the
	// repository uses now when it says nothing or the future.
	if req.CreatedAt != nil {
		node.CreatedAt = req.CreatedAt.AsTime()
	}

	return node
}

// publishedAuthor is who a draft just published is by from now, or 0 for
// whoever wrote it still. A channel's draft is its writer's while it is
// written, so that they alone see it, and the channel's once published
// (handlers.OwnPost in anahita-libs): the one change of author an edit may
// make, and only to the profile the post is on.
func publishedAuthor(node *entities.AnahitaNode, asked int64) int64 {
	if asked <= 0 || asked == node.CreatedBy || asked != node.OwnerID ||
		node.OwnerType != constants.NodeActorChannelEntityType || node.ParentID > 0 {
		return 0
	}
	return asked
}
