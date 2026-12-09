package handlers

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"activitypub/ap"
	"activitypub/data/repositories"
	"activitypub/remote"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/federation"
	"anahita-libs/ratelimit"
	"anahita-libs/timelines"
)

// Collections and timelines from other servers (roadmap row 66, item 6).
//
// Kept as a post is: only of somebody followed from here, open to
// everybody, and read from its own server, never taken at the word of
// whatever arrived. Another Anahita sends its collections, and the posts
// put in and taken out; Pixelfed sends its own, and lists them on the
// profile (`postCollections`), which is read when somebody is followed and,
// once a day at most, when their profile is opened here.

const (
	// The most posts kept of one, as a collection here holds.
	receivedCollectionItems = 100
	// The most pages of one that are read, and of a profile's list of them.
	receivedCollectionPages = 10
	// The most kept of one profile: the rest are read where they are.
	receivedCollectionsEach = 100
	// Its name and its description, cut as a collection's here are.
	receivedCollectionNameMax = 100
	receivedCollectionBodyMax = 8000
	// How many times another server is asked, for one collection sent, and
	// for a profile's list of them read.
	receivedCollectionFetches = 60
	pulledCollectionsFetches  = 200
)

// How often a profile's list of collections is read again, when it is
// opened: once a day, as often as Pixelfed reads another's.
var collectionsPullLimit = ratelimit.Limit{Max: 1, Window: 24 * time.Hour}

// fetchBudget is how many more times another server may be asked.
type fetchBudget struct{ left int }

func (b *fetchBudget) take() bool {
	if b.left <= 0 {
		return false
	}
	b.left--
	return true
}

// isCollectionObject says whether an activity carries a collection of
// posts, whole or by its address alone with its type said.
func isCollectionObject(activity *ap.Activity) bool {
	if len(activity.Object) == 0 || activity.Object[0] != '{' {
		return false
	}
	var object ap.ReceivedCollection
	return json.Unmarshal(activity.Object, &object) == nil && object.IsCollection()
}

// receivedCollection is a collection made or changed by somebody elsewhere:
// read again from its own server, after the sender is answered.
func (h *Handlers) receivedCollection(from *remote.Actor, address string) error {
	if address == "" || !sameHost(address, from.ID) {
		return nil
	}
	kept, err := h.Actors.ReadByURI(from.ID)
	if err != nil || kept == nil {
		return err
	}
	h.later(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := h.keepCollection(ctx, kept, address, &fetchBudget{left: receivedCollectionFetches}); err != nil {
			log.Printf("collection %s: %v", address, err)
		}
	})
	return nil
}

// collectionChangedThere is an Add or a Remove of somebody elsewhere whose
// target is a collection of theirs kept here: it is read again as it now
// is. Anything else they add or remove (a pin on their profile) is theirs.
func (h *Handlers) collectionChangedThere(from *remote.Actor, activity *ap.Activity) error {
	target := activity.TargetID()
	if target == "" || !sameHost(target, from.ID) || h.Site.IsOurs(target) {
		return nil
	}
	known, err := h.Nodes.ReadByURI(target)
	if err != nil || known == nil || known.ID == 0 || !isCollection(known) {
		return nil
	}
	return h.receivedCollection(from, target)
}

// keepCollection reads a collection from its author's server and keeps it
// as it is there: its name, its words, and the posts in it, in its order,
// each read from its own server when it is not here already.
func (h *Handlers) keepCollection(ctx context.Context, author *repositories.RemoteActor, address string, budget *fetchBudget) error {
	if h.Fetcher == nil || h.Edges == nil || len(address) > 512 || h.Site.IsOurs(address) || !sameHost(address, author.URI) {
		return nil
	}
	if (h.Blocks != nil && h.Blocks.IsBlocked(hostOf(address))) || h.accountRefused(author.URI) {
		return nil
	}
	followed, err := h.Follows.IsFollowedFromHere(author.NodeID)
	if err != nil || !followed {
		return err
	}

	fetch := func(at string, into any) bool {
		if !sameHost(at, author.URI) || !budget.take() {
			return false
		}
		_, err := h.Fetcher.Object(ctx, at, into)
		return err == nil
	}

	var collection ap.ReceivedCollection
	if !fetch(address, &collection) {
		return nil
	}
	if collection.ID != address || !collection.IsCollection() || collection.Author() != author.URI || !collection.IsPublic() {
		return nil
	}
	items := h.collectionItemsThere(&collection, fetch)

	// What it is: a timeline when its posts carry dates. What it was first
	// kept as it stays.
	kind := constants.NodeMediumCollectionEntityType
	if ap.IsTimeline(items) {
		kind = constants.NodeMediumTimelineEntityType
	}
	known, err := h.Nodes.ReadByURI(address)
	if err != nil {
		return err
	}
	if known != nil && known.ID != 0 {
		if !isCollection(known) || known.OwnerID != author.NodeID {
			return nil
		}
		kind = known.Type
	} else if h.collectionsFull(author.NodeID) {
		return nil
	}

	node := entities.NewAnahitaNode()
	node.Type = kind
	node.URI = address
	node.OriginDomain = hostOf(address)
	node.OwnerID = author.NodeID
	node.Name = federation.CutRunes(strings.TrimSpace(collection.Name), receivedCollectionNameMax)
	node.Body = federation.CutRunes(federation.PostToMarkdown(collection.Summary), receivedCollectionBodyMax)
	if published, err := time.Parse(time.RFC3339, collection.Published); err == nil {
		node.CreatedAt = published
	}
	saved, _, err := h.Nodes.UpsertRemote(node)
	if err != nil || saved == nil || saved.ID == 0 {
		return err
	}

	return h.syncCollectionItems(ctx, saved, author.NodeID, h.postsOf(ctx, items, saved.Type, budget))
}

// collectionItemsThere are the posts a collection lists, on it or on its
// pages, as many as are kept.
func (h *Handlers) collectionItemsThere(collection *ap.ReceivedCollection, fetch func(string, any) bool) []ap.ReceivedItem {
	items := collection.ItemsHere()
	page := collection.FirstPageItems()
	next := collection.FirstPage()
	for pages := 0; len(items) < receivedCollectionItems && pages < receivedCollectionPages; pages++ {
		if page == nil {
			if next == "" {
				break
			}
			var fetched ap.ReceivedCollection
			if !fetch(next, &fetched) {
				break
			}
			page = &fetched
		}
		items = append(items, page.ItemsHere()...)
		next, page = page.NextPage(), nil
	}
	if len(items) > receivedCollectionItems {
		items = items[:receivedCollectionItems]
	}
	return items
}

// collectionsFull says whether as many collections of somebody elsewhere
// are kept as are kept of anybody.
func (h *Handlers) collectionsFull(ownerID int64) bool {
	found, err := h.Nodes.Browse(&services.GraphNodeBrowseRequest{
		Types:    []string{constants.NodeMediumCollectionEntityType, constants.NodeMediumTimelineEntityType},
		OwnerIDs: []int64{ownerID},
		Limit:    receivedCollectionsEach,
		Viewer:   entities.NewViewer(),
	})
	return err != nil || len(found) >= receivedCollectionsEach
}

// placedPost is a post as it is to be in a collection: in timeline, with
// its date there.
type placedPost struct {
	post *entities.AnahitaNode
	meta string
}

// postsOf finds the posts listed: kept here already, or read from their own
// servers while asking them is allowed. A post that cannot be had is left
// out, and found the next time the collection is read.
func (h *Handlers) postsOf(ctx context.Context, items []ap.ReceivedItem, kind string, budget *fetchBudget) []placedPost {
	dated := kind == constants.NodeMediumTimelineEntityType
	placed := make([]placedPost, 0, len(items))
	seen := map[int64]bool{}
	for _, item := range items {
		post := h.postThere(ctx, item.Post, budget)
		if post == nil || seen[post.ID] {
			continue
		}
		seen[post.ID] = true
		each := placedPost{post: post}
		if dated {
			when := item.Dated
			if when == nil {
				when = timelines.Of(post.CreatedAt)
			}
			each.meta = timelines.Meta(when)
		}
		placed = append(placed, each)
	}
	return placed
}

// postThere is a post a collection from elsewhere lists: one of this
// server's that went out, one kept from another, or one read now.
func (h *Handlers) postThere(ctx context.Context, address string, budget *fetchBudget) *entities.AnahitaNode {
	if address == "" || len(address) > 512 {
		return nil
	}
	var found *entities.AnahitaNode
	if h.Site.IsOurs(address) {
		uuid := h.addresses.NoteUUIDOf(address)
		if !uuidShape.MatchString(uuid) {
			return nil
		}
		post, err := h.Nodes.ReadByUUID(uuid)
		if err != nil || post == nil || post.ID == 0 || post.IsRemote() {
			return nil
		}
		// Only one other servers were told of.
		if sent, err := h.Objects.Read(post.ID); err != nil || sent == nil {
			return nil
		}
		found = post
	} else if post, err := h.Nodes.ReadByURI(address); err == nil && post != nil && post.ID != 0 {
		found = post
	} else if budget.left >= 2 {
		// The post, and its author's profile.
		budget.left -= 2
		found, _ = h.fetchNote(ctx, address)
	}
	if !isPost(found) || !found.Enabled || found.DeletedAt != nil {
		return nil
	}
	return found
}

// syncCollectionItems makes what is in a collection kept here what is in it
// there: what was taken out goes, what was put in comes, in its order.
func (h *Handlers) syncCollectionItems(ctx context.Context, collection *entities.AnahitaNode, ownerID int64, placed []placedPost) error {
	edges, err := h.Edges.BatchReadByFilters(&services.GraphEdgeBatchReadByFiltersRequest{
		NodeAID: collection.ID,
		Types:   []string{constants.EdgeMediumCitationType},
	})
	if err != nil {
		return err
	}
	held := map[int64]*entities.AnahitaEdge{}
	var gone []int64
	for _, edge := range edges {
		if held[edge.NodeBID] != nil {
			gone = append(gone, edge.ID)
			continue
		}
		held[edge.NodeBID] = edge
	}

	var added, edited []*entities.AnahitaEdge
	for i, each := range placed {
		ordering := int32(i + 1)
		edge := held[each.post.ID]
		if edge == nil {
			added = append(added, &entities.AnahitaEdge{
				Type:       constants.EdgeMediumCitationType,
				NodeAID:    collection.ID,
				NodeAType:  collection.Type,
				NodeBID:    each.post.ID,
				NodeBType:  each.post.Type,
				Meta:       each.meta,
				CreatedBy:  ownerID,
				ModifiedBy: ownerID,
				Ordering:   ordering,
			})
			continue
		}
		delete(held, each.post.ID)
		if edge.Ordering != ordering || edge.Meta != each.meta {
			edge.Ordering, edge.Meta, edge.ModifiedBy = ordering, each.meta, ownerID
			edited = append(edited, edge)
		}
	}
	for _, edge := range held {
		gone = append(gone, edge.ID)
	}

	if len(gone) > 0 {
		if err := h.Edges.BatchDelete(gone); err != nil {
			return err
		}
	}
	if len(edited) > 0 {
		if _, err := h.Edges.BatchEdit(edited); err != nil {
			return err
		}
	}
	if len(added) > 0 {
		if _, err := h.Edges.BatchAdd(added); err != nil {
			return err
		}
	}
	return nil
}

// pullCollections reads the collections somebody elsewhere lists on their
// profile (Pixelfed's `postCollections`), and keeps them. Not waited for.
func (h *Handlers) pullCollections(kept *repositories.RemoteActor, actor *remote.Actor) {
	if actor == nil || actor.PostCollections == "" || h.Fetcher == nil {
		return
	}
	h.later(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		budget := &fetchBudget{left: pulledCollectionsFetches}

		var addresses []string
		var list ap.ReceivedCollection
		if !sameHost(actor.PostCollections, kept.URI) || !budget.take() {
			return
		}
		if _, err := h.Fetcher.Object(ctx, actor.PostCollections, &list); err != nil {
			return
		}
		fetch := func(at string, into any) bool {
			if !sameHost(at, kept.URI) || !budget.take() {
				return false
			}
			_, err := h.Fetcher.Object(ctx, at, into)
			return err == nil
		}
		for _, item := range h.collectionItemsThere(&list, fetch) {
			addresses = append(addresses, item.Post)
		}
		if len(addresses) > receivedCollectionsEach {
			addresses = addresses[:receivedCollectionsEach]
		}
		for _, address := range addresses {
			if err := h.keepCollection(ctx, kept, address, budget); err != nil {
				log.Printf("collection %s: %v", address, err)
			}
			if budget.left <= 0 {
				return
			}
		}
	})
}

// pullCollectionsDaily is pullCollections at most once a day for one
// profile, when it is opened here.
func (h *Handlers) pullCollectionsDaily(kept *repositories.RemoteActor, actor *remote.Actor) {
	if actor == nil || actor.PostCollections == "" {
		return
	}
	if h.Limiter != nil && ratelimit.Exceeded(h.Limiter, "activitypub_collections_pull", kept.URI, collectionsPullLimit) {
		return
	}
	h.pullCollections(kept, actor)
}
