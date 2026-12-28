// Package deletion is a post's Delete: what its author's own does, for the
// gRPC handler and for the sweeper, which deletes old posts as their author
// asked (roadmap row 132 of anahita-web). One way, so that a post that goes
// by age goes exactly as one deleted by hand: from the fediverse and
// Bluesky too, its counts put right.
package deletion

import (
	"fmt"
	"log"
	"strings"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/event"
	"graph/data/repositories"
)

// Delete deletes a post as its author's Delete does. A reply that has been
// answered is emptied and kept, so that what was said under it still hangs
// from something; anything else goes with everything under it, a post with
// its whole thread. Its counts are put right and its lists of images go;
// the stored images are removed by whoever asked, or by the nightly file
// sweep.
//
// It is what went, the post first, each to be said to have gone with
// Published.
func Delete(repos *repositories.Repositories, node *entities.AnahitaNode, by int64) ([]*entities.AnahitaNode, error) {
	answered := false
	if node.RootID > 0 {
		var err error
		if answered, err = repos.Replies.HasReplies(node.ID); err != nil {
			return nil, err
		}
	}

	// What it cites, read while its edges are still there: they go with it.
	cited := CitedBy(repos, node.ID)

	gone := []*entities.AnahitaNode{node}
	var err error
	if answered {
		err = repos.Replies.Tombstone(node.ID, by)
	} else {
		var deleted []*entities.AnahitaNode
		if deleted, err = repos.Nodes.DeleteSubtree(node.ID); len(deleted) > 0 {
			gone = deleted
		}
	}
	if err != nil {
		return nil, err
	}

	Recount(repos, node, cited)

	ids := make([]int64, 0, len(gone))
	for _, each := range gone {
		ids = append(ids, each.ID)
	}
	if err := repos.PhotoFiles.DeleteForNodes(ids); err != nil {
		log.Printf("deleting the image lists of %v failed: %v", ids, err)
	}

	return gone, nil
}

// Recount puts the counts right once a post has gone, or been held: its
// thread's replies, the quotes of what it quoted, and the citers of what it
// cited.
func Recount(repos *repositories.Repositories, node *entities.AnahitaNode, cited []int64) {
	if node.RootID > 0 {
		if err := repos.Replies.Recount(node.RootID, node.ParentID); err != nil {
			log.Printf("counting the replies of %d failed: %v", node.RootID, err)
		}
	}

	// One quote fewer of what it quoted.
	if node.QuoteID > 0 {
		if err := repos.Quotes.Recount(node.QuoteID); err != nil {
			log.Printf("counting the quotes of %d failed: %v", node.QuoteID, err)
		}
	}

	// And one citer fewer, perhaps, of what it cited.
	RecountCited(repos, cited)
}

// CitedBy is what a post cites, or nothing when it cannot be read.
func CitedBy(repos *repositories.Repositories, citingID int64) []int64 {
	if repos.Citations == nil {
		return nil
	}
	cited, err := repos.Citations.CitedBy(citingID)
	if err != nil {
		log.Printf("reading what %d cites failed: %v", citingID, err)
		return nil
	}
	return cited
}

// RecountCited puts right the citation counts of what was cited.
func RecountCited(repos *repositories.Repositories, cited []int64) {
	if repos.Citations == nil || len(cited) == 0 {
		return
	}
	if err := repos.Citations.Recount(cited); err != nil {
		log.Printf("counting the citations of %v failed: %v", cited, err)
	}
}

// Published says of each node that it was deleted, one event each, which
// the activitypub and atproto services follow to take it back there too. A
// node read whole knows its owner; one read with its thread has only the
// owner's id and type, and owner is the post's, read whole, for when it
// has neither.
func Published(publisher *event.Publisher, gone []*entities.AnahitaNode, owner *entities.AnahitaNode, viewer *entities.Viewer) {
	for _, each := range gone {
		types := strings.Split(each.Type, ".")
		if len(types) < 4 || each.Service == "" {
			continue
		}
		targetID, targetType := each.OwnerID, each.OwnerType
		if each.Owner != nil {
			targetID, targetType = each.Owner.ID, each.Owner.Type
		}
		if targetID == 0 && owner != nil {
			targetID, targetType = owner.ID, owner.Type
		}
		entityName := types[3]
		srvName := strings.Split(each.Service, "-")[0]
		routingKey := fmt.Sprintf(event.EventFormatNodeMediumDeleted, srvName, entityName)
		payload := &event.EventPayload{
			Name:             routingKey,
			SourceService:    each.Service,
			SubjectID:        viewer.ID,
			SubjectType:      constants.NodeActorPersonEntityType,
			ObjectID:         each.ID,
			ObjectType:       each.Type,
			TargetID:         targetID,
			TargetType:       targetType,
			ViewerID:         viewer.ID,
			ViewerPersonType: viewer.PersonType,
		}
		publisher.Publish(payload, routingKey)
	}
}
