package services

import (
	"anahita-libs/data/entities"
	"anahita-libs/proto/graphpb"
	"encoding/json"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// rawJSON carries a JSON column across the gRPC boundary, where a NULL column
// arrives as an empty string.
//
// The conversion has to go to nil rather than to json.RawMessage(""), because
// the two do not marshal alike: nil writes "null", while a non-nil zero-length
// slice writes nothing at all and fails the entire enclosing document with
// "unexpected end of JSON input". Handlers that serialise a node directly —
// follow, unfollow, block — answered 500 for every actor with no features row,
// which is nearly all of them.
func rawJSON(s string) json.RawMessage {
	if s == "" {
		return nil
	}
	return json.RawMessage(s)
}

func grpcToGraphNodes(nodes []*graphpb.Node) []*entities.AnahitaNode {
	if nodes == nil {
		return nil
	}

	result := make([]*entities.AnahitaNode, 0, len(nodes))
	for _, n := range nodes {
		result = append(result, grpcToGraphNode(n))
	}
	return result
}

func grpcToGraphNode(m *graphpb.Node) *entities.AnahitaNode {
	if m == nil {
		return nil
	}

	n := entities.NewAnahitaNode()

	// Basic fields
	n.ID = m.Id
	n.UUID = m.Uuid
	n.URI = m.Uri
	n.OriginDomain = m.OriginDomain
	n.Type = m.Type
	n.Service = m.Service
	n.Enabled = m.Enabled
	n.Access = m.Access
	n.GraphAccess = m.GraphAccess
	n.SearchEngines = m.SearchEngines
	n.Discoverable = m.Discoverable
	n.Unlisted = m.Unlisted
	n.CameraDetails = m.CameraDetails
	n.Name = m.Name
	n.Alias = m.Alias
	n.Body = m.Body
	n.CoverFilename = m.CoverFilename
	n.Filename = m.Filename
	n.AvatarFilename = m.AvatarFilename
	n.AvatarFocalPoint = m.AvatarFocalPoint
	n.CoverFocalPoint = m.CoverFocalPoint
	n.RootID = m.RootId
	n.ReplyAccess = m.ReplyAccess
	n.QuotePolicy = m.QuotePolicy
	n.QuoteID = m.QuoteId
	n.QuoteDetached = m.QuoteDetached
	n.Meta = rawJSON(m.Meta)
	n.EdgeCount = m.EdgeCount

	// Only when the actor is actually scheduled for deletion. The proto field
	// is absent otherwise, and an absent timestamp must stay nil rather than
	// becoming the epoch, which reads as "deleted long ago".
	if m.DeletedAt != nil {
		deletedAt := m.DeletedAt.AsTime()
		n.DeletedAt = &deletedAt
	}

	// Likewise for featuring: absent means not featured, never the epoch.
	if m.FeaturedAt != nil {
		featuredAt := m.FeaturedAt.AsTime()
		n.FeaturedAt = &featuredAt
	}

	// Time fields
	if m.CreatedAt != nil {
		n.CreatedAt = m.CreatedAt.AsTime()
	}
	if m.UpdatedAt != nil {
		n.UpdatedAt = m.UpdatedAt.AsTime()
	}
	if m.StartsAt != nil {
		n.StartsAt = m.StartsAt.AsTime()
	}
	if m.EndsAt != nil {
		n.EndsAt = m.EndsAt.AsTime()
	}

	// Counts and social fields
	n.FollowerCount = m.FollowerCount
	n.LeaderCount = m.LeaderCount
	n.SubscriberCount = m.SubscriberCount
	n.RepostCount = m.RepostCount
	n.QuoteCount = m.QuoteCount
	n.CommentStatus = m.CommentStatus
	n.CommentCount = m.CommentCount
	n.LikesCount = m.LikesCount

	// Viewer interaction flags
	n.IsLikedByViewer = m.IsLikedByViewer
	n.IsSavedByViewer = m.IsSavedByViewer
	n.Restricted = m.Restricted
	n.IsFollowRequestedByViewer = m.IsFollowRequestedByViewer
	n.IsSubscribedByViewer = m.IsSubscribedByViewer
	n.IsRepostedByViewer = m.IsRepostedByViewer
	n.IsFollowingViewer = m.IsFollowingViewer
	n.IsLeadingViewer = m.IsLeadingViewer
	n.IsAdminedByViewer = m.IsAdminedByViewer
	n.IsBlockedByViewer = m.IsBlockedByViewer

	// Additional fields
	n.OwnerType = m.OwnerType
	n.OwnerID = m.OwnerId
	n.Verified = m.Verified
	n.VerifiedDomain = m.VerifiedDomain
	n.WebsiteURL = m.WebsiteUrl
	n.PersonType = m.PersonType
	n.PersonPronouns = m.PersonPronouns
	n.Pinned = m.Pinned
	n.ViewCount = m.ViewCount
	n.ParentID = m.ParentId
	n.ParentType = m.ParentType
	n.AllowFollowRequest = m.AllowFollowRequest
	n.ShowRepostsOnProfile = m.ShowRepostsOnProfile
	n.AllowDownload = m.AllowDownload
	n.Warning = m.Warning
	n.WarningText = m.WarningText
	n.WarningByModerator = m.WarningByModerator
	n.LibraryOnly = m.LibraryOnly
	n.Draft = m.Draft
	n.CitationCount = m.CitationCount
	n.CreatedBy = m.CreatedBy
	n.ModifiedBy = m.ModifiedBy
	n.Mimetype = m.Mimetype
	n.Language = m.Language

	// Geo fields
	n.GeoLatitude = m.GeoLatitude
	n.GeoLongitude = m.GeoLongitude
	n.GeoAddress = m.GeoAddress
	n.GeoCity = m.GeoCity
	n.GeoStateProvince = m.GeoStateProvince
	n.GeoCountry = m.GeoCountry
	n.GeoPostalcode = m.GeoPostalcode

	// Raw features
	n.FeaturesRaw = rawJSON(m.FeaturesRaw)

	nodeFeatures := make([]*entities.AnahitaNodeFeature, 0, len(m.Features))
	for _, af := range m.Features {
		nodeTypes := af.NodeTypes
		if nodeTypes == nil {
			nodeTypes = []string{}
		}

		composers := af.Composers
		if composers == nil {
			composers = []string{}
		}

		addPermissions := make([]entities.AnahitaNodeAddPermission, 0, len(af.AddPermissions))
		for _, ap := range af.AddPermissions {
			addPermissions = append(addPermissions, entities.AnahitaNodeAddPermission{
				Entity: ap.Entity,
				Access: ap.Access,
			})
		}

		nodeFeatures = append(nodeFeatures, &entities.AnahitaNodeFeature{
			Service:        af.Service,
			NodeTypes:      nodeTypes,
			Composers:      composers,
			Optional:       af.Optional,
			Enabled:        af.Enabled,
			AddPermissions: addPermissions,
			Ordering:       af.Ordering,
		})
	}
	n.Features = nodeFeatures

	// --- Owner ---
	if m.Owner != nil {
		n.Owner = grpcToGraphNode(m.Owner)
	}

	// --- Parent ---
	if m.Parent != nil {
		n.Parent = grpcToGraphNode(m.Parent)
	}

	// --- Parent Owner ---
	if m.Parent != nil && m.Parent.Owner != nil {
		n.Parent.Owner = grpcToGraphNode(m.Parent.Owner)
	}

	// --- Author ---
	if m.Author != nil {
		n.Author = grpcToGraphNode(m.Author)
	}

	// --- Editor ---
	if m.Editor != nil {
		n.Editor = grpcToGraphNode(m.Editor)
	}

	// --- Derived assets ---
	if n.AvatarFilename != "" {
		n.GetAvatars()
	}
	if n.Filename != "" {
		n.GetPortraits()
	}
	if n.CoverFilename != "" {
		n.GetCovers()
	}

	n.GetHashtags()
	n.GetMentions()

	if n.Owner != nil && n.Owner.ID != 0 {
		n.Owner.GetAvatars()
	}
	if n.Parent != nil && n.Parent.Owner != nil && n.Parent.Owner.ID != 0 {
		n.Parent.Owner.GetAvatars()
	}
	if n.Parent != nil && n.Parent.Author != nil && n.Parent.Author.ID != 0 {
		n.Parent.Author.GetAvatars()
	}
	if n.Parent != nil && n.Parent.Filename != "" {
		n.Parent.GetPortraits()
	}
	if n.Parent != nil && n.Parent.CoverFilename != "" {
		n.Parent.GetCovers()
	}
	if n.Author != nil && n.Author.ID != 0 {
		n.Author.GetAvatars()
	}
	if n.Editor != nil && n.Editor.ID != 0 {
		n.Editor.GetAvatars()
	}

	n.ThreadCount = m.ThreadCount
	if m.ThreadNext != nil {
		n.ThreadNext = grpcToGraphNode(m.ThreadNext)
	}

	n.Tags = postTagsFromGrpc(m.Tags)
	n.Filtered = filterMatchesFromGrpc(m.Filtered)

	return n
}

// NodesToGrpc is NodeToGrpc for a list.
func NodesToGrpc(nodes []*entities.AnahitaNode) []*graphpb.Node {
	grpcNodes := make([]*graphpb.Node, 0, len(nodes))
	for _, node := range nodes {
		grpcNodes = append(grpcNodes, NodeToGrpc(node))
	}
	return grpcNodes
}

// NodeToGrpc is a node as it crosses to or from graph-grpc-service: the one
// converter both sides use, so that what one sends the other is sent too
// (roadmap row 170: there were two, and they had drifted, one never sending
// the UUID, the other whether the viewer has blocked them).
//
// Left out on purpose, and named in the test that guards the rest
// (TestEveryFieldCrossesBothWays): when a person last visited, which the
// graph reads and nothing is told (nobody is tracked); an actor's features,
// which graph-grpc-service sets on what it sends (actor_features); and
// whether the viewer quoted a post, which nothing sets.
func NodeToGrpc(node *entities.AnahitaNode) *graphpb.Node {
	if node == nil {
		return nil
	}

	grpcNode := &graphpb.Node{
		Id:                        node.ID,
		Uuid:                      node.UUID,
		Uri:                       node.URI,
		OriginDomain:              node.OriginDomain,
		Type:                      node.Type,
		Service:                   node.Service,
		Enabled:                   node.Enabled,
		Access:                    node.Access,
		GraphAccess:               node.GraphAccess,
		SearchEngines:             node.SearchEngines,
		Discoverable:              node.Discoverable,
		Unlisted:                  node.Unlisted,
		CameraDetails:             node.CameraDetails,
		Name:                      node.Name,
		Alias:                     node.Alias,
		Body:                      node.Body,
		Filename:                  node.Filename,
		AvatarFilename:            node.AvatarFilename,
		AvatarFocalPoint:          node.AvatarFocalPoint,
		CoverFocalPoint:           node.CoverFocalPoint,
		RootId:                    node.RootID,
		ReplyAccess:               node.ReplyAccess,
		QuotePolicy:               node.QuotePolicy,
		QuoteId:                   node.QuoteID,
		QuoteDetached:             node.QuoteDetached,
		CoverFilename:             node.CoverFilename,
		Meta:                      string(node.Meta),
		CreatedAt:                 timestamppb.New(node.CreatedAt),
		UpdatedAt:                 timestamppb.New(node.UpdatedAt),
		FollowerCount:             node.FollowerCount,
		LeaderCount:               node.LeaderCount,
		SubscriberCount:           node.SubscriberCount,
		CommentStatus:             node.CommentStatus,
		CommentCount:              node.CommentCount,
		LikesCount:                node.LikesCount,
		IsLikedByViewer:           node.IsLikedByViewer,
		IsSavedByViewer:           node.IsSavedByViewer,
		Restricted:                node.Restricted,
		IsFollowRequestedByViewer: node.IsFollowRequestedByViewer,
		RepostCount:               node.RepostCount,
		QuoteCount:                node.QuoteCount,
		IsSubscribedByViewer:      node.IsSubscribedByViewer,
		IsRepostedByViewer:        node.IsRepostedByViewer,
		IsFollowingViewer:         node.IsFollowingViewer,
		IsLeadingViewer:           node.IsLeadingViewer,
		IsAdminedByViewer:         node.IsAdminedByViewer,
		IsBlockedByViewer:         node.IsBlockedByViewer,
		AllowFollowRequest:        node.AllowFollowRequest,
		ShowRepostsOnProfile:      node.ShowRepostsOnProfile,
		AllowDownload:             node.AllowDownload,
		Warning:                   node.Warning,
		WarningText:               node.WarningText,
		WarningByModerator:        node.WarningByModerator,
		LibraryOnly:               node.LibraryOnly,
		Draft:                     node.Draft,
		CitationCount:             node.CitationCount,
		StartsAt:                  timestamppb.New(node.StartsAt),
		EndsAt:                    timestamppb.New(node.EndsAt),
		OwnerType:                 node.OwnerType,
		OwnerId:                   node.OwnerID,
		Verified:                  node.Verified,
		VerifiedDomain:            node.VerifiedDomain,
		WebsiteUrl:                node.WebsiteURL,
		PersonType:                node.PersonType,
		PersonPronouns:            node.PersonPronouns,
		Pinned:                    node.Pinned,
		ViewCount:                 node.ViewCount,
		ParentId:                  node.ParentID,
		ParentType:                node.ParentType,
		GeoLatitude:               node.GeoLatitude,
		GeoLongitude:              node.GeoLongitude,
		GeoAddress:                node.GeoAddress,
		GeoCity:                   node.GeoCity,
		GeoStateProvince:          node.GeoStateProvince,
		GeoCountry:                node.GeoCountry,
		GeoPostalcode:             node.GeoPostalcode,
		CreatedBy:                 node.CreatedBy,
		ModifiedBy:                node.ModifiedBy,
		Mimetype:                  node.Mimetype,
		Language:                  node.Language,
		EdgeCount:                 node.EdgeCount,
		FeaturesRaw:               string(node.FeaturesRaw),
	}

	// Only set when the actor is actually scheduled for deletion.
	// timestamppb.New on a nil-derived zero time would send the epoch, which a
	// client reads as "deleted long ago" — the opposite of the truth.
	if node.DeletedAt != nil {
		grpcNode.DeletedAt = timestamppb.New(*node.DeletedAt)
	}

	// Likewise only when featured: the epoch would read as "featured long ago"
	// and put every actor in the list.
	if node.FeaturedAt != nil {
		grpcNode.FeaturedAt = timestamppb.New(*node.FeaturedAt)
	}

	// Only create Owner if it has data
	if node.Owner != nil && node.Owner.ID != 0 {
		grpcNode.Owner = NodeToGrpc(node.Owner)
	}

	// Only create Parent if it has data: its own owner goes with it.
	if node.Parent != nil && node.Parent.ID != 0 {
		grpcNode.Parent = NodeToGrpc(node.Parent)
	}

	// Only create Author if it has data
	if node.Author != nil && node.Author.ID != 0 {
		grpcNode.Author = NodeToGrpc(node.Author)
	}

	// Only create Editor if it has data
	if node.Editor != nil && node.Editor.ID != 0 {
		grpcNode.Editor = NodeToGrpc(node.Editor)
	}

	grpcNode.ThreadCount = node.ThreadCount
	if node.ThreadNext != nil {
		grpcNode.ThreadNext = NodeToGrpc(node.ThreadNext)
	}

	grpcNode.Tags = PostTagsToGrpc(node.Tags)
	grpcNode.Filtered = FilterMatchesToGrpc(node.Filtered)

	return grpcNode
}
