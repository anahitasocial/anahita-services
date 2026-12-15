package handlers

import (
	"context"
	"encoding/json"
	"log"
	"sync/atomic"
	"time"

	"atproto/bsky"
	"atproto/data/repositories"
)

// What somebody on Bluesky posted before they were followed.
//
// What is heard is what is posted from now on. Somebody followed today
// would have an empty profile here until they next post, so their most
// recent posts are read, once, from the network's reader. Each is held to
// the same rule as a post that is heard: theirs, and not a reply.

const (
	// How many of their posts are read, and of their reposts.
	backfillPosts   = 20
	backfillReposts = 10

	// Before anybody here follows them, as their profile is opened: their
	// three latest posts, enough to judge them by (roadmap row 218).
	previewPosts = 3
)

// backfill reads the recent posts of somebody who has just been followed.
// It is done once for each of them, by whichever copy of this service
// claims it; a reading that fails gives the claim back, to be tried again.
func (h *Handlers) backfill(kept *repositories.RemoteActor) {
	if kept == nil || h.refused(kept.Handle) || h.refusedAccount(kept.DID) {
		return
	}
	claimed, err := h.Actors.BeginBackfill(kept.NodeID)
	if err != nil || !claimed {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	// Asked for with room to spare: what they reposted is in the list too.
	feed, err := h.Bluesky.AuthorFeed(ctx, kept.DID, 2*backfillPosts)
	if err != nil {
		log.Printf("the earlier posts of %s were not read: %v", kept.Handle, err)
		if err := h.Actors.UndoBackfill(kept.NodeID); err != nil {
			log.Printf("the earlier posts of %s will not be tried again: %v", kept.Handle, err)
		}
		return
	}

	theirs := ownPosts(kept, feed, backfillPosts)
	reposts := 0
	for i := len(feed) - 1; i >= 0; i-- {
		// What they reposted, kept as a repost made when it was, so that it
		// takes its place in their followers' feeds by then and not at the
		// top (roadmap row 218). A post pinned out of its place is left.
		record, at, ok := feed[i].Reposted()
		if !ok || reposts == backfillReposts {
			continue
		}
		did, collection, rkey, ok := bsky.ParseRecordURI(record)
		if !ok || did != kept.DID || collection != "app.bsky.feed.repost" || !bsky.ValidRkey(rkey) {
			continue
		}
		if err := h.keepRepost(ctx, kept, rkey, feed[i].Post.URI, at); err != nil {
			log.Printf("the earlier reposts of %s: %s: %v", kept.Handle, record, err)
			continue
		}
		reposts++
	}

	for _, item := range theirs {
		_, rkey, _ := bsky.ParsePostURI(item.Post.URI)
		post := &bsky.Post{}
		if err := json.Unmarshal(item.Post.Record, post); err != nil {
			continue
		}
		if err := h.keepPost(kept, rkey, post); err != nil {
			log.Printf("the earlier posts of %s: %s: %v", kept.Handle, item.Post.URI, err)
		}
	}
}

// ownPosts is at most `most` of the posts of somebody's own in a list of
// what they posted, oldest first, so that they are kept in the order they
// were written.
func ownPosts(kept *repositories.RemoteActor, feed []bsky.FeedItem, most int) []bsky.FeedItem {
	var theirs []bsky.FeedItem
	for _, item := range feed {
		if len(theirs) == most {
			break
		}
		// Something reposted, or pinned out of its place: not a post of
		// theirs at this place in the list.
		if item.HasReason() || item.Post.Author.DID != kept.DID {
			continue
		}
		if did, _, ok := bsky.ParsePostURI(item.Post.URI); !ok || did != kept.DID {
			continue
		}
		theirs = append(theirs, item)
	}
	for i, j := 0, len(theirs)-1; i < j; i, j = i+1, j-1 {
		theirs[i], theirs[j] = theirs[j], theirs[i]
	}
	return theirs
}

// preview reads the three latest posts of somebody nobody here follows,
// as their profile is opened, so that whoever opens it can judge whether
// to follow them without going to Bluesky (roadmap row 218). Their own
// posts alone: no reply, no repost; none of somebody who asks not to be
// shown to people who are not signed in, as the labels on them say, for
// what is read here is shown to visitors. It counts in `kept` what it
// kept.
func (h *Handlers) preview(ctx context.Context, kept *repositories.RemoteActor, count *atomic.Int64) {
	// Room to spare, for their replies and what they reposted.
	feed, err := h.Bluesky.AuthorFeed(ctx, kept.DID, 4*previewPosts)
	if err != nil {
		log.Printf("the latest posts of %s were not read: %v", kept.Handle, err)
		return
	}
	var latest []bsky.FeedItem
	for _, item := range ownPosts(kept, feed, len(feed)) {
		post := &bsky.Post{}
		if json.Unmarshal(item.Post.Record, post) != nil || post.IsReply() || !bsky.Public(item.Post.Author.Labels) {
			continue
		}
		latest = append(latest, item)
	}
	// The newest three, oldest first.
	if len(latest) > previewPosts {
		latest = latest[len(latest)-previewPosts:]
	}
	for _, item := range latest {
		_, rkey, _ := bsky.ParsePostURI(item.Post.URI)
		post := &bsky.Post{}
		_ = json.Unmarshal(item.Post.Record, post)
		if node, err := h.storePost(kept, rkey, post, 0); err != nil {
			log.Printf("the latest posts of %s: %s: %v", kept.Handle, item.Post.URI, err)
		} else if node != nil {
			count.Add(1)
		}
	}
}

// CatchUp reads the earlier posts of whoever is followed and has not had
// them read: somebody whose following was said on the bus and not heard.
// And it has the listener told whose posts are wanted, for the same
// reason. And it writes the posts whose making was not heard (missed.go).
func (h *Handlers) CatchUp() {
	h.writeMissed(context.Background(), time.Now().UTC())

	waiting, err := h.Actors.NotBackfilled(20)
	if err != nil {
		log.Println("who is followed on Bluesky could not be read:", err)
		return
	}
	for _, kept := range waiting {
		h.backfill(kept)
	}
	// And an account connected before this was looked for, or while the
	// service was stopped.
	if h.Accounts != nil {
		if shadowed, err := h.Accounts.Shadowed(); err == nil {
			for _, did := range shadowed {
				h.forgetShadow(did)
			}
		}
	}
	h.changed()
}

// RunCatchUp does that now and then, until `ctx` is done.
func (h *Handlers) RunCatchUp(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.CatchUp()
		}
	}
}
