package handlers

import (
	"context"
	"strings"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/proto/graphpb"
	features "graph/data/actor_features"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ReadInstance says what the instance offers (roadmap row 139): the kinds
// of profile that may be made and of post that may be written, from
// instance.json and VIDEO_UPLOADS and AUDIO_UPLOADS; and the services it
// switches off, as message-service.
func (h *graphHandler) ReadInstance(ctx context.Context, req *graphpb.ReadInstanceRequest) (*graphpb.ReadInstanceResponse, error) {
	loader := features.NewFeatureLoader(h.env.Config.GetActorFeaturesPath())
	profiles, posts, err := loader.Offered()
	if err != nil {
		return nil, err
	}
	instance, err := loader.Instance()
	if err != nil {
		return nil, err
	}
	return &graphpb.ReadInstanceResponse{Profiles: profiles, Posts: posts, ServicesOff: instance.ServicesOff()}, nil
}

// refuseUnoffered refuses a post made here of a kind the instance does not
// offer (instance.json): whichever service asks, nothing of it is saved. A
// post from another server is kept whatever its kind; this is about what
// is made here. A note that answers a post is a reply, offered on its own
// (features.ReplyKind), so that a site of photos alone keeps the
// conversation under them.
func refuseUnoffered(dir string, node *entities.AnahitaNode, reply bool) error {
	if node == nil || node.IsRemote() {
		return nil
	}
	parts := strings.Split(node.Type, ".")
	if len(parts) < 4 {
		return nil
	}
	kind := parts[3]
	if reply && node.Type == constants.NodeMediumNoteEntityType {
		kind = features.ReplyKind
	}
	instance, err := features.LoadInstance(dir)
	if err != nil || instance.Offers(parts[2], kind) {
		return nil
	}
	if kind == features.ReplyKind {
		return status.Error(codes.PermissionDenied, "off: this server does not offer replies")
	}
	return status.Errorf(codes.PermissionDenied, "off: this server does not offer %ss", kind)
}
