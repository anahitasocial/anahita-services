package handlers

import (
	"context"
	"log"
	"time"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/moderation"
	"anahita-libs/proto/graphpb"
	"graph/moderated"
)

// holds says whether deleting a post holds it instead (roadmap row 158 of
// anahita-web): when an administrator of the server deletes what is not
// theirs, as the moderation log counts it. A post deleted by its author,
// or in a group by its admins, goes at once.
func (h *mediumHandler) holds(viewer *graphpb.Viewer, node *entities.AnahitaNode) bool {
	if viewer == nil || node == nil || h.env.DB == nil || h.env.Repos == nil || h.env.Repos.HeldPosts == nil {
		return false
	}
	by := moderated.By{ID: viewer.Id, PersonType: viewer.PersonType}
	return by.Administrator() && moderated.Moderating(h.env.Repos, by.ID, node)
}

// hold turns a post off with its thread and keeps it until the time to
// appeal ends, APPEAL_DAYS, when the sweeper deletes it. Everything else is
// as for a delete: the decision is logged and told, the counts drop, and
// each node is said to have gone, so that other servers and Bluesky are
// sent the Delete at once. Its files stay, and its list of images, until it
// is swept.
//
// A reply that has been answered is held with the answers under it, which
// are hidden as long; only it is said to have gone, as when it is emptied,
// and the sweep empties it and shows its answers again (sweeper/held.go).
func (h *mediumHandler) hold(node *entities.AnahitaNode, by *graphpb.Viewer, viewer *entities.Viewer, cited []int64, answered bool) (*graphpb.MediumDeleteResponse, error) {
	decided := moderatedBy(h.env, by, node, moderation.PostDeleted, nil)
	until := time.Now().UTC().AddDate(0, 0, constants.AppealDays())

	held, err := h.env.Repos.HeldPosts.Hold(node.ID, decided, until)
	if err != nil {
		return nil, err
	}
	if len(held) == 0 || answered {
		held = []*entities.AnahitaNode{node}
	}

	h.recountGone(node, cited)

	go h.publishDeleted(held, node.Owner, viewer)

	return &graphpb.MediumDeleteResponse{Id: node.ID, Held: true}, nil
}

// recountGone puts the counts right once a post has gone, or been held:
// its thread's replies, the quotes of what it quoted, and the citers of
// what it cited.
func (h *mediumHandler) recountGone(node *entities.AnahitaNode, cited []int64) {
	if node.RootID > 0 {
		if err := h.env.Repos.Replies.Recount(node.RootID, node.ParentID); err != nil {
			log.Printf("counting the replies of %d failed: %v", node.RootID, err)
		}
	}

	// One quote fewer of what it quoted.
	if node.QuoteID > 0 {
		if err := h.env.Repos.Quotes.Recount(node.QuoteID); err != nil {
			log.Printf("counting the quotes of %d failed: %v", node.QuoteID, err)
		}
	}

	// And one citer fewer, perhaps, of what it cited.
	h.recount(cited)
}

// Release shows again a post an administrator deleted, with what it held,
// when an appeal of it is accepted (roadmap row 158 of anahita-web): on
// this server only, for other servers were sent the Delete. The counts
// come back. abuse-report-service alone calls it, having checked who
// accepts. True when it is shown now: released, or never held and there;
// false when it is gone.
func (h *mediumHandler) Release(ctx context.Context, req *graphpb.MediumReleaseRequest) (*graphpb.MediumReleaseResponse, error) {
	held, err := h.env.Repos.HeldPosts.Holds(req.Id)
	if err != nil {
		return nil, err
	}
	node, readErr := h.env.Repos.Nodes.Read(req.Id)
	live, _ := h.env.Repos.Nodes.Live(req.Id)
	there := readErr == nil && node != nil && node.ID != 0 && live
	if !held {
		return &graphpb.MediumReleaseResponse{Released: there && node.Enabled}, nil
	}
	if !there {
		return &graphpb.MediumReleaseResponse{Released: false}, nil
	}

	if err := h.env.Repos.HeldPosts.Release(req.Id, true); err != nil {
		return nil, err
	}
	h.recountGone(node, h.citedBy(node.ID))
	return &graphpb.MediumReleaseResponse{Released: true}, nil
}
