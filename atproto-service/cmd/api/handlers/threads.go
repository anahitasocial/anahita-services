package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"atproto/bsky"
	"atproto/data/repositories"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/permissions"
	"anahita-libs/ratelimit"

	"github.com/labstack/echo/v4"
)

// A thread from Bluesky, read whole (roadmap row 217).
//
// Only the posts of people somebody here follows are heard, so a post that
// arrived through a repost comes alone: its author's other parts and
// everybody's replies stay on Bluesky. When somebody opens such a thread,
// its replies are read from Bluesky's public reader, in one request, and
// kept with whoever wrote them: everybody's public replies, as the thread
// reads on Bluesky (the user, 2026-12-14), and only when it is opened.

const (
	// The most replies kept, and new profiles read, for one thread.
	threadRepliesMost = 200
	threadWritersMost = 100
	// How many levels of replies under replies are read.
	threadDepth = 10
	// How long the answer waits for the reading, and how long the reading
	// may take in all.
	threadWait    = 10 * time.Second
	threadReading = time.Minute
	// Why a thread is not read.
	errThreadNotKept = "thread_not_kept"
)

// A thread is read once every fifteen minutes at most, as on the
// fediverse: what was said since is read when it is next opened.
var threadLimit = ratelimit.Limit{Max: 1, Window: 15 * time.Minute}

// ThreadRequest names a post, or a reply in its thread.
type ThreadRequest struct {
	// The post's id here, or a reply's.
	ID int64 `param:"id"`
}

// ThreadRefreshed is what came of reading a thread.
type ThreadRefreshed struct {
	// How many replies were kept that were not here.
	Kept int `json:"kept"`
	// Whether the reading is over. When it is not, it goes on, and what it
	// keeps is there to be read in a few seconds.
	Done bool `json:"done"`
}

// RefreshThread reads the replies of a thread from Bluesky, as somebody
// opens it. Nothing is said of a failure: what was kept stands.
func (h *Handlers) RefreshThread(c echo.Context) error {
	viewer := getViewer(c)

	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return refuse(c, http.StatusNotFound, errThreadNotKept)
	}
	root := h.threadRoot(id, viewer)
	if root == nil {
		return refuse(c, http.StatusNotFound, errThreadNotKept)
	}

	over := func() error { return c.JSON(http.StatusOK, ThreadRefreshed{Done: true}) }
	if h.Bluesky == nil {
		return over()
	}
	if h.Limiter != nil && ratelimit.Exceeded(h.Limiter, "atproto_thread_reader", fmt.Sprint(viewer.ID), lookupLimit) {
		return over()
	}
	if h.Limiter != nil && ratelimit.Exceeded(h.Limiter, "atproto_thread", fmt.Sprint(root.ID), threadLimit) {
		return over()
	}

	reading := &blueskyThread{writers: map[string]*repositories.RemoteActor{}}
	done := make(chan struct{})
	h.later(func() {
		defer close(done)
		ctx, cancel := context.WithTimeout(context.Background(), threadReading)
		defer cancel()
		h.readThread(ctx, root, reading)
	})

	select {
	case <-done:
		return c.JSON(http.StatusOK, ThreadRefreshed{Kept: int(reading.kept.Load()), Done: true})
	case <-time.After(threadWait):
	case <-c.Request().Context().Done():
	}
	return c.JSON(http.StatusOK, ThreadRefreshed{Kept: int(reading.kept.Load())})
}

// threadRoot is the post a thread from Bluesky begins with, given it or a
// reply in it, when the viewer may see it. Nil for anything else.
func (h *Handlers) threadRoot(id int64, viewer *entities.Viewer) *entities.AnahitaNode {
	node, err := h.Nodes.Read(id)
	if err != nil || node == nil || node.ID == 0 {
		return nil
	}
	root := node
	if node.RootID > 0 {
		if root, err = h.Nodes.Read(node.RootID); err != nil || root == nil || root.ID == 0 {
			return nil
		}
	}
	if _, _, ok := bsky.ParsePostURI(root.URI); !ok || !root.IsRemote() {
		return nil
	}
	if !root.Enabled || root.DeletedAt != nil || root.Access != constants.AnahitaAccessPublic {
		return nil
	}
	if !permissions.CanReadByID(h.Nodes, node.ID, viewer) {
		return nil
	}
	return root
}

// readThread reads a thread's replies from Bluesky and keeps them, each
// under what it answers.
func (h *Handlers) readThread(ctx context.Context, root *entities.AnahitaNode, reading *blueskyThread) {
	thread, err := h.Bluesky.Thread(ctx, root.URI, threadDepth)
	if err != nil {
		log.Printf("the thread of %s could not be read: %v", root.URI, err)
		return
	}
	h.readWriters(ctx, reading, thread.Replies)

	level := []answeredOn{{node: root, replies: thread.Replies}}
	for len(level) > 0 && ctx.Err() == nil {
		var next []answeredOn
		for _, parent := range level {
			for i := range parent.replies {
				if reading.kept.Load() >= threadRepliesMost {
					return
				}
				reply := &parent.replies[i]
				if kept := h.keepThreadReply(reading, reply, parent.node); kept != nil {
					next = append(next, answeredOn{node: kept, replies: reply.Replies})
				}
			}
		}
		level = next
	}
}

// answeredOn is a post kept here with the replies Bluesky gave under it.
type answeredOn struct {
	node    *entities.AnahitaNode
	replies []bsky.ThreadPost
}

// blueskyThread is what one reading of a thread has done: how many replies
// it kept, which the answer tells while it goes on, and whoever wrote
// them, as kept here.
type blueskyThread struct {
	kept    atomic.Int64
	writers map[string]*repositories.RemoteActor
}

// readWriters keeps whoever wrote the replies in a thread who is not kept
// here already, read from Bluesky a few dozen at a time: one request for
// each would take longer than anybody waits. Not somebody who asks not to
// be shown to people who are not signed in, nor somebody refused; at most
// threadWritersMost.
func (h *Handlers) readWriters(ctx context.Context, reading *blueskyThread, replies []bsky.ThreadPost) {
	var unknown []string
	seen := map[string]bool{}
	var walk func([]bsky.ThreadPost)
	walk = func(replies []bsky.ThreadPost) {
		for i := range replies {
			reply := &replies[i]
			author := reply.Post.Author
			if reply.Type == bsky.ThreadViewPost && bsky.ValidDID(author.DID) && !seen[author.DID] &&
				bsky.Public(author.Labels) && !h.refused(author.Handle) && !h.refusedAccount(author.DID) {
				seen[author.DID] = true
				if kept, err := h.Actors.ReadByDID(author.DID); err == nil && kept != nil {
					reading.writers[author.DID] = kept
				} else if len(unknown) < threadWritersMost {
					unknown = append(unknown, author.DID)
				}
			}
			walk(reply.Replies)
		}
	}
	walk(replies)

	for len(unknown) > 0 && ctx.Err() == nil {
		batch := unknown
		if len(batch) > bsky.ProfilesAtOnce {
			batch = batch[:bsky.ProfilesAtOnce]
		}
		unknown = unknown[len(batch):]
		profiles, err := h.Bluesky.Profiles(ctx, batch)
		if err != nil {
			log.Printf("whoever wrote replies could not be read: %v", err)
			return
		}
		for i := range profiles {
			profile := &profiles[i]
			if !seen[profile.DID] || h.refused(profile.Handle) {
				continue
			}
			if _, err := h.keep(profile); err != nil {
				if !errors.Is(err, errConnectedHere) {
					log.Printf("whoever wrote a reply, %s, is not kept: %v", profile.DID, err)
				}
				continue
			}
			if kept, err := h.Actors.ReadByDID(profile.DID); err == nil && kept != nil {
				reading.writers[profile.DID] = kept
			}
		}
	}
}

// keepThreadReply keeps a reply Bluesky gave under a post kept here, when
// it is one that is kept: there to be read, answering that post, by
// somebody who does not ask to be kept from people who are not signed in,
// and not refused here, whose writer was kept (readWriters). It answers with the
// reply as it is kept, whether it was now or before; nil when it is not.
func (h *Handlers) keepThreadReply(reading *blueskyThread, reply *bsky.ThreadPost, parent *entities.AnahitaNode) *entities.AnahitaNode {
	if reply.Type != bsky.ThreadViewPost {
		return nil
	}
	did, rkey, ok := bsky.ParsePostURI(reply.Post.URI)
	if !ok || did != reply.Post.Author.DID || !bsky.Public(reply.Post.Author.Labels) {
		return nil
	}
	if h.refused(reply.Post.Author.Handle) || h.refusedAccount(did) {
		return nil
	}
	post := &bsky.Post{}
	if json.Unmarshal(reply.Post.Record, post) != nil || !post.IsReply() || post.Answers() != parent.URI {
		return nil
	}

	if kept, err := h.Nodes.ReadByURI(reply.Post.URI); err == nil && kept != nil && kept.ID != 0 {
		if kept.ParentID != parent.ID {
			return nil
		}
		return kept
	}

	author := reading.writers[did]
	if author == nil {
		return nil
	}
	kept, err := h.storePost(author, rkey, post, parent.ID)
	if err != nil || kept == nil {
		if err != nil {
			log.Printf("a reply in the thread of %s, %s, is not kept: %v", parent.URI, reply.Post.URI, err)
		}
		return nil
	}
	reading.kept.Add(1)
	return kept
}
