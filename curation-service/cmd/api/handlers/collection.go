package handlers

import (
	"log"
	"net/http"
	"time"

	libs "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/permissions"
	"anahita-libs/posts"
	"anahita-libs/requests"
	"anahita-libs/responses"
	"anahita-libs/timelines"
	"curation/constants"

	"github.com/gosimple/slug"
	"github.com/labstack/echo/v4"
)

// A collection is a post that holds other posts, in an order its editors
// choose (docs/collections.md). It is a media node like any other: its
// title is its name, its description its body, its cover an article's;
// its items are citation edges from it to each post (items.go).

// CollectionHandler serves one kind of collection: a collection or a
// timeline.
type CollectionHandler struct {
	*Env
	kind constants.Kind
}

// CollectionAddRequest is a new collection, empty: posts are put in it
// afterwards, one at a time. Made where posts are found, with Add to
// collection, as a draft: seen by whoever made it alone, and sent nowhere,
// until it is published (POST /collections/{id}/publish; the user,
// 2026-12-07).
type CollectionAddRequest struct {
	// The profile it is made on.
	OwnerID int64 `param:"owner_id" validate:"required,numeric"`
	// Its title.
	Title string `json:"title" form:"title" validate:"required,max=100"`
	// What it gathers, as Markdown, if it says.
	Content string `json:"content" form:"content" validate:"omitempty,max=8000"`
	// Who may see it (permissions.md). The widest the installation allows
	// when left out.
	Access string `json:"access" form:"access" validate:"omitempty,oneof=public registered followers leaders mutuals admins myself"`
	// The language it is written in, as a BCP 47 tag: "en", "fr-CA".
	Language string `json:"language" form:"language" validate:"omitempty,max=12"`
	// Who may reply: "anyone", "nobody", or any of "followers", "following"
	// and "mentioned" joined by commas. Left out, anyone the profile lets.
	ReplyAccess string `json:"reply_access" form:"reply_access" validate:"omitempty,max=64"`
	// Who may quote it: "anyone", "followers" or "nobody". Left out, the
	// author's own setting applies.
	QuotePolicy string `json:"quote_policy" form:"quote_policy" validate:"omitempty,max=16"`
	// Begun as a draft: seen by whoever made it alone, listed in their
	// drafts (`drafts=1`), told of to nobody and sent nowhere until it is
	// published. Its audience is the one it will have then.
	Draft bool `json:"draft" form:"draft"`
	// A timeline's: read newest first. Oldest first when left out. A
	// collection has no such setting.
	NewestFirst bool `json:"newest_first" form:"newest_first"`
	// A timeline's: the posts it gathers as it is made, generated
	// (generate.go). Made with it, it is a draft.
	Generate *GenerateRequest `json:"generate"`
}

// NewCollectionAddRequest is a collection as the handler starts it: open
// to as many as the installation lets, as any post.
func NewCollectionAddRequest() *CollectionAddRequest {
	return &CollectionAddRequest{Access: requests.NewMediumRequest().Add.Access}
}

// CollectionEditRequest changes what a collection says of itself.
type CollectionEditRequest struct {
	// The collection's id.
	ID int64 `param:"id" validate:"required,numeric"`
	// Its title.
	Title string `json:"title" form:"title" validate:"required,max=100"`
	// What it gathers, as Markdown.
	Content string `json:"content" form:"content" validate:"omitempty,max=8000"`
	// The language it is written in, as a BCP 47 tag.
	Language string `json:"language" form:"language" validate:"omitempty,max=12"`
	// A timeline's: read newest first, or oldest first. Left out, as it
	// was. A collection has no such setting.
	NewestFirst *bool `json:"newest_first" form:"newest_first"`
}

// Browse lists a profile's collections, as the viewer may see them.
func (h *CollectionHandler) Browse(c echo.Context) error {
	var (
		req    = requests.NewMediumRequest().Browse
		gReq   = services.NewMediaGRPCRequest().Browse
		viewer = getViewer(c)
	)

	if ok, err := h.Perms.Media.CanBrowse(viewer); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	resp := &responses.List[*responses.MediumNodeItem]{Data: []*responses.MediumNodeItem{}}
	req.Limit = requests.PageSize(req.Limit)
	resp.Pagination.Limit = req.Limit
	resp.Pagination.Offset = req.Offset

	gReq.Types = []string{h.kind.Type}
	gReq.Offset = req.Offset
	gReq.Limit = req.Limit
	gReq.Ordering = req.Ordering
	gReq.Direction = req.Direction
	gReq.Disabled = req.Disabled
	gReq.OwnerID = req.OwnerID
	// The viewer's own drafts here instead, when asked.
	gReq.Drafts = req.Drafts
	if err := c.Validate(gReq); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusBadRequest)
	}

	var err error
	resp.Pagination.Total, err = h.Srv.MediaGRPC.Count(gReq, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	nodes, err := h.Srv.MediaGRPC.Browse(gReq, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if len(nodes) == 0 {
		return c.JSON(http.StatusOK, resp)
	}

	for _, node := range nodes {
		if err := h.onAfterFetched(c, node); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}
	batchPresignPaths(h.Env, nodes)
	an_handlers.SetListPostFlags(c, h.Srv.ActorsGRPC, h.Srv.SocialgraphGRPC, nodes, viewer)

	resp.Data = (&responses.MediumNodeResponse{}).MapMediumNodeItems(nodes)
	return c.JSON(http.StatusOK, resp)
}

// Read is one collection, without its items: they are read a page at a
// time (Items).
func (h *CollectionHandler) Read(c echo.Context) error {
	var (
		req    = requests.NewMediumRequest().Read
		viewer = getViewer(c)
	)
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	collection, status := h.readCollection(req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	return h.answerPost(c, collection)
}

// Add makes a collection, empty.
func (h *CollectionHandler) Add(c echo.Context) error {
	var (
		req    = NewCollectionAddRequest()
		viewer = getViewer(c)
	)

	// Not where the instance does not offer them (instance.json, roadmap
	// row 139).
	if !an_handlers.PostOffered(h.Srv.GraphGRPC, h.kind.Name) {
		return an_handlers.RefuseOff(c, h.kind.Name)
	}
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	owner, err := h.Srv.ActorsGRPC.Read(req.OwnerID, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}

	// A generated timeline's posts are gathered first, so that terms that cannot be
	// make nothing. A timeline's alone.
	var found *gathered
	if req.Generate != nil {
		if !h.kind.Dated {
			return c.NoContent(http.StatusBadRequest)
		}
		if err := c.Validate(req.Generate); err != nil {
			return c.NoContent(http.StatusBadRequest)
		}
		if h.gatheringExceeded(viewer) {
			return c.NoContent(http.StatusTooManyRequests)
		}
		if found = h.gather(req.Generate, viewer, owner.ID, time.Now()); found.status != 0 {
			if found.refusal != nil {
				return c.JSON(found.status, found.refusal)
			}
			return c.NoContent(found.status)
		}
		if found.tooMany {
			return c.JSON(http.StatusUnprocessableEntity, responses.Refusal{
				Error:       ErrTooManyPosts,
				Description: "more than a timeline holds: the terms or the times are to be narrowed",
			})
		}
		if refusal := h.recordingRefusal(req.Generate, time.Now()); refusal != nil {
			return c.JSON(http.StatusUnprocessableEntity, refusal)
		}
		req.Draft = true
	}

	medium := entities.NewAnahitaNode()
	medium.Type = h.kind.Type
	medium.Service = constants.CurationService
	medium.OwnerID = owner.ID
	medium.OwnerType = owner.Type
	medium.Owner = owner
	medium.CreatedBy = viewer.ID
	medium.ModifiedBy = viewer.ID
	medium.Name = req.Title
	medium.Alias = slug.Make(req.Title)
	medium.Body = req.Content
	medium.Enabled = true
	medium.CommentStatus = true
	medium.Draft = req.Draft
	if h.kind.Dated && req.NewestFirst {
		medium.Meta = timelines.WithNewestFirst(medium.Meta, true)
	}

	// The language the author says it is written in. Not saying is not an
	// error; a tag that is not one is.
	if language, valid := an_handlers.RequestLanguage(req.Language); !valid {
		return an_handlers.RefuseLanguage(c)
	} else if language != "" {
		medium.Language = language
	}

	if replyAccess, valid := an_handlers.RequestReplyAccess(req.ReplyAccess); !valid {
		return an_handlers.RefuseReplyAccess(c)
	} else if replyAccess != "" {
		an_handlers.SetReplyAccess(medium, replyAccess)
	}
	if quotePolicy, valid := an_handlers.RequestQuotePolicy(req.QuotePolicy); !valid {
		return an_handlers.RefuseQuotePolicy(c)
	} else if quotePolicy != "" {
		medium.QuotePolicy = quotePolicy
	}

	medium.Access = an_handlers.DetermineMediumNodeAccess(req.Access, owner.Access)

	mediumAccessCtx, err := h.getMediumAccessContext(medium, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.Perms.Media.CanAdd(mediumAccessCtx); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	// The audience has to be one this post can have where it is going: no
	// "admins" on a person's profile, no "only me" on somebody else's.
	if !permissions.IsMediumAudienceAllowed(mediumAccessCtx, req.Access) {
		log.Printf("refused: audience %q is not allowed on this profile", req.Access)
		return an_handlers.RefuseAudience(c, mediumAccessCtx)
	}

	// On a channel, the channel's own, made by one of its admins.
	an_handlers.OwnPost(medium, viewer.ID)
	medium, err = h.Srv.MediaGRPC.AddWithLocations(medium, viewer, nil)
	// A group's or an event's rules changed since they agreed: agreed to
	// again first (roadmap row 102, part 5c).
	if an_handlers.IsRulesNotAgreed(err) {
		return an_handlers.RefuseRulesNotAgreed(c)
	}
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}

	if found != nil {
		if err := h.putGathered(medium, found.posts, viewer); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
		// Recorded: running for its days if they were given, stopped
		// for Record otherwise.
		if err := h.startRecording(medium, req.Generate, found.posts, viewer, time.Now()); err != nil {
			log.Println(err)
			return c.NoContent(http.StatusInternalServerError)
		}
	}

	medium, err = h.Srv.MediaGRPC.Read(medium.ID, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}
	if err := h.onAfterFetched(c, medium); err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	batchPresignPaths(h.Env, []*entities.AnahitaNode{medium})
	return c.JSON(http.StatusCreated, (&responses.MediumNodeResponse{}).MapMediumNode(medium))
}

// Edit changes a collection's title, description and language.
func (h *CollectionHandler) Edit(c echo.Context) error {
	var (
		req    = &CollectionEditRequest{}
		viewer = getViewer(c)
	)
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	collection, status := h.editableCollection(req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}

	collection.Name = req.Title
	collection.Alias = slug.Make(req.Title)
	collection.Body = req.Content
	if language, valid := an_handlers.RequestLanguage(req.Language); !valid {
		return an_handlers.RefuseLanguage(c)
	} else if language != "" {
		collection.Language = language
	}
	if h.kind.Dated && req.NewestFirst != nil {
		collection.Meta = timelines.WithNewestFirst(collection.Meta, *req.NewestFirst)
	}
	collection.ModifiedBy = viewer.ID

	collection, err := h.Srv.MediaGRPC.Edit(collection, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusNotFound)
	}
	return h.answerPost(c, collection)
}

// Delete deletes a collection. Its items go with it, the citation edges
// from it; the posts in it are left alone.
func (h *CollectionHandler) Delete(c echo.Context) error {
	var (
		req    = requests.NewMediumRequest().Delete
		viewer = getViewer(c)
	)
	if !an_handlers.Bound(c, req) {
		return c.NoContent(http.StatusBadRequest)
	}

	collection, status := h.readCollection(req.ID, viewer)
	if status != 0 {
		return c.NoContent(status)
	}
	mediumAccessCtx, err := h.getMediumAccessContext(collection, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	if ok, err := h.Perms.Media.CanDelete(mediumAccessCtx); !ok {
		log.Println(err)
		return c.NoContent(http.StatusForbidden)
	}

	// Why, when an administrator deletes what is not theirs (row 158).
	if !an_handlers.TakeModeration(viewer, req.Moderation) {
		return an_handlers.RefuseReason(c)
	}

	held, err := h.Srv.MediaGRPC.DeleteOrHold(collection.ID, viewer)
	if err != nil {
		log.Println(err)
		return c.NoContent(http.StatusInternalServerError)
	}
	// Recorded no more; were it missed, the next gathering finds it gone.
	// Held, an administrator having deleted it, it keeps its recordings
	// for an appeal to bring back (roadmap row 158 of anahita-web).
	if h.Recordings != nil && !held {
		if err := h.Recordings.Delete(collection.ID); err != nil {
			log.Println(err)
		}
	}
	return c.NoContent(http.StatusOK)
}

// readCollection reads a collection the viewer may see: 0, or the status
// to answer with.
func (h *CollectionHandler) readCollection(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, int) {
	collection, err := h.Srv.MediaGRPC.Read(id, viewer)
	if err != nil || collection == nil || collection.Type != h.kind.Type {
		if err != nil {
			log.Println(err)
		}
		return nil, http.StatusNotFound
	}

	mediumAccessCtx, err := h.getMediumAccessContext(collection, viewer)
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError
	}
	if ok, err := h.Perms.Media.CanRead(mediumAccessCtx); !ok {
		log.Println(err)
		return nil, http.StatusForbidden
	}
	// Out of sight where the profile it is on has blocked whoever made it
	// (docs/permissions.md): 404, as for anything the viewer may not see.
	if !permissions.CanReadByID(h.Srv.GraphNodeGRPC, collection.ID, viewer) {
		return nil, http.StatusNotFound
	}
	return collection, 0
}

// editableCollection reads a collection the viewer may change: 0, or the
// status to answer with.
func (h *CollectionHandler) editableCollection(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, int) {
	collection, status := h.readCollection(id, viewer)
	if status != 0 {
		return nil, status
	}
	mediumAccessCtx, err := h.getMediumAccessContext(collection, viewer)
	if err != nil {
		log.Println(err)
		return nil, http.StatusInternalServerError
	}
	if ok, err := h.Perms.Media.CanEdit(mediumAccessCtx); !ok {
		log.Println(err)
		return nil, http.StatusForbidden
	}
	return collection, 0
}

// onAfterFetched says what the viewer may do with a collection.
func (h *CollectionHandler) onAfterFetched(c echo.Context, item *entities.AnahitaNode) error {
	viewer := getViewer(c)
	mediumAccessCtx, err := an_handlers.RequestAccessContext(c, h.Srv.SocialgraphGRPC, item, viewer)
	if err != nil {
		return err
	}
	if item.Authorized == nil {
		item.Authorized = &entities.AnahitaNodeAuthorized{}
	}

	item.Authorized.Edit, _ = h.Perms.Media.CanEdit(mediumAccessCtx)
	// Who it may be shown to, for whoever may change that: the rule the
	// change-access route enforces.
	if item.Authorized.Edit {
		item.Authorized.Audiences = permissions.MediumAudiences(mediumAccessCtx)
	}
	item.Authorized.Delete, _ = h.Perms.Media.CanDelete(mediumAccessCtx)
	item.Authorized.Administration, _ = h.Perms.Media.CanAdministrate(mediumAccessCtx)

	an_handlers.SetPostFlags(c, h.Srv.ActorsGRPC, item, viewer, mediumAccessCtx.OwnerViewerRel)
	return h.countItems(item, viewer)
}

// countItems says how many posts in a collection the viewer may see: the
// total its list of posts (Items) has, through the same gate, asked for one.
// The web app shows it under the collection's title (the user, 2026-12-07).
func (h *CollectionHandler) countItems(item *entities.AnahitaNode, viewer *entities.Viewer) error {
	if !posts.IsCollection(item.Type) || h.Srv.GraphGRPC == nil {
		return nil
	}
	_, total, err := h.Srv.GraphGRPC.BrowseNeighbours(&services.GrapBrowseNeighboursRequest{
		NodeId:      item.ID,
		EdgeTypes:   []string{libs.EdgeMediumCitationType},
		Direction:   libs.GraphQueryDirectionOutbound,
		Ordering:    libs.OrderingArranged,
		Limit:       1,
		Viewer:      viewer,
		AccessCheck: true,
	})
	if err != nil {
		return err
	}
	item.ItemCount = &total
	return nil
}
