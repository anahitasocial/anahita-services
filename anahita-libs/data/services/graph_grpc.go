package services

import (
	"anahita-libs/data/dtos"
	"anahita-libs/data/entities"
	"anahita-libs/proto/graphpb"
	"context"
	"log"
	"slices"
	"time"
)

type GraphGRPCConfigInterface interface {
	GetGraphServiceAddr() string
}

// GraphGRPCInterface is the interface for graph service
type GraphGRPCInterface interface {
	// BrowseNeighbours fetches neighboring nodes for a given node ID.
	BrowseNeighbours(req *GrapBrowseNeighboursRequest) ([]*entities.AnahitaNode, uint64, error)

	// BrowseConnectionNodes fetches nodes connected by a specific edge type.
	BrowseConnectionNodes(req *GraphBrowseConnectionNodesRequest) ([]*entities.AnahitaNode, uint64, error)

	// BrowseOrderedByDegree fetches nodes ordered by their degree.
	BrowseOrderedByDegree(req *GraphBrowseOrderedByDegreeRequest) ([]*entities.AnahitaNode, uint64, error)

	// ReadNeighbourhood fetches the neighborhood structure for a given node ID.
	ReadNeighbourhood(req *GraphReadNeighbourhoodRequest) (*dtos.ReadNeighbourhoodResp, error)

	// Traverse performs a graph traversal based on the provided request parameters.
	Traverse(req *GraphTraverseRequest) (*dtos.TraverseResponse, error)

	// ReadShortestPath finds the shortest path between two nodes in the graph.
	ReadShortestPath(req *GraphReadShortestPathRequest) (*dtos.ReadShortestPathResponse, error)

	// Trending
	Trending(req *GraphTrendingRequest) ([]*entities.AnahitaNode, error)
	// TrendingItems is Trending with how many profiles used each.
	TrendingItems(req *GraphTrendingRequest) ([]*TrendingItem, error)
	// ReadInstance is what the instance offers (roadmap row 139).
	ReadInstance() (*Offered, error)
	// ReadServerStats is what the server holds and handles, as the graph
	// last counted it (roadmap row 233 of anahita-web).
	ReadServerStats() (*ServerStats, error)
	// SuggestCollections is which of a profile's collections suit a post,
	// the best first (roadmap row 66).
	SuggestCollections(ownerID, postID int64, nodeType string, viewer *entities.Viewer, limit uint32) ([]int64, error)
}

// NewGraphGRPC creates a new graph service
func NewGraphGRPC(config GraphGRPCConfigInterface) GraphGRPCInterface {
	return &GraphGRPC{
		config: config,
	}
}

// GraphGRPC is the graph service
type GraphGRPC struct {
	config GraphGRPCConfigInterface
}

// GetClient returns the grpc client
// getClient returns the client, on the one connection to the service this
// process keeps (sharedConnection).
func (srv *GraphGRPC) getClient() (graphpb.GraphServiceClient, error) {
	conn, err := sharedConnection(srv.config.GetGraphServiceAddr())
	if err != nil {
		return nil, err
	}
	return graphpb.NewGraphServiceClient(conn), nil
}

// BrowseNeighbours fetches neighboring nodes for a given node ID.
func (srv *GraphGRPC) BrowseNeighbours(req *GrapBrowseNeighboursRequest) ([]*entities.AnahitaNode, uint64, error) {
	client, err := srv.getClient()
	if err != nil {
		return []*entities.AnahitaNode{}, 0, err
	}
	if client == nil {
		return []*entities.AnahitaNode{}, 0, nil
	}

	log.Println("sorting:", req.Ordering, req.OrderingDir)

	r, err := client.BrowseNeighbours(context.Background(), &graphpb.BrowseNeighboursRequest{
		NodeId:      req.NodeId,
		EdgeTypes:   req.EdgeTypes,
		Direction:   req.Direction,
		Offset:      req.Offset,
		Limit:       req.Limit,
		Ordering:    req.Ordering,
		OrderingDir: req.OrderingDir,
		Search:      req.Search,
		Viewer: &graphpb.Viewer{
			Id:         req.Viewer.ID,
			PersonType: req.Viewer.PersonType,
			Email:      req.Viewer.Email,
			Username:   req.Viewer.Username,
		},
		AccessCheck: req.AccessCheck,
	})
	if err != nil {
		return []*entities.AnahitaNode{}, 0, err
	}
	if r == nil {
		return []*entities.AnahitaNode{}, 0, nil
	}

	// log.Println("received neighbours:", r.Ids, r.Total)

	return grpcToGraphNodes(r.Nodes), r.Total, nil
}

// BrowseConnectionNodes fetches nodes connected by a specific edge type.
func (srv *GraphGRPC) BrowseConnectionNodes(req *GraphBrowseConnectionNodesRequest) ([]*entities.AnahitaNode, uint64, error) {
	client, err := srv.getClient()
	if err != nil {
		return []*entities.AnahitaNode{}, 0, err
	}
	if client == nil {
		return []*entities.AnahitaNode{}, 0, nil
	}

	r, err := client.BrowseConnectionNodes(context.Background(), &graphpb.BrowseConnectionNodesRequest{
		NodeId:       req.NodeId,
		EdgeType:     req.EdgeType,
		Direction:    req.Direction,
		Offset:       req.Offset,
		Limit:        req.Limit,
		Ordering:     req.Ordering,
		OrderingDir:  req.OrderingDir,
		Search:       req.Search,
		FollowedBy:   req.FollowedBy,
		NotFollowing: req.NotFollowing,
		NodeType:     req.NodeType,
		EdgeMeta:     req.EdgeMeta,
		EdgeMetaNot:  req.EdgeMetaNot,
		Viewer: &graphpb.Viewer{
			Id:         req.Viewer.ID,
			PersonType: req.Viewer.PersonType,
			Email:      req.Viewer.Email,
			Username:   req.Viewer.Username,
		},
		AccessCheck: req.AccessCheck,
		Place:       req.Place,
	})
	if err != nil {
		return []*entities.AnahitaNode{}, 0, err
	}
	if r == nil {
		return []*entities.AnahitaNode{}, 0, nil
	}

	return grpcToGraphNodes(r.Nodes), r.Total, nil
}

// BrowseOrderedByDegree fetches nodes ordered by their degree.
func (srv *GraphGRPC) BrowseOrderedByDegree(req *GraphBrowseOrderedByDegreeRequest) ([]*entities.AnahitaNode, uint64, error) {
	client, err := srv.getClient()
	if err != nil {
		return []*entities.AnahitaNode{}, 0, err
	}
	if client == nil {
		return []*entities.AnahitaNode{}, 0, nil
	}

	r, err := client.BrowseOrderedByDegree(context.Background(), &graphpb.BrowseOrderedByDegreeRequest{
		NodeType:    req.NodeType,
		EdgeTypes:   req.EdgeTypes,
		Direction:   req.Direction,
		Offset:      req.Offset,
		Limit:       req.Limit,
		OrderingDir: req.OrderingDir,
		Viewer: &graphpb.Viewer{
			Id:         req.Viewer.ID,
			PersonType: req.Viewer.PersonType,
			Email:      req.Viewer.Email,
			Username:   req.Viewer.Username,
		},
		AccessCheck: req.AccessCheck,
	})
	if err != nil {
		return []*entities.AnahitaNode{}, 0, err
	}
	if r == nil {
		return []*entities.AnahitaNode{}, 0, nil
	}

	return grpcToGraphNodes(r.Nodes), r.Total, nil
}

// ReadNeighbourhood fetches the neighborhood structure for a given node ID.
func (srv *GraphGRPC) ReadNeighbourhood(req *GraphReadNeighbourhoodRequest) (*dtos.ReadNeighbourhoodResp, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	r, err := client.ReadNeighbourhood(context.Background(), &graphpb.ReadNeighbourhoodRequest{
		NodeId:    req.NodeId,
		EdgeTypes: req.EdgeTypes,
		Depth:     req.Depth,
		Direction: req.Direction,
		Viewer: &graphpb.Viewer{
			Id:         req.Viewer.ID,
			PersonType: req.Viewer.PersonType,
			Email:      req.Viewer.Email,
			Username:   req.Viewer.Username,
		},
		AccessCheck: req.AccessCheck,
	})
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, nil
	}

	resp := &dtos.ReadNeighbourhoodResp{
		Center:     grpcToGraphNode(r.Center),
		Neighbours: []*entities.AnahitaNode{},
		Edges:      []*entities.AnahitaEdge{},
		CreatedAt:  time.Now(),
	}
	resp.Neighbours = grpcToGraphNodes(r.Neighbours)
	resp.Edges = grpcToGraphEdges(r.Edges)

	return resp, nil
}

// Traverse performs a graph traversal based on the provided request parameters.
func (srv *GraphGRPC) Traverse(req *GraphTraverseRequest) (*dtos.TraverseResponse, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	r, err := client.Traverse(context.Background(), &graphpb.TraverseRequest{
		StartNodeId: req.StartNodeId,
		EdgeTypes:   req.EdgeTypes,
		Direction:   req.Direction,
		MaxDepth:    req.MaxDepth,
		Strategy:    req.Strategy,
		Limit:       req.Limit,
	})
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, nil
	}

	resp := &dtos.TraverseResponse{
		Nodes:        []*entities.AnahitaNode{},
		Edges:        []*entities.AnahitaEdge{},
		CreatedAt:    time.Now(),
		DepthReached: r.DepthReached,
	}
	resp.Nodes = grpcToGraphNodes(r.Nodes)
	resp.Edges = grpcToGraphEdges(r.Edges)

	return resp, nil
}

// ReadShortestPath finds the shortest path between two nodes in the graph.
func (srv *GraphGRPC) ReadShortestPath(req *GraphReadShortestPathRequest) (*dtos.ReadShortestPathResponse, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	r, err := client.ReadShortestPath(context.Background(), &graphpb.ReadShortestPathRequest{
		StartNodeId: req.StartNodeId,
		EndNodeId:   req.EndNodeId,
		EdgeTypes:   req.EdgeTypes,
		Direction:   req.Direction,
		MaxDepth:    req.MaxDepth,
	})
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, nil
	}

	resp := &dtos.ReadShortestPathResponse{
		Nodes:     []*entities.AnahitaNode{},
		Edges:     []*entities.AnahitaEdge{},
		CreatedAt: time.Now(),
		Hops:      r.Hops,
		Found:     r.Found,
		Strategy:  r.Strategy,
	}
	resp.Nodes = grpcToGraphNodes(r.Nodes)
	resp.Edges = grpcToGraphEdges(r.Edges)

	return resp, nil
}

// TrendingItem is a tag that is trending, and how many profiles used it in
// the window.
type TrendingItem struct {
	Node     *entities.AnahitaNode
	Profiles uint64
}

// Trending is what is trending, without how many profiles.
func (srv *GraphGRPC) Trending(req *GraphTrendingRequest) ([]*entities.AnahitaNode, error) {
	items, err := srv.TrendingItems(req)
	nodes := make([]*entities.AnahitaNode, 0, len(items))
	for _, item := range items {
		nodes = append(nodes, item.Node)
	}
	return nodes, err
}

// TrendingItems implements GraphGRPCInterface.
func (srv *GraphGRPC) TrendingItems(req *GraphTrendingRequest) ([]*TrendingItem, error) {
	client, err := srv.getClient()
	if err != nil {
		return []*TrendingItem{}, err
	}
	if client == nil {
		return []*TrendingItem{}, nil
	}

	r, err := client.Trending(context.Background(), &graphpb.TrendingRequest{
		NodeType:   req.NodeType,
		EdgeTypes:  req.EdgeTypes,
		Direction:  req.Direction,
		TimeWindow: req.TimeWindow,
		Limit:      req.Limit,
		Viewer: &graphpb.Viewer{
			Id:         req.Viewer.ID,
			PersonType: req.Viewer.PersonType,
			Email:      req.Viewer.Email,
			Username:   req.Viewer.Username,
		},
		AccessCheck: req.AccessCheck,
	})
	if err != nil {
		return []*TrendingItem{}, err
	}
	if r == nil {
		return []*TrendingItem{}, nil
	}

	items := []*TrendingItem{}
	for _, node := range grpcToGraphNodes(r.Nodes) {
		items = append(items, &TrendingItem{Node: node, Profiles: r.GetProfiles()[node.ID]})
	}
	return items, nil
}

// Offered is what the instance offers (roadmap row 139,
// docs/instance-features.md): the kinds of profile that may be made, and of
// post that may be written, by their short names ("group", "article"). Nil
// is everything, as where the graph cannot be asked.
type Offered struct {
	Profiles []string
	Posts    []string
	// The services switched off, by name: "message-service".
	ServicesOff []string
}

// OffersService is whether a service is offered: not switched off.
func (o *Offered) OffersService(name string) bool {
	return o == nil || !slices.Contains(o.ServicesOff, name)
}

// OffersProfile is whether a kind of profile may be made: a person always.
func (o *Offered) OffersProfile(kind string) bool {
	return o == nil || kind == "person" || slices.Contains(o.Profiles, kind)
}

// OffersPost is whether a kind of post may be written.
func (o *Offered) OffersPost(kind string) bool {
	return o == nil || slices.Contains(o.Posts, kind)
}

// ReadInstance implements GraphGRPCInterface. With no graph to ask, nil:
// everything.
func (srv *GraphGRPC) ReadInstance() (*Offered, error) {
	client, err := srv.getClient()
	if err != nil || client == nil {
		return nil, err
	}
	r, err := client.ReadInstance(context.Background(), &graphpb.ReadInstanceRequest{})
	if err != nil {
		return nil, err
	}
	return &Offered{Profiles: r.GetProfiles(), Posts: r.GetPosts(), ServicesOff: r.GetServicesOff()}, nil
}

// ServerStats is what the server holds and handles (roadmap row 233 of
// anahita-web), for NodeInfo's metadata.stats. Local is this server's;
// Fediverse and Bluesky are those it keeps from other servers.
type ServerStats struct {
	PeopleLocal, PeopleFediverse, PeopleBluesky          uint64
	GroupsLocal, GroupsFediverse                         uint64
	EventsLocal, EventsFediverse                         uint64
	EventsComingUpLocal, EventsComingUpFediverse         uint64
	ActiveMonthLocal, ActiveMonthElsewhere               uint64
	Nodes, Edges                                         uint64
	LastMonthItems, LastMonthFediverse, LastMonthBluesky uint64
	// When it was counted; zero before the first count.
	CountedAt time.Time
}

// ReadServerStats implements GraphGRPCInterface. With no graph to ask, or
// before its first count, nil.
func (srv *GraphGRPC) ReadServerStats() (*ServerStats, error) {
	client, err := srv.getClient()
	if err != nil || client == nil {
		return nil, err
	}
	r, err := client.ReadServerStats(context.Background(), &graphpb.ReadServerStatsRequest{})
	if err != nil {
		return nil, err
	}
	if r.GetCountedAt() == 0 {
		return nil, nil
	}
	return &ServerStats{
		PeopleLocal:             r.GetPeopleLocal(),
		PeopleFediverse:         r.GetPeopleFediverse(),
		PeopleBluesky:           r.GetPeopleBluesky(),
		GroupsLocal:             r.GetGroupsLocal(),
		GroupsFediverse:         r.GetGroupsFediverse(),
		EventsLocal:             r.GetEventsLocal(),
		EventsFediverse:         r.GetEventsFediverse(),
		EventsComingUpLocal:     r.GetEventsComingUpLocal(),
		EventsComingUpFediverse: r.GetEventsComingUpFediverse(),
		ActiveMonthLocal:        r.GetActiveMonthLocal(),
		ActiveMonthElsewhere:    r.GetActiveMonthElsewhere(),
		Nodes:                   r.GetNodes(),
		Edges:                   r.GetEdges(),
		LastMonthItems:          r.GetLastMonthItems(),
		LastMonthFediverse:      r.GetLastMonthFediverse(),
		LastMonthBluesky:        r.GetLastMonthBluesky(),
		CountedAt:               time.Unix(r.GetCountedAt(), 0).UTC(),
	}, nil
}

// SuggestCollections implements GraphGRPCInterface. With no graph to ask,
// none.
func (srv *GraphGRPC) SuggestCollections(ownerID, postID int64, nodeType string, viewer *entities.Viewer, limit uint32) ([]int64, error) {
	client, err := srv.getClient()
	if err != nil || client == nil {
		return []int64{}, err
	}
	req := &graphpb.SuggestCollectionsRequest{OwnerId: ownerID, PostId: postID, Type: nodeType, Limit: limit}
	if viewer != nil {
		req.Viewer = &graphpb.Viewer{Id: viewer.ID, PersonType: viewer.PersonType, Authenticated: viewer.Authenticated}
	}
	r, err := client.SuggestCollections(context.Background(), req)
	if err != nil {
		return nil, err
	}
	return r.GetIds(), nil
}
