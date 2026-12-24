package handlers

import (
	"log"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/event"
	"anahita-libs/moderation"
	"anahita-libs/proto/graphpb"
	"graph/data/repositories"
)

// A group's admins removing what somebody else wrote in it (roadmap row 158
// of anahita-web, item 9): its author is told, removed_by_group, naming the
// group, with the reason a group of another server gave. Not the server's
// decision: an administrator's, logged, is told as `moderated` instead.

// groupOf is the group or the event a post is in, or the one its thread is
// in, for a reply: nil when it is in neither, as a person's post is.
func (h *mediumHandler) groupOf(node *entities.AnahitaNode) *entities.AnahitaNode {
	owner := node.Owner
	if owner == nil && node.OwnerID > 0 {
		owner, _ = h.env.Repos.Nodes.Read(node.OwnerID)
	}
	if isGroupLike(owner) {
		return owner
	}
	if node.RootID <= 0 || node.RootID == node.ID {
		return nil
	}
	root, err := h.env.Repos.Nodes.Read(node.RootID)
	if err != nil || root == nil {
		return nil
	}
	return h.groupOf(root)
}

// isGroupLike says whether a profile is one whose admins look after what
// others write in it: a group or an event, here or elsewhere.
func isGroupLike(profile *entities.AnahitaNode) bool {
	return profile != nil && profile.ID > 0 && profile.IsActor() && !profile.IsPerson()
}

// removedByGroup tells the author of what a group's admins removed: when
// the remover is one of its admins here, or the group itself, from another
// server, and not its author. Called once the post is gone, and only when
// no administrator's decision was logged for it.
func (h *mediumHandler) removedByGroup(by *graphpb.Viewer, node *entities.AnahitaNode) {
	if by == nil || by.Id <= 0 || node == nil || node.CreatedBy <= 0 || node.CreatedBy == by.Id ||
		h.env.Repos.GroupRemovals == nil {
		return
	}
	group := h.groupOf(node)
	if group == nil {
		return
	}
	if by.Id != group.ID {
		admin, err := h.env.Repos.Edges.Exists(&entities.AnahitaEdge{
			Type:    constants.EdgeActorAdminEntityType,
			NodeAID: by.Id,
			NodeBID: group.ID,
		})
		if err != nil || !admin {
			return
		}
	}
	author, err := h.env.Repos.Nodes.Read(node.CreatedBy)
	if err != nil || author == nil || !author.IsPerson() || author.IsRemote() {
		// Somebody on another server is told by their own.
		return
	}

	id, err := h.env.Repos.GroupRemovals.Add(repositories.GroupRemoval{
		NodeID:     node.ID,
		GroupID:    group.ID,
		AuthorID:   author.ID,
		RemovedBy:  by.Id,
		TargetName: moderation.ShortNameOf(node),
		Reason:     moderation.CutReason(by.GetModerationReason()),
	})
	if err != nil {
		log.Printf("keeping the removal of %d from %d failed: %v", node.ID, group.ID, err)
		return
	}
	if h.env.Publisher == nil {
		return
	}
	source := node.Service
	if source == "" {
		source = "graph-grpc-service"
	}
	h.env.Publisher.Publish(&event.EventPayload{
		Name:             event.EventGroupPostRemoved,
		SourceService:    source,
		SubjectID:        author.ID,
		SubjectType:      author.Type,
		ObjectID:         id,
		ObjectType:       moderation.GroupRemovalType,
		TargetID:         group.ID,
		TargetType:       group.Type,
		ViewerID:         by.Id,
		ViewerPersonType: by.PersonType,
	}, event.EventGroupPostRemoved)
}
