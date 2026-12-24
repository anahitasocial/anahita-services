package handlers

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/moderation"
	"anahita-libs/proto/graphpb"
	"context"
	"errors"
	"graph/data/repositories"
	"graph/requests"
	"log"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type nodeHandler struct {
	graphpb.NodeServiceServer
	env *Env
}

func NewNodeHandler(env *Env) *nodeHandler {
	return &nodeHandler{
		env: env,
	}
}

// Browse
func (h *nodeHandler) Browse(ctx context.Context, req *graphpb.NodeBrowseRequest) (*graphpb.NodeBrowseResponse, error) {

	viewer := entities.NewViewer()
	viewer.ID = req.Viewer.Id
	viewer.PersonType = req.Viewer.PersonType
	viewer.Username = req.Viewer.Username
	viewer.Email = req.Viewer.Email

	gReq := requests.NewNodeRequest().Browse
	gReq.Viewer = viewer
	gReq.Types = FilterValidStrings(req.Types)
	gReq.OwnerIDs = FilterValidIDs(req.OwnerIds)
	gReq.OwnedByFollowed = req.OwnedByFollowed
	gReq.ParentIDs = FilterValidIDs(req.ParentIds)
	gReq.Search = req.Search
	gReq.NearbyLatitude = req.NearbyLatitude
	gReq.NearbyLongitude = req.NearbyLongitude
	gReq.NearbyRadius = req.NearbyRadius
	gReq.Offset = req.Offset
	gReq.Limit = req.Limit
	gReq.Ordering = req.Ordering
	gReq.OrderingDir = req.OrderingDir
	gReq.AccessCheck = req.AccessCheck

	nodes, err := h.env.Repos.Nodes.Browse(gReq)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeBrowseResponse{
		Nodes: services.NodesToGrpc(nodes),
	}, nil
}

// Read
func (h *nodeHandler) Read(ctx context.Context, req *graphpb.NodeReadRequest) (*graphpb.NodeReadResponse, error) {

	node, err := h.env.Repos.Nodes.Read(req.Id)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeReadResponse{
		Node: services.NodeToGrpc(node),
	}, nil
}

// ReadByAlias
func (h *nodeHandler) ReadByAlias(ctx context.Context, req *graphpb.NodeReadByAliasRequest) (*graphpb.NodeReadByAliasResponse, error) {

	gReq := requests.NewNodeRequest().ReadByAlias
	gReq.Alias = req.Alias
	gReq.NodeType = req.NodeType
	node, err := h.env.Repos.Nodes.ReadByAlias(gReq)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeReadByAliasResponse{
		Node: services.NodeToGrpc(node),
	}, nil
}

// ReadByUUID
func (h *nodeHandler) ReadByUUID(ctx context.Context, req *graphpb.NodeReadByUUIDRequest) (*graphpb.NodeReadByUUIDResponse, error) {
	if req.Uuid == "" {
		return &graphpb.NodeReadByUUIDResponse{}, nil
	}

	node, err := h.env.Repos.Nodes.ReadByUUID(req.Uuid)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeReadByUUIDResponse{
		Node: services.NodeToGrpc(node),
	}, nil
}

// ReadByURI
func (h *nodeHandler) ReadByURI(ctx context.Context, req *graphpb.NodeReadByURIRequest) (*graphpb.NodeReadByURIResponse, error) {
	node, err := h.env.Repos.Nodes.ReadByURI(req.Uri)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeReadByURIResponse{
		Node: services.NodeToGrpc(node),
	}, nil
}

// UpsertRemote
func (h *nodeHandler) UpsertRemote(ctx context.Context, req *graphpb.NodeUpsertRemoteRequest) (*graphpb.NodeUpsertRemoteResponse, error) {
	if req.Node == nil {
		return nil, status.Error(codes.InvalidArgument, "nothing to keep")
	}

	node, created, err := h.env.Repos.Nodes.UpsertRemote(ProtoNodeToAnahitaNode(req.Node))
	if err != nil {
		for _, refused := range []error{
			repositories.ErrRemoteURI, repositories.ErrRemoteDomain, repositories.ErrRemoteType,
			repositories.ErrRemoteAlias, repositories.ErrRemoteOwner, repositories.ErrRemoteAuthor, repositories.ErrRemoteMismatch,
			repositories.ErrRemoteEvent,
		} {
			if errors.Is(err, refused) {
				return nil, status.Error(codes.InvalidArgument, err.Error())
			}
		}
		return nil, err
	}

	return &graphpb.NodeUpsertRemoteResponse{
		Node:    services.NodeToGrpc(node),
		Created: created,
	}, nil
}

// DeleteRemote
func (h *nodeHandler) DeleteRemote(ctx context.Context, req *graphpb.NodeDeleteRemoteRequest) (*graphpb.NodeDeleteRemoteResponse, error) {
	deleted, err := h.env.Repos.Nodes.DeleteRemote(req.Uri, req.OwnerId)
	if err != nil {
		return nil, err
	}
	return &graphpb.NodeDeleteRemoteResponse{Deleted: deleted}, nil
}

// DeleteRemoteActor
func (h *nodeHandler) DeleteRemoteActor(ctx context.Context, req *graphpb.NodeDeleteRemoteActorRequest) (*graphpb.NodeDeleteRemoteActorResponse, error) {
	deleted, neighbours, err := h.env.Repos.Nodes.DeleteRemoteActor(req.Uri)
	if err != nil {
		return nil, err
	}

	// Whoever followed them, or was followed by them, has one fewer.
	for _, id := range neighbours {
		if err := h.env.Repos.SocialGraphCounts.EditLeaderCount(id); err != nil {
			log.Printf("counting who %d follows failed: %v", id, err)
		}
		if err := h.env.Repos.SocialGraphCounts.EditFollowerCount(id); err != nil {
			log.Printf("counting the followers of %d failed: %v", id, err)
		}
	}

	return &graphpb.NodeDeleteRemoteActorResponse{Deleted: deleted}, nil
}

// Edit
func (h *nodeHandler) Edit(ctx context.Context, req *graphpb.NodeEditRequest) (*graphpb.NodeEditResponse, error) {

	node := ProtoNodeToAnahitaNode(req.Node)
	node, err := h.env.Repos.Nodes.Edit(node)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeEditResponse{
		Node: services.NodeToGrpc(node),
	}, nil
}

// Add
func (h *nodeHandler) Add(ctx context.Context, req *graphpb.NodeAddRequest) (*graphpb.NodeAddResponse, error) {

	node := ProtoNodeToAnahitaNode(req.Node)
	node, err := h.env.Repos.Nodes.Add(node)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeAddResponse{
		Node: services.NodeToGrpc(node),
	}, nil
}

// Delete
//
// A hashtag or a location deleted by an administrator is in the moderation
// log, read before it goes so that its name is kept.
func (h *nodeHandler) Delete(ctx context.Context, req *graphpb.NodeDeleteRequest) (*graphpb.NodeDeleteResponse, error) {
	var (
		err    error
		node   *entities.AnahitaNode
		action string
	)
	if req.Viewer.GetId() > 0 {
		if node, err = h.env.Repos.Nodes.Read(req.Id); err == nil {
			action = tagDeleted[node.Type]
		}
	}

	success, err := h.env.Repos.Nodes.Delete(req.Id)
	if err != nil {
		return nil, err
	}
	if success && action != "" {
		moderatedBy(h.env, req.Viewer, node, action, nil)
	}

	return &graphpb.NodeDeleteResponse{
		Success: success,
	}, nil
}

// tagDeleted is the moderation log's action for deleting a tag of each kind.
var tagDeleted = map[string]string{
	constants.NodeBaseHashtagEntityType:  moderation.HashtagDeleted,
	constants.NodeBaseLocationEntityType: moderation.LocationDeleted,
}

// ClearFile takes an avatar or a cover off a node.
//
// Who may is decided by the caller, as for every write here: this service
// has no notion of a viewer's permissions.
func (h *nodeHandler) ClearFile(ctx context.Context, req *graphpb.NodeClearFileRequest) (*graphpb.NodeClearFileResponse, error) {

	success, err := h.env.Repos.Nodes.ClearFile(req.Id, req.Kind, req.ModifiedBy)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeClearFileResponse{
		Success: success,
	}, nil
}

// Count
func (h *nodeHandler) Count(ctx context.Context, req *graphpb.NodeCountRequest) (*graphpb.NodeCountResponse, error) {
	// var err error

	viewer := entities.NewViewer()
	viewer.ID = req.Viewer.Id
	viewer.PersonType = req.Viewer.PersonType
	viewer.Username = req.Viewer.Username
	viewer.Email = req.Viewer.Email

	gReq := requests.NewNodeRequest().Count
	gReq.Viewer = viewer
	gReq.Types = FilterValidStrings(req.Types)
	gReq.OwnerIDs = FilterValidIDs(req.OwnerIds)
	gReq.ParentIDs = FilterValidIDs(req.ParentIds)
	gReq.Search = req.Search
	gReq.NearbyLatitude = req.NearbyLatitude
	gReq.NearbyLongitude = req.NearbyLongitude
	gReq.NearbyRadius = req.NearbyRadius
	gReq.AccessCheck = req.AccessCheck

	total, err := h.env.Repos.Nodes.Count(gReq)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeCountResponse{
		Total: total,
	}, nil
}

// FilterVisible answers which of the given nodes the viewer may see.
func (h *nodeHandler) FilterVisible(ctx context.Context, req *graphpb.NodeFilterVisibleRequest) (*graphpb.NodeFilterVisibleResponse, error) {
	// No viewer is the anonymous viewer, who sees what is public.
	viewer := entities.NewViewer()
	if req.Viewer != nil {
		viewer.ID = req.Viewer.Id
		viewer.PersonType = req.Viewer.PersonType
		viewer.Username = req.Viewer.Username
		viewer.Email = req.Viewer.Email
	}

	ids, err := h.env.Repos.Nodes.FilterVisible(req.Ids, viewer)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeFilterVisibleResponse{Ids: ids}, nil
}

// BatchRead
func (h *nodeHandler) BatchRead(ctx context.Context, req *graphpb.NodeBatchReadRequest) (*graphpb.NodeBatchReadResponse, error) {

	gReq := requests.NewNodeRequest().BatchRead
	gReq.IDs = req.Ids
	gReq.Ordering = req.Ordering
	gReq.OrderingDir = req.OrderingDir

	nodes, err := h.env.Repos.Nodes.BatchRead(gReq)
	if err != nil {
		return nil, err
	}
	return &graphpb.NodeBatchReadResponse{
		Nodes: services.NodesToGrpc(nodes),
	}, nil
}

// BatchReadByAliases
func (h *nodeHandler) BatchReadByAliases(ctx context.Context, req *graphpb.NodeBatchReadByAliasesRequest) (*graphpb.NodeBatchReadByAliasesResponse, error) {

	gReq := requests.NewNodeRequest().BatchReadByAliases
	gReq.Aliases = req.Aliases
	gReq.NodeType = req.NodeType
	gReq.Ordering = req.Ordering
	gReq.OrderingDir = req.OrderingDir

	nodes, err := h.env.Repos.Nodes.BatchReadByAliases(gReq)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeBatchReadByAliasesResponse{
		Nodes: services.NodesToGrpc(nodes),
	}, nil
}

// BatchEdit
func (h *nodeHandler) BatchEdit(ctx context.Context, req *graphpb.NodeBatchEditRequest) (*graphpb.NodeBatchEditResponse, error) {
	var err error

	nodes := make([]*entities.AnahitaNode, len(req.Nodes))
	for i, n := range req.Nodes {
		nodes[i] = ProtoNodeToAnahitaNode(n)
	}

	nodes, err = h.env.Repos.Nodes.BatchEdit(nodes)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeBatchEditResponse{
		Nodes: services.NodesToGrpc(nodes),
	}, nil
}

// BatchAdd
func (h *nodeHandler) BatchAdd(ctx context.Context, req *graphpb.NodeBatchAddRequest) (*graphpb.NodeBatchAddResponse, error) {
	var err error

	nodes := make([]*entities.AnahitaNode, len(req.Nodes))
	for i, n := range req.Nodes {
		nodes[i] = ProtoNodeToAnahitaNode(n)
	}

	nodes, err = h.env.Repos.Nodes.BatchAdd(nodes)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeBatchAddResponse{
		Nodes: services.NodesToGrpc(nodes),
	}, err
}

// BatchDelete
func (h *nodeHandler) BatchDelete(ctx context.Context, req *graphpb.NodeBatchDeleteRequest) (*graphpb.NodeBatchDeleteResponse, error) {
	var err error

	success, err := h.env.Repos.Nodes.BatchDelete(req.Ids)
	if err != nil {
		return nil, err
	}

	return &graphpb.NodeBatchDeleteResponse{
		Success: success,
	}, nil
}

// BrowseMutualConnections
func (h *nodeHandler) BrowseMutualConnections(ctx context.Context, req *graphpb.BrowseMutualConnectionsRequest) (*graphpb.BrowseMutualConnectionsResponse, error) {

	viewer := entities.NewViewer()
	viewer.ID = req.Viewer.Id
	viewer.PersonType = req.Viewer.PersonType
	viewer.Username = req.Viewer.Username
	viewer.Email = req.Viewer.Email

	rReq := requests.NewNodeRequest().BrowseMutualConnections
	rReq.Viewer = viewer
	rReq.AccessCheck = req.AccessCheck

	nodes, err := h.env.Repos.Nodes.BrowseMutualConnections(rReq)
	if err != nil {
		return nil, err
	}

	return &graphpb.BrowseMutualConnectionsResponse{
		Nodes: services.NodesToGrpc(nodes),
	}, nil
}

// CountConnections
func (h *nodeHandler) CountConnections(ctx context.Context, req *graphpb.CountConnectionsRequest) (*graphpb.CountConnectionsResponse, error) {
	var err error

	viewer := entities.NewViewer()
	viewer.ID = req.Viewer.Id
	viewer.PersonType = req.Viewer.PersonType
	viewer.Username = req.Viewer.Username
	viewer.Email = req.Viewer.Email

	rReq := requests.NewNodeRequest().CountConnections

	total, err := h.env.Repos.Nodes.CountConnections(rReq)
	if err != nil {
		return nil, err
	}

	return &graphpb.CountConnectionsResponse{
		Total: total,
	}, nil
}

// ReadConnectionStats
func (h *nodeHandler) ReadConnectionStats(ctx context.Context, req *graphpb.ReadConnectionStatsRequest) (*graphpb.ReadConnectionStatsResponse, error) {
	var err error

	viewer := entities.NewViewer()
	viewer.ID = req.Viewer.Id
	viewer.PersonType = req.Viewer.PersonType
	viewer.Username = req.Viewer.Username
	viewer.Email = req.Viewer.Email

	gReq := requests.NewNodeRequest().ReadConnectionStats

	resp, err := h.env.Repos.Nodes.ReadConnectionStats(gReq)
	if err != nil {
		return nil, err
	}

	return &graphpb.ReadConnectionStatsResponse{
		FollowerCount:   resp.FollowerCount,
		LeaderCount:     resp.LeaderCount,
		SubscriberCount: resp.SubscriberCount,
		CommentCount:    resp.CommentCount,
		VoteUpCount:     resp.VoteUpCount,
		RepostCount:     resp.RepostCount,
		QuoteCount:      resp.QuoteCount,
	}, nil
}
