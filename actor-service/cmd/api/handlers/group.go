package handlers

import (
	"actor/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/permissions"
	"anahita-libs/policy"
	"anahita-libs/requests"
	"anahita-libs/responses"
	"github.com/google/uuid"

	"anahita-libs/validators"
	"errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"log"
	"net/http"
	"time"

	"github.com/gosimple/slug"
	"github.com/labstack/echo/v4"

	an_constants "anahita-libs/constants"
	an_handlers "anahita-libs/handlers"
)

// groupHandler serves an actor that is looked after by administrators and
// followed by people: a group, and an event, which is the same thing with a
// time and a place. Which of the two it serves is its nodeType, and every
// read is narrowed to it, so an event's id on /groups/ is not found.
type groupHandler struct {
	*Env
	nodeType string
	// The service name stored on the node, which is also part of where its
	// pictures are kept.
	service string
}

// NewGroupHandler serves groups.
func NewGroupHandler(env *Env) *groupHandler {
	return &groupHandler{
		Env:      env,
		nodeType: constants.NodeActorGroupType,
		service:  constants.GroupService,
	}
}

// Browse returns a list of group
// remoteTypes are the types a group, a channel or an event of this
// server's kind has on other servers. Only groups have one.
var remoteTypes = map[string]string{
	constants.NodeActorGroupType: an_constants.NodeActorActivityPubGroupEntityType,
}

// typesFrom is what a list asks for: those here, those from other servers
// or both (requests.ActorBrowseRequest.From). A kind with no counterpart
// elsewhere is listed as it is here, whatever is asked.
func (h *groupHandler) typesFrom(from string) []string {
	remote, ok := remoteTypes[h.nodeType]
	if !ok {
		return []string{h.nodeType}
	}
	switch from {
	case "remote":
		return []string{remote}
	case "all":
		return []string{h.nodeType, remote}
	}
	return []string{h.nodeType}
}

func (h *groupHandler) Browse(c echo.Context) error {
	var (
		err    error
		req    = requests.NewGroupBrowseRequest()
		gReq   = services.NewActorGRPCRequest().Browse
		viewer = getViewer(c)
	)

	if ok, err := h.Perms.Groups.CanBrowse(viewer); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	resp := &responses.List[any]{Data: []any{}}
	req.Limit = requests.PageSize(req.Limit)
	resp.Pagination.Limit = req.Limit
	resp.Pagination.Offset = req.Offset

	gReq.Types = h.typesFrom(req.From)
	// Those from other servers are the ones somebody here follows: what
	// people here chose, not every group this server has heard of.
	gReq.FollowedHereIfRemote = len(gReq.Types) > 1 || gReq.Types[0] != h.nodeType
	gReq.Offset = req.Offset
	gReq.Limit = req.Limit
	gReq.Search = req.Search
	gReq.Ordering = req.Ordering
	gReq.Direction = req.Direction
	gReq.Disabled = req.Disabled
	gReq.Featured = req.Featured
	gReq.Unfollowed = req.Unfollowed
	gReq.Explore = req.Explore
	gReq.ExploreMinFollowers = h.exploreMinFollowers()
	gReq.IncludeAskable = listsAskable(viewer, req.Featured, req.Disabled)
	// A person's Administering tab: the groups or channels they look after
	// (the user, 2026-12-12). It was sent and not read, so the tab listed
	// them all.
	gReq.AdministeredBy = req.AdministeredBy()
	// Their Following tab: what they follow, here and elsewhere alike
	// (the user, 2026-12-12). It was sent and not read either.
	gReq.FollowedBy = req.FollowedBy(viewer.ID)
	gReq.Ordering = req.GraphOrdering(c.QueryParam("ordering") != "")
	if err := c.Validate(gReq); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	resp.Pagination.Total, err = h.Srv.ActorsGRPC.Count(gReq, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	nodes, err := h.Srv.ActorsGRPC.Browse(gReq, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	if len(nodes) == 0 {
		return c.JSON(http.StatusOK, resp)
	}

	for _, node := range nodes {
		if node.Restricted {
			continue
		}
		if err = h.onAfterFetched(c, node); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}

	batchPresignPaths(h.Env, nodes)

	// Each a group, or what is shown of one the viewer may only ask to
	// follow (LimitedActor, marked restricted).
	actorResp := &responses.ActorResponse{}
	for _, node := range nodes {
		if node.Restricted {
			resp.Data = append(resp.Data, responses.NewLimitedActor(node, node.IsFollowRequestedByViewer))
			continue
		}
		resp.Data = append(resp.Data, actorResp.MapNodeItem(node))
	}

	return c.JSON(http.StatusOK, resp)
}

// Read returns a group
func (h *groupHandler) Read(c echo.Context) error {
	var (
		req    = requests.NewActorRequest().Read
		viewer = getViewer(c)
	)

	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	actor, err := h.readFromAnywhere(req.ID, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	actorAccessCtx, err := h.getActorAccessContext(actor, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.Perms.Actors.CanRead(actorAccessCtx); !ok {
		// As for a person: a group that lets people ask shows its name
		// and picture to somebody it would otherwise refuse.
		if limited := limitedProfile(h.Env, actor, actorAccessCtx); limited != nil {
			return c.JSON(http.StatusOK, limited)
		}
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	if err = h.onAfterFetched(c, actor); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	batchPresignPaths(h.Env, []*entities.AnahitaNode{actor})
	batchPresignPaths(h.Env, actor.Administrators)

	actorResp := &responses.ActorResponse{}
	resp := actorResp.MapNode(actor)

	return c.JSON(http.StatusOK, resp)
}

// Edit updates a group's details
func (h *groupHandler) Edit(c echo.Context) error {
	var (
		req    = requests.NewActorRequest().Edit
		viewer = getViewer(c)
	)

	if err := c.Bind(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	// Normalise before validating: people type "example.com", and http_url
	// requires a scheme. Doing it afterwards would mean the scheme rule
	// never saw the value it exists to check.
	req.WebsiteURL = validators.NormalizeWebsiteURL(req.WebsiteURL)

	if err := c.Validate(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	actor, err := h.Srv.ActorsGRPC.ReadOfType(req.ID, h.nodeType, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	actorAccessCtx, err := h.getActorAccessContext(actor, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.Perms.Actors.CanEdit(actorAccessCtx); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	// The address follows the name when the name changes, and only then:
	// a group made of a chat keeps its UUID until it is renamed.
	if req.Name != actor.Name {
		actor.Alias = slug.Make(req.Name)
	}
	actor.Name = req.Name
	actor.Body = req.Body
	actor.WebsiteURL = req.WebsiteURL
	actor.Enabled = req.Enabled
	actor.ModifiedBy = viewer.ID
	_, err = h.Srv.ActorsGRPC.Edit(actor, viewer)
	if nameTaken(err) {
		return refuseNameTaken(c)
	}
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	actor, err = h.Srv.ActorsGRPC.ReadOfType(req.ID, h.nodeType, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	if err = h.onAfterFetched(c, actor); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	batchPresignPaths(h.Env, []*entities.AnahitaNode{actor})
	batchPresignPaths(h.Env, actor.Administrators)

	actorResp := &responses.ActorResponse{}
	resp := actorResp.MapNode(actor)

	return c.JSON(http.StatusOK, resp)
}

// Add adds a group
func (h *groupHandler) Add(c echo.Context) error {
	var (
		err    error
		req    = requests.NewActorRequest().Add
		viewer = getViewer(c)
	)

	// A kind the instance does not offer is not made (instance.json,
	// roadmap row 139), whoever asks.
	if kind := h.kind(); !an_handlers.ProfileOffered(h.Srv.GraphGRPC, kind) {
		return an_handlers.RefuseOff(c, kind)
	}

	if err = c.Bind(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	// Normalise before validating: people type "example.com", and http_url
	// requires a scheme. Doing it afterwards would mean the scheme rule
	// never saw the value it exists to check.
	req.WebsiteURL = validators.NormalizeWebsiteURL(req.WebsiteURL)

	if err = c.Validate(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	// A group to take a chat in is its followers' alone, whatever was asked
	// (plans/done/direct-messages.md, Part 3, item 17).
	fromChat := req.FromChat && h.nodeType == an_constants.NodeActorGroupEntityType
	if fromChat {
		req.Access = an_constants.AnahitaAccessFollowers
	}

	access, allowed := newGroupAccess(req.Access)
	if !allowed {
		log.Printf("refused: this installation does not allow a group to be made %q", req.Access)
		return an_handlers.RefuseAccess(c, policy.Allowed([]string{
			an_constants.AnahitaAccessPublic, an_constants.AnahitaAccessRegistered,
			an_constants.AnahitaAccessFollowers, an_constants.AnahitaAccessAdmins,
		}))
	}

	// Create the group entity
	actor := entities.NewAnahitaNode()
	actor.Access = access
	actor.Name = req.Name
	actor.Body = req.Body
	actor.WebsiteURL = req.WebsiteURL
	actor.Enabled = req.Enabled
	if fromChat {
		actor.Meta = permissions.WithFromChat(actor.Meta)
		// Its address is its own whatever its name, so making it never
		// asks for another.
		actor.Alias = chatGroupAlias()
	}

	actor, status := h.create(actor, viewer, false)
	if status != 0 {
		return refuseCreate(c, status)
	}

	if err = h.onAfterFetched(c, actor); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	batchPresignPaths(h.Env, []*entities.AnahitaNode{actor})
	batchPresignPaths(h.Env, actor.Administrators)

	actorResp := &responses.ActorResponse{}
	resp := actorResp.MapNode(actor)

	return c.JSON(http.StatusCreated, resp)
}

// newGroupAccess is who can see a group being made, from what was asked:
// only its administrators when nothing was, as before the form asked. An
// installation that allows nothing new to be public refuses a public group.
func newGroupAccess(requested string) (string, bool) {
	if requested == "" {
		return an_constants.AnahitaAccessAdmins, true
	}
	if !policy.AllowsAccess(requested) {
		return "", false
	}
	return an_handlers.DetermineActorNodeAccess(requested), true
}

// create makes an actor of this handler's kind from the fields given, with
// the viewer as its first administrator and its first follower. It answers
// the actor as stored, or the status to refuse with.
//
// Shared by groups and events, which differ in what they are given, not in
// how they come to be.
//
// allowed says the caller has already established that this viewer may make
// this one, so the installation's setting for who may make an actor is not
// asked: an event made for a group by that group's administrator. They
// still have to be signed in with the scope to write actors.
func (h *groupHandler) create(actor *entities.AnahitaNode, viewer *entities.Viewer, allowed bool) (*entities.AnahitaNode, int) {
	actor.Type = h.nodeType
	actor.Service = h.service
	if actor.Alias == "" {
		actor.Alias = slug.Make(actor.Name)
	}
	actor.CreatedBy = viewer.ID
	actor.ModifiedBy = viewer.ID

	actorAccessCtx, err := h.getActorAccessContext(actor, viewer)
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError
	}
	if allowed {
		if !viewer.Authenticated || viewer.ID <= 0 || !viewer.HasScope(an_constants.OAuthScopeActorsWrite) {
			return nil, http.StatusForbidden
		}
	} else if ok, err := h.Perms.Actors.CanAdd(actorAccessCtx); !ok {
		log.Println(err)
		return nil, http.StatusForbidden
	}

	actor, err = h.Srv.ActorsGRPC.Add(actor, viewer)
	if nameTaken(err) {
		return nil, http.StatusConflict
	}
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError
	}

	// Add the viewer as its administrator
	admin, err := h.Srv.ActorsGRPC.ReadOfType(viewer.ID, an_constants.NodeActorPersonEntityType, viewer)
	if err != nil {
		log.Println(err)
		return nil, http.StatusNotFound
	}

	actor, err = h.Srv.ActorsGRPC.ReadOfType(actor.ID, h.nodeType, viewer)
	if err != nil {
		log.Println(err)
		return nil, http.StatusNotFound
	}

	admin, err = h.Srv.ActorAdminsGRPC.Add(actor, admin, viewer)
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError
	}

	// And as its first follower: the person follows the actor. These were
	// the other way round, so a new group was made to follow whoever made
	// it and its maker followed nothing.
	followReq := services.NewSocialgraphFollowRequest().Add
	followReq.Source = admin
	followReq.Target = actor
	followReq.Viewer = viewer
	if err := h.Srv.SocialgraphFollowGRPC.Add(followReq); err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError
	}

	return actor, 0
}

// chatGroupAlias is the address of a group made of a chat: a UUID, which
// no other profile has, since a chat's name seldom is nobody else's. It
// follows the name only when the group is renamed.
func chatGroupAlias() string {
	return uuid.NewString()
}

// RefusedNameTaken is a name whose address, made from it, is another
// profile's already: every profile's address is its own, people's too.
const RefusedNameTaken = "name_taken"

// nameTaken says whether the graph refused a profile because its address,
// made from its name, is somebody else's.
func nameTaken(err error) bool {
	return err != nil && status.Code(err) == codes.AlreadyExists
}

// refuseNameTaken asks for another name.
func refuseNameTaken(c echo.Context) error {
	return c.JSON(http.StatusConflict, responses.Refusal{
		Error:       RefusedNameTaken,
		Description: "another profile has the address this name makes; choose another name",
	})
}

// refuseCreate answers what create refused with: a name taken in words,
// anything else by its status.
func refuseCreate(c echo.Context, st int) error {
	if st == http.StatusConflict {
		return refuseNameTaken(c)
	}
	return c.NoContent(st)
}

// Restore reverses a soft delete, within the grace period.
//
//	POST /groups/:id/restore
//
// A person restores their own account by signing in — the password is the
// proof and the login page offers it. A group cannot sign in, so its
// administrators restore it here instead, from the group's own settings page,
// which stays reachable while the group is only marked deleted.
//
// Gated on CanDelete, the same permission as deleting: undoing an action should
// never require more authority than doing it did.
//
// Status codes:
//
//	200 — restored
//	400 — bad id
//	403 — not permitted; `deleted_by_administrators` when the server's
//	      administrators deleted it, which only they, or an accepted appeal,
//	      undo (anahita-web row 158)
//	404 — no such group, or the grace period has already run out
//	500 — graph failure
func (h *groupHandler) Restore(c echo.Context) error {
	var (
		err    error
		req    = requests.NewActorRequest().Delete
		viewer = getViewer(c)
	)

	if err = c.Bind(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	if err = c.Validate(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	actor, err := h.Srv.ActorsGRPC.ReadOfType(req.ID, h.nodeType, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	actorAccessCtx, err := h.getActorAccessContext(actor, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.Perms.Groups.CanDelete(actorAccessCtx); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	restored, err := h.Srv.ActorsGRPC.Restore(actor.ID, viewer)
	if errors.Is(err, services.ErrDeletedByAdministrators) {
		return c.JSON(http.StatusForbidden, responses.Refusal{Error: err.Error()})
	}
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	// Nothing to restore: the sweeper reached it first, or it was never
	// deleted. 404 rather than 200 — telling the caller a group is back when
	// it is gone for good is the one wrong answer here.
	if !restored {
		log.Printf("group restore: nothing to restore (group=%d)", actor.ID)
		return c.NoContent(http.StatusNotFound)
	}

	log.Printf("group restore: restored (group=%d by=%d)", actor.ID, viewer.ID)

	actorResp := &responses.ActorResponse{}

	return c.JSON(http.StatusOK, actorResp.MapNode(actor))
}

// Delete soft-deletes a group.
//
// The NOTE that stood here — "this should be a soft delete and we should not
// delete the group" — is now true: ActorsGRPC.Delete marks and disables rather
// than purging, and the sweeper does the destructive part once the grace period
// has expired.
func (h *groupHandler) Delete(c echo.Context) error {
	var (
		err    error
		req    = &requests.ActorModeratedRequest{}
		viewer = getViewer(c)
	)

	if err = c.Bind(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	if err = c.Validate(req); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	actor, err := h.Srv.ActorsGRPC.ReadOfType(req.ID, h.nodeType, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	actorAccessCtx, err := h.getActorAccessContext(actor, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.Perms.Groups.CanDelete(actorAccessCtx); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	// Prove it, don't just be signed in.
	//
	// Deleting a group takes a shared space away from everybody in it, and
	// takes their posts with it when the grace period ends. That it belongs to
	// several people is the argument FOR the gate rather than against: the
	// person clicking is spending other people's content, not only their own.
	//
	// Keyed on the viewer — the administrator doing it is who has to prove it.
	if err := h.requireStepUp(viewer.ID); err != nil {
		log.Println("group delete:", err)
		return stepUpRefusal(c, err)
	}

	// Why, when an administrator does it to what is not theirs (row 158).
	if !an_handlers.TakeModeration(viewer, req.Moderation) {
		return an_handlers.RefuseReason(c)
	}

	if err = h.Srv.ActorsGRPC.Delete(actor.ID, viewer); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	// One proof authorises one deletion.
	h.clearStepUp(viewer.ID)

	return c.NoContent(http.StatusOK)
}

// onAfterFetched is called after a group is fetched
// Archive marks a group archived. Permanent, and destroys nothing.
//
//	POST /groups/:id/archive
//
// For a group whose project has ended. Its posts stay readable at their URLs
// forever; what stops is the group being live — it leaves feeds, suggestions
// AND search, which a person's archive does not. That difference is the whole
// reason the search rule is type-aware: a finished group should stop competing
// with live spaces, while a memorial must stay findable.
//
// A group administrator may do this, unlike the hard delete. It destroys
// nothing, so the group's own administrators are the right people to decide it
// is finished — and unlike deletion there is no thirty-day window to change
// their mind in, which is what the step-up and the confirmation are for.
func (h *groupHandler) Archive(c echo.Context) error {
	var (
		req    = &requests.ActorModeratedRequest{}
		viewer = getViewer(c)
	)

	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	actor, err := h.Srv.ActorsGRPC.ReadOfType(req.ID, h.nodeType, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	actorAccessCtx, err := h.getActorAccessContext(actor, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.Perms.Groups.CanDelete(actorAccessCtx); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	if err := h.requireStepUp(viewer.ID); err != nil {
		log.Println("group archive:", err)
		return stepUpRefusal(c, err)
	}

	// Why, when an administrator does it to what is not theirs (row 158).
	if !an_handlers.TakeModeration(viewer, req.Moderation) {
		return an_handlers.RefuseReason(c)
	}

	archived, err := h.Srv.ActorsGRPC.Archive(actor.ID, viewer)
	if err != nil {
		log.Println("group archive:", err)
		return c.NoContent(http.StatusInternalServerError)
	}

	h.clearStepUp(viewer.ID)

	if !archived {
		return c.NoContent(http.StatusNoContent)
	}

	return c.NoContent(http.StatusOK)
}

// EditEnabled turns a group on or off. Reversible.
//
//	PATCH /groups/:id/enabled
//
// Administrators only — site administrators, not the group's. Disabling is a
// moderation action taken against a group; archiving is what its own
// administrators reach for when it is finished.
func (h *groupHandler) EditEnabled(c echo.Context) error {
	// ONE bind, into one struct carrying both the path parameter and the body.
	//
	// echo's Bind consumes the request body, so calling it twice leaves the
	// second call reading nothing — the path id arrived and `enabled` was
	// always nil, which this handler then reported as a malformed request. It
	// refused every call, including its own correct ones.
	var req EnabledRequest

	viewer := getViewer(c)

	if err := c.Bind(&req); err != nil {
		log.Println("group set-enabled bind:", err)
		return c.NoContent(http.StatusBadRequest)
	}
	if req.ID == 0 || req.Enabled == nil {
		log.Println("group set-enabled: missing id or enabled field")
		return c.NoContent(http.StatusBadRequest)
	}

	if viewer == nil || !viewer.IsAdmin() {
		log.Println("group set-enabled: refused, viewer is not an administrator")
		return c.NoContent(http.StatusForbidden)
	}

	actor, err := h.Srv.ActorsGRPC.ReadOfType(req.ID, h.nodeType, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	// Why, when an administrator does it to what is not theirs (row 158).
	if !an_handlers.TakeModeration(viewer, req.Moderation) {
		return an_handlers.RefuseReason(c)
	}

	changed, err := h.Srv.ActorsGRPC.EditEnabled(actor.ID, *req.Enabled, viewer)
	if err != nil {
		log.Println("group set-enabled:", err)
		return c.NoContent(http.StatusInternalServerError)
	}

	if !changed {
		return c.NoContent(http.StatusNoContent)
	}

	return c.NoContent(http.StatusOK)
}

// EditFeatured features or unfeatures a group: the accounts onboarding offers
// a new member to follow.
//
//	PATCH /groups/:id/featured   { "featured": true | false }
//
// SUPER ADMINISTRATORS ONLY. Featuring is a statement by the installation, not
// by one group's administrators — who would otherwise all feature their own.
//
// 200: changed
// 204: already in that state
// 409: featuring a group that is disabled, archived or deleted
func (h *groupHandler) EditFeatured(c echo.Context) error {
	// One bind, for the reason SetEnabled gives.
	var req FeaturedRequest

	viewer := getViewer(c)

	if err := c.Bind(&req); err != nil {
		log.Println("group set-featured bind:", err)
		return c.NoContent(http.StatusBadRequest)
	}
	if req.ID == 0 || req.Featured == nil {
		log.Println("group set-featured: missing id or featured field")
		return c.NoContent(http.StatusBadRequest)
	}

	if viewer == nil || !viewer.IsSuperAdmin() {
		log.Println("group set-featured: refused, viewer is not a super administrator")
		return c.NoContent(http.StatusForbidden)
	}

	actor, err := h.Srv.ActorsGRPC.ReadOfType(req.ID, h.nodeType, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	changed, err := h.Srv.ActorsGRPC.EditFeatured(actor.ID, *req.Featured, viewer)
	if err != nil {
		if services.IsNotFeaturable(err) {
			return refuseNotFeaturable(c)
		}
		log.Println("group set-featured:", err)
		return c.NoContent(http.StatusInternalServerError)
	}

	if !changed {
		return c.NoContent(http.StatusNoContent)
	}

	return c.NoContent(http.StatusOK)
}

// DeletionCounts reports what deleting this group would cost.
//
//	GET /groups/:id/deletion-counts
//
// Shown in the Danger zone before the confirmation. A group holds other
// people's content — that is what a group IS — so the figures matter more here
// than on a personal profile: the person clicking is spending posts and
// discussions somebody else wrote.
//
// Gated on the same permission as the deletion, not a weaker read permission.
// If you may not delete the group, you may not enumerate what is in it.
//
// No step-up. This is a read that changes nothing, and requiring a proof to
// see the consequences before deciding would put the friction in the wrong
// place — somebody would authenticate to find out they did not want to.
func (h *groupHandler) DeletionCounts(c echo.Context) error {
	var (
		req    = requests.NewActorRequest().Delete
		viewer = getViewer(c)
	)

	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	actor, err := h.Srv.ActorsGRPC.ReadOfType(req.ID, h.nodeType, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	actorAccessCtx, err := h.getActorAccessContext(actor, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.Perms.Groups.CanDelete(actorAccessCtx); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	counts, err := h.Srv.ActorsGRPC.ReadDeletionCounts(actor.ID, viewer)
	if err != nil || counts == nil {
		log.Println("deletion counts:", err)
		return c.NoContent(http.StatusInternalServerError)
	}

	// "Following" and "groups administered" are omitted rather than sent as
	// zero: a group follows nobody and administers nothing, so the fields would
	// be permanently zero and the dialog would have to know to hide them.
	// Better that the shape says what a group has.
	resp := &GroupDeletionCounts{
		Posts:     counts.Posts,
		Replies:   counts.Replies,
		Followers: counts.Followers,
		Admins:    counts.Admins,
	}

	if counts.MemberSinceUnix > 0 {
		resp.MemberSince = time.Unix(counts.MemberSinceUnix, 0).UTC().Format(time.RFC3339)
	}

	return c.JSON(http.StatusOK, resp)
}

func (h *groupHandler) onAfterFetched(c echo.Context, item *entities.AnahitaNode) error {
	var (
		err    error
		viewer = getViewer(c)
	)

	actorAccessCtx, err := h.getActorAccessContext(item, viewer)
	if err != nil {
		return err
	}

	// Setting Features
	item.Features, err = item.GetFeatures()
	if err != nil {
		log.Println("Error fetching features for actor:", err)
	}

	rel := actorAccessCtx.ActorViewerRel
	item.IsLeadingViewer = rel.IsLeading
	item.IsFollowingViewer = rel.IsFollowing
	// Whether the viewer administers the group. This was set to true for
	// everybody, so the web app treated every viewer as an administrator of
	// every group it showed.
	item.IsAdminedByViewer = rel.HasAdmin
	item.IsSubscribedByViewer = toldOfPosts(h.Env, viewer, item.ID, rel.IsLeading || rel.HasAdmin)
	item.Authorized.Edit, _ = h.Perms.Groups.CanEdit(actorAccessCtx)
	item.Authorized.Delete, _ = h.Perms.Groups.CanDelete(actorAccessCtx)
	item.Authorized.Administration, _ = h.Perms.Groups.CanAdministrate(actorAccessCtx)
	item.Administrators, _ = h.Srv.ActorAdminsGRPC.Browse(item.ID)

	// What the viewer may add, from the checks the services enforce, so the
	// web app offers only the composers and the add-follower control that
	// will work.
	item.Authorized.Composers = permissions.Composers(viewer, item, rel)
	item.Authorized.Asks = permissions.Asks(viewer, item, rel)
	item.Authorized.Audiences = permissions.PostAudiences(viewer, item, rel)
	addFollower := permissions.CanAddOthersAsFollowers(viewer, item, rel)
	item.Authorized.AddFollower = &addFollower
	// What only an event has: when, how many, who is going.
	if h.nodeType == an_constants.NodeActorEventEntityType {
		h.setEventDetails([]*entities.AnahitaNode{item}, viewer)
	}

	invite := permissions.CanInvite(viewer, item, rel)
	item.Authorized.Invite = &invite
	// And whether the viewer has themselves been invited, to answer here.
	item.IsInvitedViewer = rel.HasInvite

	// A group of another server is looked at, followed and posted in by
	// its followers here, as its server lets them (roadmap row 73), and
	// nothing else: nobody here changes it, runs it, invites to it or adds
	// followers to it, an administrator included.
	if item.IsRemote() {
		item.Authorized.Edit = false
		item.Authorized.Delete = false
		item.Authorized.Administration = false
		item.Authorized.Asks = []string{}
		noOne := false
		item.Authorized.AddFollower = &noOne
		item.Authorized.Invite = &noOne
		item.Administrators = nil
	}

	return nil
}

// toldOfPosts says whether the viewer is told of this profile's new posts,
// for whoever follows it or looks after it (roadmap row 146): Following's
// menu turns it on and off. One question, only for them.
func toldOfPosts(env *Env, viewer *entities.Viewer, actorID int64, follows bool) bool {
	if !follows || viewer == nil || viewer.ID <= 0 || env.Srv.SubscriptionsGRPC == nil {
		return false
	}
	told, err := env.Srv.SubscriptionsGRPC.IsSubscribedTo(viewer.ID, actorID)
	if err != nil {
		log.Println("whether the viewer is told of the posts:", err)
		return false
	}
	return told
}

// readFromAnywhere reads a profile of this handler's kind, here or of
// another server, which is read at the same address and is read and
// answered alone: a group (roadmap row 73, phase 5) or an event (roadmap
// row 200). Nothing else is done to one from elsewhere here.
func (h *groupHandler) readFromAnywhere(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	actor, err := h.Srv.ActorsGRPC.ReadOfType(id, h.nodeType, viewer)
	if err == nil {
		return actor, nil
	}
	switch h.nodeType {
	case constants.NodeActorGroupType:
		return h.Srv.ActorsGRPC.ReadOfType(id, an_constants.NodeActorActivityPubGroupEntityType, viewer)
	case an_constants.NodeActorEventEntityType:
		return h.Srv.ActorsGRPC.ReadOfType(id, an_constants.NodeActorActivityPubEventEntityType, viewer)
	}
	return nil, err
}
