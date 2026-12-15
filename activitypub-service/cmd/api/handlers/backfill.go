package handlers

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"activitypub/ap"
	"activitypub/data/repositories"
	"activitypub/remote"
)

// What somebody elsewhere posted before they were followed.
//
// A server sends a follower what is posted from then on. Somebody followed
// today would have an empty profile here until they next post, so their
// most recent public notes are read, once, from the list their server
// keeps of what they have posted. Each is held to the same rule as a post
// that is sent: theirs, public, not a reply.

const (
	// How many of their posts are read, how many of their reposts among
	// them, and how many times their servers are asked in all, whatever
	// they answer.
	backfillNotes   = 20
	backfillReposts = 10
	backfillFetches = 25

	// Before anybody here follows them, as their profile is opened: their
	// three latest posts, enough to judge them by (roadmap row 218).
	previewNotes   = 3
	previewFetches = 8
)

// outbox is a list of what somebody posted, or a page of one.
type outbox struct {
	First        json.RawMessage   `json:"first"`
	OrderedItems []json.RawMessage `json:"orderedItems"`
	Items        []json.RawMessage `json:"items"`
}

// outboxReading is one reading of somebody's outbox: what it may ask of
// their server, and what it has kept, for the readers working at once.
type outboxReading struct {
	kept *repositories.RemoteActor
	// How many of their own posts, and of their reposts, are kept at most;
	// no repost when 0.
	notes, reposts int
	// Nobody here follows them: their posts are kept without that rule,
	// and nothing else of theirs is read (roadmap row 218).
	preview bool

	mu        sync.Mutex
	fetches   int
	most      int
	keptSoFar int
}

func (r *outboxReading) spend() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fetches >= r.most {
		return false
	}
	r.fetches++
	return true
}

func (r *outboxReading) keptOne() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.keptSoFar++
}

// Kept is how many posts and reposts were kept so far.
func (r *outboxReading) Kept() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.keptSoFar
}

// fetch reads an address on their own server, however the list is laid
// out, within what may be asked.
func (h *Handlers) fetchFor(ctx context.Context, r *outboxReading, address string, into any) bool {
	if !sameHost(address, r.kept.URI) || !r.spend() {
		return false
	}
	_, err := h.Fetcher.Object(ctx, address, into)
	return err == nil
}

// readable is whether somebody's posts may be read from their server.
func (h *Handlers) readable(kept *repositories.RemoteActor) bool {
	if h.Fetcher == nil || kept == nil {
		return false
	}
	return !(h.Blocks != nil && h.Blocks.IsBlocked(hostOf(kept.URI))) && !h.accountRefused(kept.URI)
}

// backfill reads the recent posts of somebody who has just been followed.
// Whatever goes wrong, nothing is lost: they are followed all the same, and
// what they post next arrives.
func (h *Handlers) backfill(kept *repositories.RemoteActor) {
	if !h.readable(kept) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	r := &outboxReading{kept: kept, notes: backfillNotes, reposts: backfillReposts, most: backfillFetches}
	r.fetches++
	actor, err := remote.Fetch(ctx, h.Fetcher, kept.URI, h.Site.IsOurs)
	if err != nil {
		return
	}
	// The collections they list on their profile, Pixelfed's.
	h.pullCollections(kept, actor)
	items := h.outboxItems(ctx, r, actor)

	// A group's outbox lists what it repeated, read as those are (roadmap
	// row 73).
	if actor.Group {
		h.backfillGroup(ctx, kept, items)
		return
	}
	h.keepRecent(ctx, r, items)
}

// preview reads the three latest posts of somebody nobody here follows,
// as their profile is opened, so that whoever opens it can judge whether
// to follow them without going to their server (roadmap row 218). Their
// own posts alone: no reply, no repost, nothing of a group.
func (h *Handlers) preview(ctx context.Context, r *outboxReading) {
	r.fetches++
	actor, err := remote.Fetch(ctx, h.Fetcher, r.kept.URI, h.Site.IsOurs)
	if err != nil || actor.Group {
		return
	}
	h.keepRecent(ctx, r, h.outboxItems(ctx, r, actor))
}

// outboxItems is the first page of what somebody's outbox lists.
func (h *Handlers) outboxItems(ctx context.Context, r *outboxReading, actor *remote.Actor) []json.RawMessage {
	if actor.Outbox == "" {
		return nil
	}
	var list outbox
	if !h.fetchFor(ctx, r, actor.Outbox, &list) {
		return nil
	}
	items := append(list.OrderedItems, list.Items...)

	// A list is usually given as a count and where its first page is.
	if len(items) == 0 && len(list.First) > 0 {
		var page outbox
		if list.First[0] == '{' {
			_ = json.Unmarshal(list.First, &page)
		} else {
			var address string
			if json.Unmarshal(list.First, &address) != nil || !h.fetchFor(ctx, r, address, &page) {
				return nil
			}
		}
		items = append(page.OrderedItems, page.Items...)
	}
	return items
}

// keepRecent keeps what a person's outbox lists, newest first, as a
// reading allows.
func (h *Handlers) keepRecent(ctx context.Context, r *outboxReading, items []json.RawMessage) {
	kept := r.kept
	notes, reposts := 0, 0
	for _, item := range items {
		if notes >= r.notes && reposts >= r.reposts {
			break
		}

		// Each is something done (a Create with the post inside it, or with
		// only the post's address), or only an address.
		var activity ap.Activity
		if len(item) == 0 || item[0] != '{' || json.Unmarshal(item, &activity) != nil || activity.ActorID() != kept.URI {
			continue
		}

		// A repost, of a post here or elsewhere (roadmap row 218).
		if activity.Type == "Announce" {
			if reposts < r.reposts && h.keepOldRepost(ctx, r, &activity) {
				reposts++
				r.keptOne()
			}
			continue
		}
		if activity.Type != "Create" || notes >= r.notes {
			continue
		}

		note := activity.Note()
		if note == nil {
			var fetched ap.ReceivedNote
			if address := activity.ObjectID(); address == "" || !h.fetchFor(ctx, r, address, &fetched) {
				continue
			}
			note = &fetched
		}

		// A collection's announcement: the collection, read from its own
		// server (collections_in.go).
		if address := note.AnnouncedCollection(); address != "" {
			if r.preview {
				continue
			}
			if err := h.keepCollection(ctx, kept, address, &fetchBudget{left: receivedCollectionFetches}); err != nil {
				log.Printf("backfill of %s: %s: %v", kept.URI, address, err)
			}
			continue
		}

		before := note.ID
		if r.preview {
			if !h.keepable(kept, note) || note.Type != "Note" {
				continue
			}
			if err := h.store(kept.NodeID, note, 0); err != nil {
				log.Printf("preview of %s: %s: %v", kept.URI, before, err)
				continue
			}
		} else if err := h.keepNote(kept, note); err != nil {
			log.Printf("backfill of %s: %s: %v", kept.URI, before, err)
			continue
		}
		notes++
		r.keptOne()
	}
}

// keepOldRepost keeps a repost from somebody's outbox, read as they are
// first followed, as one sent now would be (announced), dated when it was
// made, so that it takes its place in their followers' feeds by then and
// not at the top (roadmap row 218). One with no date is left. A repost of
// a post here was sent here when it was made.
func (h *Handlers) keepOldRepost(ctx context.Context, r *outboxReading, activity *ap.Activity) bool {
	at, err := time.Parse(time.RFC3339, activity.Published)
	what := activity.ObjectID()
	if err != nil || what == "" || len(what) > 512 || h.Reposts == nil {
		return false
	}
	note := h.answeredHere(what)
	if note != nil && !note.IsRemote() {
		return false
	}
	if note == nil {
		if !r.spend() {
			return false
		}
		if note, err = h.fetchNote(ctx, what); err != nil || note == nil {
			return false
		}
	}
	reposter, err := h.Nodes.Read(r.kept.NodeID)
	if err != nil || reposter == nil || reposter.ID == 0 {
		return false
	}
	if has, err := h.Reposts.IsReposted(reposter.ID, note.ID); err != nil || has {
		return false
	}
	if err := h.keepRepost(reposter, note, false, at); err != nil {
		log.Printf("backfill of %s: repost of %s: %v", r.kept.URI, what, err)
		return false
	}
	return true
}
