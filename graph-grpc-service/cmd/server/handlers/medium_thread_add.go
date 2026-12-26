package handlers

import (
	"anahita-libs/camera"
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/proto/graphpb"
	"context"
	"log"

	"graph/data/repositories"
	"graph/data/validators"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// AddThread makes several posts in one go, all or none (roadmap row 101):
// each part after the first a reply to the one before, the first a post or
// a reply to what `parent_id` names. They are written in one transaction,
// so a thread is never left half made, and announced in order once all are
// there, each with its place in the thread.
func (h *mediumHandler) AddThread(ctx context.Context, req *graphpb.MediumThreadAddRequest) (*graphpb.MediumThreadAddResponse, error) {
	most := constants.ThreadPartsMax
	if req.Quiet {
		// A chat's messages kept as it becomes a group (anahita-web
		// roadmap row 123): read already, so nobody is told again.
		most = constants.ArchivePartsMax
	}
	if len(req.Parts) == 0 || len(req.Parts) > most {
		return nil, status.Errorf(codes.InvalidArgument, "a thread has 1 to %d parts", most)
	}

	viewer := entities.NewViewer()
	if req.Viewer != nil {
		viewer.ID = req.Viewer.Id
		viewer.PersonType = req.Viewer.PersonType
		viewer.Username = req.Viewer.Username
		viewer.Email = req.Viewer.Email
	}

	// What the first part answers, checked as Add checks a reply's.
	var parent *entities.AnahitaNode
	if req.ParentId > 0 {
		read, err := h.env.Repos.Nodes.Read(req.ParentId)
		if err != nil {
			return nil, err
		}
		if err := placeInThread(entities.NewAnahitaNode(), read); err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		parent = read
	}

	v := validators.NewMediumValidator()
	parts := make([]*entities.AnahitaNode, 0, len(req.Parts))
	for _, each := range req.Parts {
		part := newMediumFromRequest(each)
		if err := v.ValidateAdd(part); err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		// Every part of a thread that answers a post is a reply; a thread
		// that begins a post is as its first part.
		if err := refuseUnoffered(h.env.Config.GetActorFeaturesPath(), part, req.ParentId > 0); err != nil {
			return nil, err
		}
		parts = append(parts, part)
	}

	if err := refuseRemoteOwner(parts[0]); err != nil {
		return nil, err
	}

	// A thread that begins a post on a group or an event with rules: as a
	// post, agreed to first (roadmap row 102, part 5c).
	if parent == nil && hasRules(parts[0].OwnerType) {
		if err := requireRulesAgreed(h.env, viewer.ID, parts[0].OwnerID); err != nil {
			return nil, err
		}
	}

	// The images of the parts that are photo posts (roadmap row 143),
	// checked as SetPhotoFiles checks a post's.
	files := map[int]repositories.PartFiles{}
	for _, each := range req.GetPartFiles() {
		position := int(each.GetPosition())
		if position < 0 || position >= len(parts) || len(each.GetFiles()) == 0 {
			return nil, status.Error(codes.InvalidArgument, "images for a part that is not there")
		}
		if parts[position].Type != constants.NodeMediumPhotoEntityType {
			return nil, status.Error(codes.InvalidArgument, "images for a part that is not a photo post")
		}
		var set []*entities.PhotoFile
		for _, file := range each.GetFiles() {
			if file.Filename == "" {
				return nil, status.Error(codes.InvalidArgument, "an image needs a filename")
			}
			set = append(set, &entities.PhotoFile{
				Filename:   file.Filename,
				Mimetype:   file.Mimetype,
				Width:      int(file.Width),
				Height:     int(file.Height),
				AltText:    file.AltText,
				FocalPoint: file.FocalPoint,
				Camera:     camera.FromJSON(file.Camera),
			})
		}
		files[position] = repositories.PartFiles{Files: set, UploadIDs: each.GetUploadIds()}
	}

	var made []*entities.AnahitaNode
	var err error
	if req.Flat {
		if len(files) > 0 {
			return nil, status.Error(codes.InvalidArgument, "a flat thread has no images")
		}
		made, err = h.env.Repos.Nodes.AddFlatThread(parent, parts)
	} else {
		made, err = h.env.Repos.Nodes.AddThread(parent, parts, files)
	}
	if err != nil {
		return nil, err
	}

	// The first part's locations, before it is announced.
	if len(req.LocationIds) > 0 {
		h.tagLocations(made[0], req.LocationIds, viewer.ID)
	}

	// Each part is one more reply to the one it answers, and to the root:
	// counted once for each, however many parts answer it.
	counted := map[[2]int64]bool{}
	for _, part := range made {
		pair := [2]int64{part.RootID, part.ParentID}
		if part.RootID > 0 && !counted[pair] {
			counted[pair] = true
			if err := h.env.Repos.Replies.Recount(part.RootID, part.ParentID); err != nil {
				log.Printf("counting the replies of %d failed: %v", part.RootID, err)
			}
		}
	}

	// Announced in order, one after another; a quiet thread not at all.
	if !req.Quiet {
		go func() {
			for position, part := range made {
				h.announceAdded(part, viewer, position+1)
			}
		}()
	}

	response := &graphpb.MediumThreadAddResponse{}
	for _, part := range made {
		response.Parts = append(response.Parts, services.NodeToGrpc(part))
	}
	return response, nil
}
