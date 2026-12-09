package handlers

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"time"

	"activitypub/ap"
	"activitypub/data/repositories"
	"activitypub/remote"
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/permissions"
	"anahita-libs/posts"
	"anahita-libs/timelines"

	"github.com/labstack/echo/v4"
)

// Collections of posts (roadmap row 66), as the specifications have them:
// an OrderedCollection of the addresses of the posts in it, in order, of
// the ones a visitor could see and other servers have (a post that went
// out from here, or came from elsewhere). Made, changed and deleted as a
// post is, to its author's followers; a post put in or taken out is an
// Add or a Remove with the collection as its target, sent to the post's
// author's server too, whose Remove of their own post takes it out here.

// isCollection says whether a post holds others: a collection or a
// timeline, which goes as a collection does, each item with its date.
func isCollection(node *entities.AnahitaNode) bool {
	return node != nil && posts.IsCollection(node.Type)
}

// collectionItems are the addresses between servers of the posts in a
// collection, in its order, that a visitor could see and that other
// servers have; in a timeline, each with its date and caption.
func (h *Handlers) collectionItems(collection *entities.AnahitaNode) []any {
	if h.Edges == nil {
		return []any{}
	}
	edges, err := h.Edges.BatchReadByFilters(&services.GraphEdgeBatchReadByFiltersRequest{
		NodeAID: collection.ID,
		Types:   []string{constants.EdgeMediumCitationType},
	})
	if err != nil || len(edges) == 0 {
		return []any{}
	}
	sort.SliceStable(edges, func(i, j int) bool {
		if edges[i].Ordering != edges[j].Ordering {
			return edges[i].Ordering < edges[j].Ordering
		}
		return edges[i].ID < edges[j].ID
	})
	ids := make([]int64, 0, len(edges))
	for _, edge := range edges {
		ids = append(ids, edge.NodeBID)
	}
	readable, err := permissions.CanReadEach(h.Nodes, ids, entities.NewViewer())
	if err != nil {
		return []any{}
	}
	dated := collection.Type == constants.NodeMediumTimelineEntityType
	items := []any{}
	for _, edge := range edges {
		id := edge.NodeBID
		if !readable[id] {
			continue
		}
		address, _ := h.postAddress(id)
		if address == "" {
			continue
		}
		if dated {
			items = append(items, ap.NewTimelineItem(address, timelines.Read(edge.Meta)))
		} else {
			items = append(items, address)
		}
	}
	return items
}

// postAddress is a post's address between servers, and, for a post from
// another server, the profile there that wrote it; "" for a post other
// servers do not have.
func (h *Handlers) postAddress(postID int64) (string, *repositories.RemoteActor) {
	if sent, err := h.Objects.Read(postID); err == nil && sent != nil {
		if sent.Kind == "" || sent.Kind == repositories.KindNote {
			return h.addresses.Note(sent.UUID), nil
		}
		return "", nil
	}
	post, err := h.Nodes.Read(postID)
	if err != nil || post == nil || !post.IsRemote() {
		return "", nil
	}
	if h.Blocks != nil && h.Blocks.IsBlocked(hostOf(post.URI)) {
		return "", nil
	}
	kept, _ := h.Actors.ReadByNode(post.OwnerID)
	return post.URI, kept
}

// tellOfCollection tells other servers of a collection as it is now: made,
// or changed. Its author is who goesOut found.
func (h *Handlers) tellOfCollection(ctx context.Context, collection, author *entities.AnahitaNode, force bool) error {
	sent := ap.NewPostCollection(h.addresses, collection, author, h.collectionItems(collection), h.linksFor(collection.Body))
	begun, err := h.Objects.Begin(&repositories.Object{NodeID: collection.ID, UUID: collection.UUID, ActorID: author.ID, Kind: repositories.KindCollection})
	if err != nil {
		return err
	}
	if begun {
		if err := h.toFollowers(ctx, author, ap.NewCreateCollection(h.addresses, sent, collection.UUID), "create:"+collection.UUID); err != nil {
			return err
		}
		// And, once, the post that tells timelines of it (decision 55).
		announcement := ap.NewCollectionAnnouncement(h.addresses, collection, author, h.linksFor(collection.Body))
		created := &ap.Posted{
			Context: ap.NoteContext(), ID: h.addresses.CollectionAnnouncementCreate(collection.UUID), Type: "Create",
			Actor: announcement.AttributedTo, Published: announcement.Published,
			To: announcement.To, Cc: announcement.Cc, Object: announcement,
		}
		if err := h.toFollowers(ctx, author, created, "create:announcement:"+collection.UUID); err != nil {
			return err
		}
		return h.Objects.Told(collection.ID, collection.UpdatedAt)
	}

	// Known already: a change to it, when it says it was changed; or,
	// forced, what is in it changed, which its own dates do not show.
	when := sent.Updated
	key := fmt.Sprintf("update:%s:%s", collection.UUID, sent.Updated)
	if force {
		now := time.Now().UTC()
		when = now.Format(time.RFC3339)
		sent.Updated = when
		key = fmt.Sprintf("update:%s:items:%d", collection.UUID, now.UnixNano())
	}
	if when == "" {
		return nil
	}
	if err := h.toFollowers(ctx, author, ap.NewUpdateCollection(h.addresses.Activity(newUUID()), sent, when), key); err != nil {
		return err
	}
	return h.Objects.Told(collection.ID, collection.UpdatedAt)
}

// collectionRemoved tells the servers that have a collection that it is
// gone.
func (h *Handlers) collectionRemoved(ctx context.Context, object *repositories.Object, author *entities.AnahitaNode) error {
	if err := h.toFollowers(ctx, author,
		ap.NewDelete(h.addresses.Activity(newUUID()), h.addresses.Actor(author.UUID), h.addresses.Collection(object.UUID)),
		"delete:"+object.UUID); err != nil {
		return err
	}
	// Its announcement goes with it (decision 55).
	return h.toFollowers(ctx, author,
		ap.NewDelete(h.addresses.Activity(newUUID()), h.addresses.Actor(author.UUID), h.addresses.CollectionAnnouncement(object.UUID)),
		"delete:announcement:"+object.UUID)
}

// Collection serves a collection made here to a server that asks for it.
func (h *Handlers) Collection(c echo.Context) error {
	uuid := c.Param("uuid")
	if !uuidShape.MatchString(uuid) {
		return c.NoContent(http.StatusNotFound)
	}
	if ok, _ := h.siteFederates(); !ok {
		return c.NoContent(http.StatusNotFound)
	}
	collection, err := h.Nodes.ReadByUUID(uuid)
	if err != nil || !isCollection(collection) {
		return c.NoContent(http.StatusNotFound)
	}
	author, _ := h.goesOut(collection)
	if author == nil {
		return c.NoContent(http.StatusNotFound)
	}
	sent := ap.NewPostCollection(h.addresses, collection, author, h.collectionItems(collection), h.linksFor(collection.Body))
	c.Response().Header().Set("Cache-Control", "public, max-age=180")
	return pageOrActivity(c, sent.URL, sent.WithContext())
}

// CollectionAnnouncement serves the post that told timelines of a
// collection (decision 55), as long as the collection goes out.
func (h *Handlers) CollectionAnnouncement(c echo.Context) error {
	uuid := c.Param("uuid")
	if !uuidShape.MatchString(uuid) {
		return c.NoContent(http.StatusNotFound)
	}
	if ok, _ := h.siteFederates(); !ok {
		return c.NoContent(http.StatusNotFound)
	}
	collection, err := h.Nodes.ReadByUUID(uuid)
	if err != nil || !isCollection(collection) {
		return c.NoContent(http.StatusNotFound)
	}
	author, _ := h.goesOut(collection)
	if author == nil {
		return c.NoContent(http.StatusNotFound)
	}
	sent := ap.NewCollectionAnnouncement(h.addresses, collection, author, h.linksFor(collection.Body))
	c.Response().Header().Set("Cache-Control", "public, max-age=180")
	return pageOrActivity(c, sent.URL, sent.WithContext())
}

// itemMoved is a post put in a collection here, or taken out: an Add or a
// Remove, to the collection's author's followers and to the post's
// author's server, and the collection sent again as it now is. Nothing
// for a collection other servers do not have, nor a post they do not.
func (h *Handlers) itemMoved(ctx context.Context, collectionID, postID int64, added bool) error {
	collection, err := h.Nodes.Read(collectionID)
	if err != nil && !gone(err) {
		return err
	}
	if err != nil || !isCollection(collection) {
		return nil
	}
	author, _ := h.goesOut(collection)
	if author == nil {
		return nil
	}
	known, err := h.Objects.Read(collection.ID)
	if err != nil {
		return err
	}
	// Never sent: it is now, with what is in it.
	if known == nil {
		return h.tellOfCollection(ctx, collection, author, false)
	}
	if known.Kind != repositories.KindCollection {
		return nil
	}

	post, writer := h.postAddress(postID)
	if post == "" {
		return nil
	}
	// Put in, it is told of only when a visitor could see it.
	if added && !permissions.CanReadByID(h.Nodes, postID, entities.NewViewer()) {
		return nil
	}

	inboxes, err := h.Follows.FollowerInboxes(author.ID)
	if err != nil {
		return err
	}
	cc := []string{h.addresses.Followers(author.UUID)}
	if writer != nil {
		cc = append(cc, writer.URI)
		inbox := writer.SharedInbox
		if inbox == "" {
			inbox = writer.Inbox
		}
		if inbox != "" {
			inboxes = append(inboxes, inbox)
		}
	}
	id := h.addresses.Activity(newUUID())
	activity := ap.NewAdd(id, h.addresses.Actor(author.UUID), post, h.addresses.Collection(collection.UUID), cc)
	if !added {
		activity = ap.NewRemove(id, h.addresses.Actor(author.UUID), post, h.addresses.Collection(collection.UUID), cc)
	}
	if err := h.sendMany(ctx, author.ID, inboxes, activity, id); err != nil {
		return err
	}
	return h.tellOfCollection(ctx, collection, author, true)
}

// removedThere is a Remove from another server: its author taking their
// post out of a collection here, as an author here can. Anything else
// removed (a pin of theirs from their own profile, say) is theirs.
func (h *Handlers) removedThere(ctx context.Context, from *remote.Actor, activity *ap.Activity) error {
	uuid := h.addresses.CollectionUUIDOf(activity.TargetID())
	post := activity.ObjectID()
	// Not one of ours: maybe one of theirs, kept here (collections_in.go).
	if uuid == "" && !h.Site.IsOurs(activity.TargetID()) {
		return h.collectionChangedThere(from, activity)
	}
	if uuid == "" || post == "" || h.Edges == nil {
		return nil
	}
	collection, err := h.Nodes.ReadByUUID(uuid)
	if err != nil || !isCollection(collection) {
		return nil
	}
	kept, err := h.Actors.ReadByURI(from.ID)
	if err != nil || kept == nil {
		return err
	}
	theirs, err := h.Nodes.ReadByURI(post)
	if err != nil || theirs == nil || theirs.ID == 0 || theirs.OwnerID != kept.NodeID {
		return nil
	}
	edges, err := h.Edges.BatchReadByFilters(&services.GraphEdgeBatchReadByFiltersRequest{
		NodeAID: collection.ID,
		NodeBID: theirs.ID,
		Types:   []string{constants.EdgeMediumCitationType},
	})
	if err != nil || len(edges) == 0 {
		return err
	}
	ids := make([]int64, 0, len(edges))
	for _, edge := range edges {
		ids = append(ids, edge.ID)
	}
	if err := h.Edges.BatchDelete(ids); err != nil {
		return err
	}
	// Those told of it putting in are told of its taking out.
	return h.itemMoved(ctx, collection.ID, theirs.ID, false)
}
