package services

import (
	"anahita-libs/data/entities"
	"anahita-libs/proto/graphpb"
	"context"
	"errors"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ActorGRPCConfigInterface interface {
	GetGraphServiceAddr() string
}

// ActorsGRPCInterface is the interface for media service
type ActorsGRPCInterface interface {
	// Count returns the total number of media
	Count(req *ActorGRPCBrowseRequest, viewer *entities.Viewer) (uint64, error)

	// Browse returns a list of media
	Browse(req *ActorGRPCBrowseRequest, viewer *entities.Viewer) ([]*entities.AnahitaNode, error)

	// Read returns a single media
	Read(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, error)
	// ReadOfType is Read narrowed to one actor type. See the implementation:
	// people and groups are both actors, so the family filter alone is not enough.
	ReadOfType(id int64, nodeType string, viewer *entities.Viewer) (*entities.AnahitaNode, error)

	// ReadDeletionCounts totals what deleting this actor would take with it,
	// for the confirmation dialog.
	ReadDeletionCounts(id int64, viewer *entities.Viewer) (*graphpb.ActorDeletionCountsResponse, error)

	// Archive marks an actor archived. Permanent; destroys nothing.
	Archive(id int64, viewer *entities.Viewer) (bool, error)
	Unarchive(id int64, viewer *entities.Viewer) (bool, error)

	// EditEnabled turns an actor on or off. Reversible.
	EditEnabled(id int64, enabled bool, viewer *entities.Viewer) (bool, error)
	// EditPersonType changes a person's type, answering whether it changed
	// and the type before. Super administrators only, which the caller
	// enforces; the graph refuses anybody changing their own.
	EditPersonType(id int64, personType string, viewer *entities.Viewer) (bool, string, error)

	// EditFeatured features or unfeatures an actor.
	//
	// SUPER ADMINISTRATORS ONLY, and the caller enforces that. Featuring a
	// disabled, archived or deleted actor is refused with an error carrying
	// "not_featurable"; see IsNotFeaturable.
	EditFeatured(id int64, featured bool, viewer *entities.Viewer) (bool, error)
	// EditDiscoverable says whether a profile chose to be discovered.
	EditDiscoverable(id int64, discoverable bool) (bool, error)
	// EditVerifiedDomain marks a profile verified for a domain it proved, or
	// takes the mark off with an empty one (roadmap row 63 of anahita-web).
	EditVerifiedDomain(id int64, domain string) (bool, error)
	// ProofLooked is the daily look at a proof: VerifiedLapsed takes the
	// mark off if it is still the domain, and tells its owner;
	// VerifiedFoundAgain puts it back on a profile with none.
	ProofLooked(id int64, domain, reason string) (bool, error)

	// TouchLastVisit records that an actor just signed in.
	TouchLastVisit(id int64) (bool, error)

	// RequestPurge queues actors to be destroyed now, skipping the grace
	// period, and returns before the work is done.
	//
	// SUPER ADMINISTRATORS ONLY, and the caller enforces that — graph-grpc has
	// no notion of a usertype. Nothing about this is reversible.
	RequestPurge(req *ActorPurgeRequest, viewer *entities.Viewer) (*graphpb.ActorPurgeBatchResponse, error)
	// A group's or an event's rules (roadmap row 102, part 5): read, with
	// the version a person last agreed to when personID is given; set; and
	// agreed to by the viewer.
	ReadRules(profileID, personID int64) (*graphpb.RulesReadResponse, error)
	EditRules(profileID int64, items []*graphpb.ProfileRule, viewer *entities.Viewer) (*graphpb.ProfileRules, error)
	AgreeRules(profileID, version int64, viewer *entities.Viewer) error
	// A person's choice of Show, Warn or Hide for each kind of content
	// warning (roadmap row 122, phase 2): every kind, at its default where
	// they have not chosen. Whose they may read or change is the caller's to ask.
	ReadContentPreferences(personID int64) (map[string]string, error)
	EditContentPreferences(personID int64, choices map[string]string) (map[string]string, error)
	ReadWordFilters(personID int64) ([]entities.WordFilter, error)
	EditWordFilters(personID int64, filters []entities.WordFilter) ([]entities.WordFilter, error)
	// A person's choice to delete their old posts (roadmap row 132 of
	// anahita-web), with how many of their posts it takes tomorrow. With
	// a choice to try, that one is counted, and nothing is saved.
	ReadOldPosts(personID int64, trying *entities.OldPosts) (entities.OldPosts, int64, error)
	EditOldPosts(personID int64, choice entities.OldPosts) (entities.OldPosts, int64, error)

	// ReadPurgeBatch reports how far a RequestPurge has got. A batch id
	// nobody was given comes back with a total of zero.
	ReadPurgeBatch(batchID string) (*graphpb.ActorPurgeBatchReadResponse, error)

	// PublicAccessCounts says how much on the installation is public.
	PublicAccessCounts() (*graphpb.PublicAccessCountsResponse, error)

	// MakePublicRegistered makes everything public visible to signed-in
	// people only, and returns what it changed. SUPER ADMINISTRATORS ONLY,
	// and the caller enforces that. It cannot be undone.
	MakePublicRegistered(viewer *entities.Viewer) (*graphpb.PublicAccessCountsResponse, error)

	// BatchRead returns a list of media
	BatchRead(req *ActorGRPCBatchReadRequest, viewer *entities.Viewer) ([]*entities.AnahitaNode, error)

	// Edit updates a media
	Edit(node *entities.AnahitaNode, viewer *entities.Viewer) (*entities.AnahitaNode, error)

	// Add creates a new node
	Add(node *entities.AnahitaNode, viewer *entities.Viewer) (*entities.AnahitaNode, error)

	// Delete removes a node
	Delete(id int64, viewer *entities.Viewer) error

	// Restore reverses a Delete within the grace period, reporting whether
	// there was anything to restore.
	Restore(id int64, viewer *entities.Viewer) (bool, error)

	// getClient returns the grpc client
	getClient() (graphpb.ActorServiceClient, error)
}

// NewActorsGRPC creates a new media service
func NewActorsGRPC(config ActorGRPCConfigInterface) ActorsGRPCInterface {
	return &ActorsGRPC{
		config: config,
	}
}

// ActorsGRPC is the media service
type ActorsGRPC struct {
	config ActorGRPCConfigInterface
}

// getClient returns the client, on the one connection to the service this
// process keeps (sharedConnection).
func (srv *ActorsGRPC) getClient() (graphpb.ActorServiceClient, error) {
	conn, err := sharedConnection(srv.config.GetGraphServiceAddr())
	if err != nil {
		return nil, err
	}
	return graphpb.NewActorServiceClient(conn), nil
}

// Count returns the total number of media
func (srv *ActorsGRPC) Count(req *ActorGRPCBrowseRequest, viewer *entities.Viewer) (uint64, error) {
	client, err := srv.getClient()
	if err != nil {
		return 0, err
	}

	resp, err := client.Count(context.Background(), &graphpb.ActorCountRequest{
		Types:                req.Types,
		Search:               req.Search,
		Featured:             req.Featured,
		Discoverable:         req.Discoverable,
		Unfollowed:           req.Unfollowed,
		Explore:              req.Explore,
		ExploreMinFollowers:  req.ExploreMinFollowers,
		IncludeAskable:       req.IncludeAskable,
		AdministeredBy:       req.AdministeredBy,
		FollowedBy:           req.FollowedBy,
		FollowedHereIfRemote: req.FollowedHereIfRemote,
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

	return resp.Total, nil
}

// Browse returns a list of media
func (srv *ActorsGRPC) Browse(req *ActorGRPCBrowseRequest, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	resp, err := client.Browse(context.Background(), &graphpb.ActorBrowseRequest{
		Types:                req.Types,
		Limit:                req.Limit,
		Offset:               req.Offset,
		Ordering:             req.Ordering,
		Direction:            req.Direction,
		Search:               req.Search,
		Featured:             req.Featured,
		Discoverable:         req.Discoverable,
		Unfollowed:           req.Unfollowed,
		Explore:              req.Explore,
		ExploreMinFollowers:  req.ExploreMinFollowers,
		IncludeAskable:       req.IncludeAskable,
		AdministeredBy:       req.AdministeredBy,
		FollowedBy:           req.FollowedBy,
		FollowedHereIfRemote: req.FollowedHereIfRemote,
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

	return grpcToGraphNodes(resp.Actors), nil
}

// Read returns a single media
// Read fetches an actor by id, of any actor type.
//
// Prefer ReadOfType where the caller knows what it expects — see the note
// there. This remains for the internal lookups that genuinely take any actor,
// such as resolving the viewer's own node.
func (srv *ActorsGRPC) Read(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	return srv.ReadOfType(id, "", viewer)
}

// ReadOfType fetches an actor by id and refuses it if it is not of nodeType.
//
// Node ids are unique across every type in one table, so an id-only read
// returns whatever holds that id. The graph service already restricts this RPC
// to the node.actor. family, which stops a hashtag or a photo coming back —
// but people and groups are both actors, so /groups/<a person id> still
// answered with a person until the exact type travelled with the request.
//
// An empty nodeType means "any actor" and keeps the family restriction.
func (srv *ActorsGRPC) ReadOfType(id int64, nodeType string, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	resp, err := client.Read(context.Background(), &graphpb.ActorReadRequest{
		Id:       id,
		NodeType: nodeType,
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
	if resp.Actor == nil {
		return nil, nil
	}

	// log.Println("GRPC SERVICE: Actor GRPC Features Read:", resp.Actor.FeaturesRaw, resp.Actor.Features)

	return grpcToGraphNode(resp.Actor), nil
}

// BatchRead returns a list of media
func (srv *ActorsGRPC) BatchRead(req *ActorGRPCBatchReadRequest, viewer *entities.Viewer) ([]*entities.AnahitaNode, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	resp, err := client.BatchRead(context.Background(), &graphpb.ActorBatchReadRequest{
		Ids:       req.IDs,
		Ordering:  req.Ordering,
		Direction: req.Direction,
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
	if resp.Actors == nil {
		return nil, nil
	}

	return grpcToGraphNodes(resp.Actors), nil
}

// Edit updates a media
func (srv *ActorsGRPC) Edit(item *entities.AnahitaNode, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	resp, err := client.Edit(context.Background(), &graphpb.ActorEditRequest{
		Actor: NodeToGrpc(item),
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
	if resp.Actor == nil {
		return nil, nil
	}

	return grpcToGraphNode(resp.Actor), nil
}

// Add creates a new media
func (srv *ActorsGRPC) Add(item *entities.AnahitaNode, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, nil
	}

	resp, err := client.Add(context.Background(), &graphpb.ActorAddRequest{
		Actor: NodeToGrpc(item),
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
	if resp.Actor == nil {
		return nil, nil
	}

	return grpcToGraphNode(resp.Actor), nil
}

// ErrDeletedByAdministrators is a restore refused: the server's
// administrators deleted the profile, and only they, or an accepted appeal,
// bring it back (anahita-web row 158).
var ErrDeletedByAdministrators = errors.New("deleted_by_administrators")

// Restore reverses a Delete within the grace period.
//
// Returns whether anything was restored: false means the account was already
// purged or was never deleted, which the caller has to tell apart from success
// so it can say so rather than claiming a group is back when it is not.
func (srv *ActorsGRPC) Restore(id int64, viewer *entities.Viewer) (bool, error) {
	client, err := srv.getClient()
	if err != nil {
		return false, err
	}
	if client == nil {
		return false, nil
	}

	resp, err := client.Restore(context.Background(), &graphpb.ActorRestoreRequest{
		Id: id,
		Viewer: &graphpb.Viewer{
			Id:         viewer.ID,
			PersonType: viewer.PersonType,
			Email:      viewer.Email,
			Username:   viewer.Username,
		},
	})
	if err != nil {
		if status.Code(err) == codes.PermissionDenied {
			return false, ErrDeletedByAdministrators
		}
		return false, err
	}

	return resp.Restored, nil
}

// Delete removes a media
func (srv *ActorsGRPC) Delete(id int64, viewer *entities.Viewer) error {
	client, err := srv.getClient()
	if err != nil {
		return err
	}
	if client == nil {
		return nil
	}

	_, err = client.Delete(context.Background(), &graphpb.ActorDeleteRequest{
		Id:     id,
		Viewer: viewerToGrpc(viewer),
	})
	if err != nil {
		return err
	}

	return nil
}

// ReadDeletionCounts totals what deleting this actor would take with it.
//
// Returns the protobuf response rather than mapping it into an entity: every
// field is a number destined for a dialog, and an intermediate type would be a
// copy of this one under a different name.
func (srv *ActorsGRPC) ReadDeletionCounts(id int64, viewer *entities.Viewer) (*graphpb.ActorDeletionCountsResponse, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}

	if client == nil {
		return nil, nil
	}

	return client.DeletionCounts(context.Background(), &graphpb.ActorDeletionCountsRequest{
		Id: id,
		Viewer: &graphpb.Viewer{
			Id:         viewer.ID,
			PersonType: viewer.PersonType,
			Email:      viewer.Email,
			Username:   viewer.Username,
		},
	})
}

// ActorPurgeRequest names the actors to purge.
type ActorPurgeRequest struct {
	IDs []int64

	// Type is the full node type every one of them must have.
	Type string

	// AllowAdministrators is false for a bulk cleanup, which is refused whole
	// if it names an administrator, and true for removing one named account.
	AllowAdministrators bool

	// Reason is "spam" for an account removed as spam by a moderator
	// (roadmap row 102), recorded as such; empty for a cleanup.
	Reason string
}

// RequestPurge queues actors to be destroyed now. The authority check belongs
// to the caller; see the interface.
func (srv *ActorsGRPC) RequestPurge(req *ActorPurgeRequest, viewer *entities.Viewer) (*graphpb.ActorPurgeBatchResponse, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, errors.New("the graph service is not configured")
	}

	return client.RequestPurge(context.Background(), &graphpb.ActorPurgeBatchRequest{
		Ids:                 req.IDs,
		Type:                req.Type,
		AllowAdministrators: req.AllowAdministrators,
		Reason:              req.Reason,
		Viewer: &graphpb.Viewer{
			Id:         viewer.ID,
			PersonType: viewer.PersonType,
			Email:      viewer.Email,
			Username:   viewer.Username,
		},
	})
}

// ReadRules is a profile's rules, and with a person, the version they last
// agreed to.
func (srv *ActorsGRPC) ReadRules(profileID, personID int64) (*graphpb.RulesReadResponse, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, errors.New("the graph service is not configured")
	}
	return client.ReadRules(context.Background(), &graphpb.RulesReadRequest{ProfileId: profileID, PersonId: personID})
}

// EditRules replaces a profile's rules. Whether the viewer may is the
// caller's to ask.
func (srv *ActorsGRPC) EditRules(profileID int64, items []*graphpb.ProfileRule, viewer *entities.Viewer) (*graphpb.ProfileRules, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, errors.New("the graph service is not configured")
	}
	resp, err := client.EditRules(context.Background(), &graphpb.RulesEditRequest{
		ProfileId: profileID,
		Items:     items,
		Viewer:    &graphpb.Viewer{Id: viewer.ID, PersonType: viewer.PersonType},
	})
	if err != nil {
		return nil, err
	}
	return resp.GetRules(), nil
}

// AgreeRules records the viewer agreeing to the version a profile's rules
// are at now; any other is refused.
func (srv *ActorsGRPC) AgreeRules(profileID, version int64, viewer *entities.Viewer) error {
	client, err := srv.getClient()
	if err != nil {
		return err
	}
	if client == nil {
		return errors.New("the graph service is not configured")
	}
	_, err = client.AgreeRules(context.Background(), &graphpb.RulesAgreeRequest{
		ProfileId: profileID,
		Version:   version,
		Viewer:    &graphpb.Viewer{Id: viewer.ID, PersonType: viewer.PersonType},
	})
	return err
}

// ReadPurgeBatch reports how far a RequestPurge has got.
func (srv *ActorsGRPC) ReadPurgeBatch(batchID string) (*graphpb.ActorPurgeBatchReadResponse, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, errors.New("the graph service is not configured")
	}

	return client.ReadPurgeBatch(context.Background(), &graphpb.ActorPurgeBatchReadRequest{
		BatchId: batchID,
	})
}

// PublicAccessCounts says how much on the installation is public.
func (srv *ActorsGRPC) PublicAccessCounts() (*graphpb.PublicAccessCountsResponse, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, errors.New("the graph service is not configured")
	}

	return client.PublicAccessCounts(context.Background(), &graphpb.PublicAccessCountsRequest{})
}

// MakePublicRegistered makes everything public visible to signed-in people
// only. The authority check belongs to the caller; see the interface.
func (srv *ActorsGRPC) MakePublicRegistered(viewer *entities.Viewer) (*graphpb.PublicAccessCountsResponse, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, errors.New("the graph service is not configured")
	}

	return client.MakePublicRegistered(context.Background(), &graphpb.MakePublicRegisteredRequest{
		Viewer: &graphpb.Viewer{
			Id:         viewer.ID,
			PersonType: viewer.PersonType,
			Email:      viewer.Email,
			Username:   viewer.Username,
		},
	})
}

// Archive marks an actor archived. Permanent; destroys nothing.
func (srv *ActorsGRPC) Archive(id int64, viewer *entities.Viewer) (bool, error) {
	client, err := srv.getClient()
	if err != nil {
		return false, err
	}
	if client == nil {
		return false, nil
	}

	resp, err := client.Archive(context.Background(), &graphpb.ActorArchiveRequest{
		Id:     id,
		Viewer: viewerToGrpc(viewer),
	})
	if err != nil {
		return false, err
	}

	return resp.Archived, nil
}

// Unarchive brings back an actor an administrator archived, when an appeal
// of it is accepted (roadmap row 158 of anahita-web). True when it is not
// archived now; false when it is gone.
func (srv *ActorsGRPC) Unarchive(id int64, viewer *entities.Viewer) (bool, error) {
	client, err := srv.getClient()
	if err != nil {
		return false, err
	}
	if client == nil {
		return false, nil
	}

	resp, err := client.Unarchive(context.Background(), &graphpb.ActorUnarchiveRequest{
		Id:     id,
		Viewer: viewerToGrpc(viewer),
	})
	if err != nil {
		return false, err
	}

	return resp.GetUnarchived(), nil
}

// EditEnabled turns an actor on or off. Reversible.
func (srv *ActorsGRPC) EditEnabled(id int64, enabled bool, viewer *entities.Viewer) (bool, error) {
	client, err := srv.getClient()
	if err != nil {
		return false, err
	}
	if client == nil {
		return false, nil
	}

	resp, err := client.EditEnabled(context.Background(), &graphpb.ActorEditEnabledRequest{
		Id:      id,
		Enabled: enabled,
		Viewer:  viewerToGrpc(viewer),
	})
	if err != nil {
		return false, err
	}

	return resp.Changed, nil
}

// EditPersonType changes a person's type.
func (srv *ActorsGRPC) EditPersonType(id int64, personType string, viewer *entities.Viewer) (bool, string, error) {
	client, err := srv.getClient()
	if err != nil {
		return false, "", err
	}
	if client == nil {
		return false, "", nil
	}

	resp, err := client.EditPersonType(context.Background(), &graphpb.ActorEditPersonTypeRequest{
		Id:         id,
		PersonType: personType,
		Viewer:     viewerToGrpc(viewer),
	})
	if err != nil {
		return false, "", err
	}

	return resp.Changed, resp.Previous, nil
}

// EditDiscoverable says whether a profile chose to be discovered (roadmap
// row 185 of anahita-web).
func (srv *ActorsGRPC) EditDiscoverable(id int64, discoverable bool) (bool, error) {
	client, err := srv.getClient()
	if err != nil {
		return false, err
	}
	if client == nil {
		return false, nil
	}
	resp, err := client.EditDiscoverable(context.Background(), &graphpb.ActorEditDiscoverableRequest{
		Id:           id,
		Discoverable: discoverable,
	})
	if err != nil {
		return false, err
	}
	return resp.Changed, nil
}

// EditVerifiedDomain marks a profile verified for a domain, or takes the
// mark off with an empty one.
func (srv *ActorsGRPC) EditVerifiedDomain(id int64, domain string) (bool, error) {
	return srv.ProofLooked(id, domain, "")
}

// Why the daily look at a proof changes a profile's mark.
const (
	VerifiedLapsed     = "lapsed"
	VerifiedFoundAgain = "found_again"
)

// ProofLooked changes a profile's mark after the daily look at its proof.
func (srv *ActorsGRPC) ProofLooked(id int64, domain, reason string) (bool, error) {
	client, err := srv.getClient()
	if err != nil {
		return false, err
	}
	if client == nil {
		return false, nil
	}

	resp, err := client.EditVerifiedDomain(context.Background(), &graphpb.ActorEditVerifiedDomainRequest{
		Id:     id,
		Domain: domain,
		Reason: reason,
	})
	if err != nil {
		return false, err
	}
	return resp.Changed, nil
}

// EditFeatured features or unfeatures an actor.
func (srv *ActorsGRPC) EditFeatured(id int64, featured bool, viewer *entities.Viewer) (bool, error) {
	client, err := srv.getClient()
	if err != nil {
		return false, err
	}
	if client == nil {
		return false, nil
	}

	resp, err := client.EditFeatured(context.Background(), &graphpb.ActorEditFeaturedRequest{
		Id:       id,
		Featured: featured,
		Viewer:   viewerToGrpc(viewer),
	})
	if err != nil {
		return false, err
	}

	return resp.Changed, nil
}

// IsNotFeaturable reports whether the graph refused to feature an actor because
// it is disabled, archived or deleted.
//
// Here rather than in each service, because people and groups both answer it
// with the same 409. Matched on the message, which is all gRPC carries across —
// the same way isLastSuperAdmin reads its sentinel.
func IsNotFeaturable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "not_featurable")
}

// TouchLastVisit records that an actor just signed in.
//
// No viewer: the person is acting as themselves and the caller has already
// authenticated them.
func (srv *ActorsGRPC) TouchLastVisit(id int64) (bool, error) {
	client, err := srv.getClient()
	if err != nil {
		return false, err
	}
	if client == nil {
		return false, nil
	}

	resp, err := client.TouchLastVisit(context.Background(), &graphpb.ActorTouchLastVisitRequest{
		Id: id,
	})
	if err != nil {
		return false, err
	}

	return resp.Changed, nil
}

// viewerToGrpc maps a viewer for the actor RPCs.
//
// The four fields every one of them sends, in one place — they were repeated
// inline at each call site, which is how one of them came to omit a field.
func viewerToGrpc(viewer *entities.Viewer) *graphpb.Viewer {
	if viewer == nil {
		return &graphpb.Viewer{}
	}
	return &graphpb.Viewer{
		Id:               viewer.ID,
		PersonType:       viewer.PersonType,
		Email:            viewer.Email,
		Username:         viewer.Username,
		ModerationReason: viewer.Moderation.Reason,
		ModerationRule:   viewer.Moderation.Rule,
	}
}

// ReadContentPreferences is a person's choice for every kind of content
// warning.
func (srv *ActorsGRPC) ReadContentPreferences(personID int64) (map[string]string, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, errors.New("the graph service is not configured")
	}
	resp, err := client.ReadContentPreferences(context.Background(), &graphpb.ContentPreferencesReadRequest{PersonId: personID})
	if err != nil {
		return nil, err
	}
	return resp.GetChoices(), nil
}

// EditContentPreferences replaces a person's choices; a kind left out is
// Warn.
func (srv *ActorsGRPC) EditContentPreferences(personID int64, choices map[string]string) (map[string]string, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, errors.New("the graph service is not configured")
	}
	resp, err := client.EditContentPreferences(context.Background(), &graphpb.ContentPreferencesEditRequest{
		PersonId: personID,
		Choices:  choices,
	})
	if err != nil {
		return nil, err
	}
	return resp.GetChoices(), nil
}

// ReadWordFilters is a person's word filters (roadmap row 211 of
// anahita-web), in the order they were made.
func (srv *ActorsGRPC) ReadWordFilters(personID int64) ([]entities.WordFilter, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, errors.New("the graph service is not configured")
	}
	resp, err := client.ReadWordFilters(context.Background(), &graphpb.WordFiltersReadRequest{PersonId: personID})
	if err != nil {
		return nil, err
	}
	return WordFiltersFromGrpc(resp.GetFilters()), nil
}

// EditWordFilters replaces a person's word filters with these.
func (srv *ActorsGRPC) EditWordFilters(personID int64, filters []entities.WordFilter) ([]entities.WordFilter, error) {
	client, err := srv.getClient()
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, errors.New("the graph service is not configured")
	}
	resp, err := client.EditWordFilters(context.Background(), &graphpb.WordFiltersEditRequest{
		PersonId: personID,
		Filters:  WordFiltersToGrpc(filters),
	})
	if err != nil {
		return nil, err
	}
	return WordFiltersFromGrpc(resp.GetFilters()), nil
}

// ReadOldPosts is a person's choice to delete their old posts, and how
// many of their posts it takes tomorrow; with trying, that choice's count,
// the one saved left as it is.
func (srv *ActorsGRPC) ReadOldPosts(personID int64, trying *entities.OldPosts) (entities.OldPosts, int64, error) {
	client, err := srv.getClient()
	if err != nil {
		return entities.OldPosts{}, 0, err
	}
	if client == nil {
		return entities.OldPosts{}, 0, errors.New("the graph service is not configured")
	}
	req := &graphpb.OldPostsReadRequest{PersonId: personID}
	if trying != nil {
		req.Trying = OldPostsToProto(*trying)
	}
	resp, err := client.ReadOldPosts(context.Background(), req)
	if err != nil {
		return entities.OldPosts{}, 0, err
	}
	return OldPostsFromProto(resp), resp.GetWouldDelete(), nil
}

// EditOldPosts saves a person's choice to delete their old posts, and is
// what it is now, with its count.
func (srv *ActorsGRPC) EditOldPosts(personID int64, choice entities.OldPosts) (entities.OldPosts, int64, error) {
	client, err := srv.getClient()
	if err != nil {
		return entities.OldPosts{}, 0, err
	}
	if client == nil {
		return entities.OldPosts{}, 0, errors.New("the graph service is not configured")
	}
	resp, err := client.EditOldPosts(context.Background(), &graphpb.OldPostsEditRequest{
		PersonId: personID,
		Choice:   OldPostsToProto(choice),
	})
	if err != nil {
		return entities.OldPosts{}, 0, err
	}
	return OldPostsFromProto(resp), resp.GetWouldDelete(), nil
}

// OldPostsToProto is a choice as the graph service takes it.
func OldPostsToProto(o entities.OldPosts) *graphpb.OldPosts {
	out := &graphpb.OldPosts{
		AfterDays:       o.AfterDays,
		KeepPinned:      o.KeepPinned,
		KeepSaved:       o.KeepSaved,
		KeepArticles:    o.KeepArticles,
		MinInteractions: o.MinInteractions,
	}
	if !o.StartsAt.IsZero() {
		out.StartsAt = o.StartsAt.Unix()
	}
	return out
}

// OldPostsFromProto is a choice as the graph service gives it.
func OldPostsFromProto(p *graphpb.OldPosts) entities.OldPosts {
	if p == nil {
		return entities.DefaultOldPosts()
	}
	out := entities.OldPosts{
		AfterDays:       p.GetAfterDays(),
		KeepPinned:      p.GetKeepPinned(),
		KeepSaved:       p.GetKeepSaved(),
		KeepArticles:    p.GetKeepArticles(),
		MinInteractions: p.GetMinInteractions(),
	}
	if p.GetStartsAt() > 0 {
		out.StartsAt = time.Unix(p.GetStartsAt(), 0).UTC()
	}
	return out
}
