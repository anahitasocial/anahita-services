package handlers

import (
	"anahita-libs/data/entities"
	"anahita-libs/event"
	"anahita-libs/moderation"
	"anahita-libs/proto/graphpb"
	"context"
	"fmt"
	"log"
	"strings"
)

type actorAdminHandler struct {
	graphpb.ActorAdminServiceServer
	env *Env
}

func NewActorAdminHandler(env *Env) *actorAdminHandler {
	return &actorAdminHandler{env: env}
}

// Browse returns a list of admins
func (h *actorAdminHandler) Browse(ctx context.Context, req *graphpb.ActorAdminBrowseRequest) (*graphpb.ActorAdminBrowseResponse, error) {
	var err error

	admins, err := h.env.Repos.ActorAdmins.Browse(req.ActorId)
	if err != nil {
		return nil, err
	}

	return &graphpb.ActorAdminBrowseResponse{
		Admins: admins,
	}, nil
}

// Add adds an admin
func (h *actorAdminHandler) Add(ctx context.Context, req *graphpb.ActorAdminAddRequest) (*graphpb.ActorAdminAddResponse, error) {
	var err error

	viewer := entities.NewViewer()
	viewer.ID = req.Viewer.Id
	viewer.PersonType = req.Viewer.PersonType
	viewer.Username = req.Viewer.Username
	viewer.Email = req.Viewer.Email

	if err = h.env.Repos.ActorAdmins.Add(req.Admin, req.Actor, viewer); err != nil {
		return nil, err
	}

	// publish event
	go func() {
		srvName := strings.Split(req.Actor.Service, ".")[0]
		routing_key := fmt.Sprintf(event.EventFormatEdgeAdminAdded, srvName)
		payload := &event.EventPayload{
			Name:             routing_key,
			SourceService:    req.Actor.Service,
			SubjectID:        req.Viewer.Id,
			ObjectID:         req.Admin.Id,
			TargetID:         req.Actor.Id,
			ViewerID:         viewer.ID,
			ViewerPersonType: viewer.PersonType,
		}
		h.env.Publisher.Publish(payload, routing_key)
	}()

	return &graphpb.ActorAdminAddResponse{
		Admin: req.Admin,
	}, nil
}

// Delete removes an admin
func (h *actorAdminHandler) Delete(ctx context.Context, req *graphpb.ActorAdminDeleteRequest) (*graphpb.ActorAdminDeleteResponse, error) {
	var err error

	viewer := entities.NewViewer()
	viewer.ID = req.Viewer.Id
	viewer.PersonType = req.Viewer.PersonType

	if err = h.env.Repos.ActorAdmins.Delete(req.Admin, req.Actor); err != nil {
		return nil, err
	}

	// An administrator of the server taking somebody's admin rights in a
	// profile they are not an admin of. The entry is about the profile;
	// the admin removed is in its details.
	if req.Viewer.GetId() != req.Admin.GetId() {
		if profile, err := h.env.Repos.Nodes.Read(req.Actor.GetId()); err != nil {
			log.Println("actor admin delete: moderation log read failed:", err)
		} else {
			details := map[string]any{"admin_id": req.Admin.GetId()}
			if admin, err := h.env.Repos.Nodes.Read(req.Admin.GetId()); err == nil {
				details["admin"] = admin.Alias
			}
			moderatedBy(h.env, req.Viewer, profile, moderation.AdminRemoved, details)
		}
	}

	// publish event
	go func() {
		srvName := strings.Split(req.Actor.Service, ".")[0]
		routing_key := fmt.Sprintf(event.EventFormatEdgeAdminDeleted, srvName)
		payload := &event.EventPayload{
			Name:             routing_key,
			SourceService:    req.Actor.Service,
			SubjectID:        req.Viewer.Id,
			ObjectID:         req.Admin.Id,
			TargetID:         req.Actor.Id,
			ViewerID:         viewer.ID,
			ViewerPersonType: viewer.PersonType,
		}
		h.env.Publisher.Publish(payload, routing_key)
	}()

	return &graphpb.ActorAdminDeleteResponse{
		Admin: req.Admin,
	}, nil
}
