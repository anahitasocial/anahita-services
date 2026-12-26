package handlers

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/event"
	"anahita-libs/proto/graphpb"
	"context"
	"errors"
	"fmt"
	"graph/data/repositories"
	"log"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// placeInThread makes a new post a reply to parent.
//
// The root is the parent's root, or the parent itself when the parent is a
// post at the top level. So every reply in a thread, at any depth, names the
// same root, and deciding who may see one is a single lookup.
//
// A reply has no audience of its own. Its access is left empty, which no
// gate admits by itself: a reply is only ever admitted through its root.
func placeInThread(node *entities.AnahitaNode, parent *entities.AnahitaNode) error {
	if parent == nil || parent.ID <= 0 {
		return errors.New("the post being answered does not exist")
	}

	// Only a post can be answered: not a profile, not a tag, and not one of
	// the old comments, which are not threaded.
	if !strings.HasPrefix(parent.Type, constants.NodeMediumPrefixEntityType) {
		return errors.New("only a post can be replied to")
	}

	// Nothing is added under a reply that has been removed.
	if parent.DeletedAt != nil {
		return errors.New("the post being answered has been removed")
	}

	node.ParentID = parent.ID
	node.ParentType = parent.Type
	node.RootID = parent.RootID
	if node.RootID <= 0 {
		node.RootID = parent.ID
	}
	node.Access = ""

	return nil
}

// Thread returns every reply under a post that the viewer may see, oldest
// first, with which of them are hidden.
//
// Whether the viewer may see the root at all is the caller's question, asked
// before this. The replies are still gated here by the root, so a caller that
// forgot would get nothing rather than everything.
func (h *mediumHandler) Thread(ctx context.Context, req *graphpb.MediumThreadRequest) (*graphpb.MediumThreadResponse, error) {
	if req.GetRootId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "a post is required")
	}

	viewer := entities.NewViewer()
	if req.Viewer != nil {
		viewer.ID = req.Viewer.Id
		viewer.PersonType = req.Viewer.PersonType
		viewer.Username = req.Viewer.Username
		viewer.Email = req.Viewer.Email
	}

	replies, err := h.env.Repos.Replies.Thread(req.RootId, viewer)
	if err != nil {
		log.Println(err)
		return nil, err
	}

	replies, err = h.withoutMuted(req.RootId, replies, viewer)
	if err != nil {
		log.Println(err)
		return nil, err
	}

	hidden, err := h.env.Repos.Replies.HiddenIDs(req.RootId)
	if err != nil {
		log.Println(err)
		return nil, err
	}

	decoratePosts(h.env, viewer.ID, replies, includes{Place: entities.FilterPlaceThreads})

	return &graphpb.MediumThreadResponse{
		Replies:   services.NodesToGrpc(replies),
		HiddenIds: hidden,
	}, nil
}

// HideReply hides a reply from its thread, or shows it again.
//
// Who may is the caller's to decide, as for every write here.
func (h *mediumHandler) HideReply(ctx context.Context, req *graphpb.ReplyHideRequest) (*graphpb.ReplyHideResponse, error) {
	reply, err := h.env.Repos.Nodes.Read(req.GetReplyId())
	if err != nil {
		return nil, err
	}
	if reply.RootID <= 0 {
		return nil, status.Error(codes.InvalidArgument, "only a reply can be hidden from a thread")
	}

	if err := h.env.Repos.Replies.EditHidden(reply.RootID, reply, req.Hidden, req.ViewerId); err != nil {
		log.Println(err)
		return nil, err
	}

	if err := h.env.Repos.Replies.Recount(reply.RootID, 0); err != nil {
		log.Printf("counting the replies of %d failed: %v", reply.RootID, err)
	}

	// Said on the bus, for whoever tells other servers: Bluesky keeps a
	// list of the replies hidden under a post.
	if h.env.Publisher != nil {
		format := event.EventFormatEdgeHiddenReplyDeleted
		if req.Hidden {
			format = event.EventFormatEdgeHiddenReplyAdded
		}
		routingKey := fmt.Sprintf(format, "medium")
		payload := &event.EventPayload{
			Name:          routingKey,
			SourceService: "graph-grpc-service",
			SubjectID:     req.ViewerId,
			SubjectType:   constants.NodeActorPersonEntityType,
			ObjectID:      reply.ID,
			ObjectType:    reply.Type,
			TargetID:      reply.RootID,
			ViewerID:      req.ViewerId,
		}
		go h.env.Publisher.Publish(payload, routingKey)
	}

	return &graphpb.ReplyHideResponse{Success: true}, nil
}

// DetachQuote takes the quoted post out of a note that quotes it, at the
// asking of that post's author. Who may ask is the calling service's to
// check; this records it and counts again.
func (h *mediumHandler) DetachQuote(ctx context.Context, req *graphpb.QuoteDetachRequest) (*graphpb.QuoteDetachResponse, error) {
	note, err := h.env.Repos.Nodes.Read(req.GetNoteId())
	if err != nil {
		return nil, err
	}
	if note.QuoteID <= 0 {
		return nil, status.Error(codes.InvalidArgument, "this note quotes nothing")
	}

	changed, err := h.env.Repos.Quotes.Detach(note.ID, req.GetViewerId())
	if err != nil {
		log.Println(err)
		return nil, err
	}

	if err := h.env.Repos.Quotes.Recount(note.QuoteID); err != nil {
		log.Printf("counting the quotes of %d failed: %v", note.QuoteID, err)
	}

	return &graphpb.QuoteDetachResponse{Success: changed}, nil
}

// EditPinned pins a post to the profile it is on, or takes the pin off. Who
// may is the calling service's to check. A profile has room for
// constants.MaxPinnedPosts; pinning past that moves the pin from the oldest.
func (h *mediumHandler) EditPinned(ctx context.Context, req *graphpb.PinEditRequest) (*graphpb.PinEditResponse, error) {
	node, err := h.env.Repos.Nodes.Read(req.GetNodeId())
	if err != nil {
		return nil, err
	}
	if node.RootID > 0 || !node.IsMedium() {
		return nil, status.Error(codes.InvalidArgument, "only a post can be pinned")
	}

	if req.GetPinned() {
		err = h.env.Repos.Pins.Pin(node.ID, node.OwnerID, req.GetViewerId())
	} else {
		err = h.env.Repos.Pins.Unpin(node.ID, req.GetViewerId())
	}
	if err != nil {
		log.Println(err)
		return nil, err
	}

	return &graphpb.PinEditResponse{Success: true}, nil
}

// BrowseQuotes returns the notes that quote a post and that the viewer may see.
func (h *mediumHandler) BrowseQuotes(ctx context.Context, req *graphpb.QuotesBrowseRequest) (*graphpb.QuotesBrowseResponse, error) {
	if req.GetQuotedId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "a post is required")
	}

	viewer := entities.NewViewer()
	if req.Viewer != nil {
		viewer.ID = req.Viewer.Id
		viewer.PersonType = req.Viewer.PersonType
		viewer.Username = req.Viewer.Username
		viewer.Email = req.Viewer.Email
	}

	limit := req.GetLimit()
	if limit == 0 || limit > repositories.QuotesLimit {
		limit = repositories.QuotesLimit
	}

	quotes, err := h.env.Repos.Quotes.Browse(req.GetQuotedId(), viewer, limit, 0)
	if err != nil {
		log.Println(err)
		return nil, err
	}

	decoratePosts(h.env, viewer.ID, quotes, includes{Place: entities.FilterPlaceThreads})

	return &graphpb.QuotesBrowseResponse{Quotes: services.NodesToGrpc(quotes)}, nil
}

// withoutMuted takes out of a thread what the viewer would rather not see:
// the replies of people they muted, and what is under them (roadmap row
// 133). Under a post by somebody they muted, nothing: they opened it. And,
// for anybody, a visitor too, the replies of people on a limited server
// whom the viewer does not follow (roadmap row 210), unless the post is by
// one of them: it was opened.
func (h *mediumHandler) withoutMuted(rootID int64, replies []*entities.AnahitaNode, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	if len(replies) == 0 {
		return replies, nil
	}

	root, err := h.env.Repos.Nodes.Read(rootID)
	if err != nil {
		return nil, err
	}

	authors := []int64{root.OwnerID, root.CreatedBy}
	for _, reply := range replies {
		authors = append(authors, reply.CreatedBy)
	}

	hidden := map[int64]bool{}
	if viewer.ID > 0 {
		muted, err := h.env.Repos.SocialgraphRel.MutedAmong(viewer.ID, authors)
		if err != nil {
			return nil, err
		}
		// A server the viewer blocked is as a muted person (roadmap row
		// 152): its replies go, and what is under them.
		blocked, err := h.env.Repos.ServerBlocks.Domains(viewer.ID)
		if err != nil {
			return nil, err
		}
		if !repositories.OnBlockedServer(root.OriginDomain, blocked) && !muted[root.OwnerID] && !muted[root.CreatedBy] {
			for _, reply := range replies {
				if repositories.OnBlockedServer(reply.OriginDomain, blocked) {
					muted[reply.CreatedBy] = true
				}
			}
			hidden = muted
		}
	}

	limited, err := h.env.Repos.SocialgraphRel.LimitedAmong(viewer.ID, authors)
	if err != nil {
		return nil, err
	}
	if !limited[root.OwnerID] && !limited[root.CreatedBy] {
		for id := range limited {
			hidden[id] = true
		}
	}

	return repositories.WithoutMuted(replies, hidden), nil
}
