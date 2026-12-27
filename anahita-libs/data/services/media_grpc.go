package services

import (
	"anahita-libs/data/entities"
	"anahita-libs/proto/graphpb"
	"context"
)

type MediaGRPCConfigInterface interface {
	GetGraphServiceAddr() string
}

// MediaGRPCInterface is the interface for media service
type MediaGRPCInterface interface {
	// Count returns the total number of media
	Count(req *MediaGRPCBrowseRequest, viewer *entities.Viewer) (uint64, error)

	// Browse returns a list of media
	Browse(req *MediaGRPCBrowseRequest, viewer *entities.Viewer) ([]*entities.AnahitaNode, error)

	// Read returns a single media
	Read(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, error)
	// BatchRead reads several, in the order asked for; one that is not
	// there is left out.
	BatchRead(ids []int64, viewer *entities.Viewer) ([]*entities.AnahitaNode, error)
	// BatchReadWithTags is BatchRead with each post's hashtags, locations
	// and mentions too.
	BatchReadWithTags(ids []int64, viewer *entities.Viewer) ([]*entities.AnahitaNode, error)

	// Edit updates a media
	Edit(medium *entities.AnahitaNode, viewer *entities.Viewer) (*entities.AnahitaNode, error)

	// Add creates a new media
	Add(medium *entities.AnahitaNode, viewer *entities.Viewer) (*entities.AnahitaNode, error)
	// AddWithLocations adds a medium tied to the locations its author
	// chose, as it is made.
	AddWithLocations(medium *entities.AnahitaNode, viewer *entities.Viewer, locationIDs []int64) (*entities.AnahitaNode, error)
	// AddThread makes several posts in one go, all or none, each after the
	// first a reply to the one before; the first answers parentID, or is a
	// post when it is 0 (roadmap row 101).
	// AddThread makes a thread's parts in one go. partFiles are the images
	// of the parts that are photo posts, by their place in the thread.
	AddThread(parentID int64, parts []*entities.AnahitaNode, viewer *entities.Viewer, locationIDs []int64, partFiles map[int]ThreadPartFiles) ([]*entities.AnahitaNode, error)
	// AddArchive makes posts in one go, all or none, each after the first
	// answering the first, or each answering parentID when it is not 0;
	// and tells nobody: a chat's messages kept as it becomes a group
	// (anahita-web roadmap row 123). Up to constants.ArchivePartsMax.
	// partFiles are the images of the parts that are photo posts, by their
	// place: messages with photos (row 250).
	AddArchive(parentID int64, parts []*entities.AnahitaNode, viewer *entities.Viewer, partFiles map[int]ThreadPartFiles) ([]*entities.AnahitaNode, error)

	// Delete removes a media
	Delete(id int64, viewer *entities.Viewer) error

	// DeleteOrHold deletes a post, or says it was held instead (row 158).
	DeleteOrHold(id int64, viewer *entities.Viewer) (held bool, err error)
	Release(id int64, viewer *entities.Viewer) (released bool, err error)

	// AddPhotoUpload records an image that has been stored and is in no
	// post yet, and returns its id.
	AddPhotoUpload(upload *entities.PhotoUpload) (int64, error)

	// ReadPhotoUploads returns the uploads with these ids that still exist.
	ReadPhotoUploads(ids []int64) ([]*entities.PhotoUpload, error)

	// BrowsePhotoFiles returns the images of these photo posts, each post's
	// in order.
	BrowsePhotoFiles(nodeIDs []int64) ([]*entities.PhotoFile, error)

	// EditPhotoFiles makes these the images of a post, in the order given,
	// and forgets the uploads they were made from.
	EditPhotoFiles(nodeID int64, files []*entities.PhotoFile, uploadIDs []int64) ([]*entities.PhotoFile, error)

	// Thread returns every reply under a post that the viewer may see,
	// oldest first, each marked Hidden if it has been hidden from the
	// thread. Whether the viewer may see the post is the caller's to ask.
	Thread(rootID int64, viewer *entities.Viewer) ([]*entities.AnahitaNode, error)

	// HideReply hides a reply from its thread, or shows it again.
	HideReply(replyID int64, hidden bool, viewer *entities.Viewer) error

	// DetachQuote takes the quoted post out of a note that quotes it.
	DetachQuote(noteID int64, viewer *entities.Viewer) error

	// Quotes returns the notes that quote a post and that the viewer may
	// see, newest first.
	Quotes(quotedID int64, viewer *entities.Viewer) ([]*entities.AnahitaNode, error)

	// EditSaved saves a post for the viewer, or takes it out of what they
	// saved. Saved returns what they saved, most recently saved first, as
	// they may see it now, and how many there are.
	EditSaved(nodeID int64, saved bool, viewer *entities.Viewer) error
	// The posts that cite a post, newest first, a page of them, and how
	// many there are.
	CitedBy(citedID int64, limit uint64, offset uint64, viewer *entities.Viewer) ([]*entities.AnahitaNode, uint64, error)
	BrowseSaved(limit uint64, offset uint64, viewer *entities.Viewer) ([]*entities.AnahitaNode, uint64, error)

	// EditPinned pins a post to the profile it is on, or takes the pin
	// off. Pinning moves the pin from a post that had it.
	EditPinned(nodeID int64, pinned bool, viewer *entities.Viewer) error

	// getClient returns the grpc client
	getClient() (graphpb.MediumServiceClient, error)
}

// NewMediaGRPC creates a new media service
func NewMediaGRPC(config MediaGRPCConfigInterface) MediaGRPCInterface {
	return &MediaGRPC{
		config: config,
	}
}

// MediaGRPC is the media service
type MediaGRPC struct {
	config MediaGRPCConfigInterface
}

// GetClient returns the grpc client
// getClient returns the client, on the one connection to the service this
// process keeps (sharedConnection).
func (srv *MediaGRPC) getClient() (graphpb.MediumServiceClient, error) {
	conn, err := sharedConnection(srv.config.GetGraphServiceAddr())
	if err != nil {
		return nil, err
	}
	return graphpb.NewMediumServiceClient(conn), nil
}

// Count returns the total number of media
func (srv *MediaGRPC) Count(req *MediaGRPCBrowseRequest, viewer *entities.Viewer) (uint64, error) {
	client, err := srv.getClient()
	if err != nil {
		return 0, err
	}
	if client == nil {
		return 0, nil
	}

	resp, err := client.Count(context.Background(), &graphpb.MediumCountRequest{
		Types:          req.Types,
		OwnerId:        req.OwnerID,
		IncludeReplies: req.IncludeReplies,
		Library:        req.Library,
		Drafts:         req.Drafts,
		Viewer: &graphpb.Viewer{
			Id:         viewer.ID,
			PersonType: viewer.PersonType,
			Email:      viewer.Email,
			Username:   viewer.Username,
		},
	})
	if err != nil {
		return 0, err
	}
	if resp == nil {
		return 0, nil
	}

	return resp.Total, nil
}

// Browse returns a list of media
func (srv *MediaGRPC) Browse(req *MediaGRPCBrowseRequest, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	resp, err := client.Browse(context.Background(), &graphpb.MediumBrowseRequest{
		Types:          req.Types,
		OwnerId:        req.OwnerID,
		Limit:          req.Limit,
		Offset:         req.Offset,
		Ordering:       req.Ordering,
		Direction:      req.Direction,
		IncludeReplies: req.IncludeReplies,
		Library:        req.Library,
		Drafts:         req.Drafts,
		Place:          req.Place,
		Viewer: &graphpb.Viewer{
			Id:         viewer.ID,
			PersonType: viewer.PersonType,
			Email:      viewer.Email,
			Username:   viewer.Username,
		},
	})
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, nil
	}

	return grpcToGraphNodes(resp.Media), nil
}

// Read returns a single media
func (srv *MediaGRPC) Read(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	resp, err := client.Read(context.Background(), &graphpb.MediumReadRequest{
		Id: id,
		Viewer: &graphpb.Viewer{
			Id:         viewer.ID,
			PersonType: viewer.PersonType,
			Email:      viewer.Email,
			Username:   viewer.Username,
		},
	})
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, nil
	}

	return grpcToGraphNode(resp.Medium), nil
}

// BatchRead reads several media at once, as Read reads one: with whether
// the viewer liked, reposted, saved and subscribed to each. In the order
// asked for; one that is not there is left out.
func (srv *MediaGRPC) BatchRead(ids []int64, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	return srv.batchRead(ids, viewer, false)
}

// BatchReadWithTags is BatchRead with each post's hashtags, locations and
// mentions read too (include=tags; roadmap row 204 of anahita-web).
func (srv *MediaGRPC) BatchReadWithTags(ids []int64, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	return srv.batchRead(ids, viewer, true)
}

func (srv *MediaGRPC) batchRead(ids []int64, viewer *entities.Viewer, includeTags bool) ([]*entities.AnahitaNode, error) {
	if len(ids) == 0 {
		return []*entities.AnahitaNode{}, nil
	}
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	resp, err := client.BatchRead(context.Background(), &graphpb.MediumBatchReadRequest{
		Ids:         ids,
		IncludeTags: includeTags,
		Viewer: &graphpb.Viewer{
			Id:         viewer.ID,
			PersonType: viewer.PersonType,
			Email:      viewer.Email,
			Username:   viewer.Username,
		},
	})
	if err != nil {
		return nil, err
	}

	nodes := make([]*entities.AnahitaNode, 0, len(resp.GetMedia()))
	for _, medium := range resp.GetMedia() {
		nodes = append(nodes, grpcToGraphNode(medium))
	}
	return nodes, nil
}

// Edit updates a media
func (srv *MediaGRPC) Edit(item *entities.AnahitaNode, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	resp, err := client.Edit(context.Background(), &graphpb.MediumEditRequest{
		Medium: NodeToGrpc(item),
		Viewer: viewerToGrpc(viewer),
	})
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, nil
	}

	return grpcToGraphNode(resp.Medium), nil
}

// Add creates a new media
func (srv *MediaGRPC) Add(item *entities.AnahitaNode, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	return srv.AddWithLocations(item, viewer, nil)
}

// AddWithLocations adds a medium tied to the locations its author chose,
// as it is made, before it is announced: so it goes to other servers with
// them (roadmap row 82, part 3b).
func (srv *MediaGRPC) AddWithLocations(item *entities.AnahitaNode, viewer *entities.Viewer, locationIDs []int64) (*entities.AnahitaNode, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	resp, err := client.Add(context.Background(), &graphpb.MediumAddRequest{
		Medium: NodeToGrpc(item),
		Viewer: &graphpb.Viewer{
			Id:         viewer.ID,
			PersonType: viewer.PersonType,
			Email:      viewer.Email,
			Username:   viewer.Username,
		},
		LocationIds: locationIDs,
	})
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, nil
	}

	return grpcToGraphNode(resp.Medium), nil
}

// AddArchive makes posts in one go, flat and quiet (MediaGRPCInterface).
func (srv *MediaGRPC) AddArchive(parentID int64, parts []*entities.AnahitaNode, viewer *entities.Viewer, partFiles map[int]ThreadPartFiles) ([]*entities.AnahitaNode, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}
	req := &graphpb.MediumThreadAddRequest{
		ParentId: parentID,
		Viewer: &graphpb.Viewer{
			Id:         viewer.ID,
			PersonType: viewer.PersonType,
			Email:      viewer.Email,
			Username:   viewer.Username,
		},
		Flat:  true,
		Quiet: true,
	}
	for position, part := range parts {
		req.Parts = append(req.Parts, NodeToGrpc(part))
		if each, ok := partFiles[position]; ok {
			req.PartFiles = append(req.PartFiles, &graphpb.ThreadPartFiles{
				Position: int32(position),
				Files:    photoFilesToGrpc(each.Files),
			})
		}
	}
	resp, err := client.AddThread(context.Background(), req)
	if err != nil {
		return nil, err
	}
	made := make([]*entities.AnahitaNode, 0, len(resp.Parts))
	for _, part := range resp.Parts {
		made = append(made, grpcToGraphNode(part))
	}
	return made, nil
}

// AddThread makes several posts in one go, all or none (roadmap row 101).
// ThreadPartFiles are the images of one part of a thread that is a photo
// post (roadmap row 143): what SetPhotoFiles takes.
type ThreadPartFiles struct {
	Files     []*entities.PhotoFile
	UploadIDs []int64
}

func (srv *MediaGRPC) AddThread(parentID int64, parts []*entities.AnahitaNode, viewer *entities.Viewer, locationIDs []int64, partFiles map[int]ThreadPartFiles) ([]*entities.AnahitaNode, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	req := &graphpb.MediumThreadAddRequest{
		ParentId: parentID,
		Viewer: &graphpb.Viewer{
			Id:         viewer.ID,
			PersonType: viewer.PersonType,
			Email:      viewer.Email,
			Username:   viewer.Username,
		},
		LocationIds: locationIDs,
	}
	for position, part := range parts {
		req.Parts = append(req.Parts, NodeToGrpc(part))
		if each, ok := partFiles[position]; ok {
			req.PartFiles = append(req.PartFiles, &graphpb.ThreadPartFiles{
				Position:  int32(position),
				Files:     photoFilesToGrpc(each.Files),
				UploadIds: each.UploadIDs,
			})
		}
	}
	resp, err := client.AddThread(context.Background(), req)
	if err != nil {
		return nil, err
	}

	made := make([]*entities.AnahitaNode, 0, len(resp.GetParts()))
	for _, part := range resp.GetParts() {
		made = append(made, grpcToGraphNode(part))
	}
	return made, nil
}

// Release shows again a post an administrator deleted and that is held,
// when an appeal of it is accepted (roadmap row 158 of anahita-web): on
// this server only. True when it is shown now; false when it is gone.
func (srv *MediaGRPC) Release(id int64, viewer *entities.Viewer) (bool, error) {
	client, err := srv.getClient()
	if err != nil {
		return false, err
	}
	if client == nil {
		return false, nil
	}

	resp, err := client.Release(context.Background(), &graphpb.MediumReleaseRequest{
		Id:     id,
		Viewer: viewerToGrpc(viewer),
	})
	if err != nil {
		return false, err
	}

	return resp.GetReleased(), nil
}

// Delete removes a media
func (srv *MediaGRPC) Delete(id int64, viewer *entities.Viewer) error {
	_, err := srv.DeleteOrHold(id, viewer)
	return err
}

// DeleteOrHold deletes a post, or holds it: when an administrator deletes
// what is not theirs it is turned off and kept until the time to appeal
// ends (roadmap row 158 of anahita-web), and held says so. A held post's
// files are to be kept: the sweeper's file sweep takes them once it goes.
func (srv *MediaGRPC) DeleteOrHold(id int64, viewer *entities.Viewer) (held bool, err error) {
	client, err := srv.getClient()
	if err != nil {
		return false, err
	}
	if client == nil {
		return false, nil
	}

	resp, err := client.Delete(context.Background(), &graphpb.MediumDeleteRequest{
		Id:     id,
		Viewer: viewerToGrpc(viewer),
	})
	if err != nil {
		return false, err
	}

	return resp.GetHeld(), nil
}
