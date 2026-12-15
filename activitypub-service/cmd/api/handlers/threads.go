package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"activitypub/ap"
	"activitypub/remote"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/permissions"
	"anahita-libs/ratelimit"

	"github.com/labstack/echo/v4"
)

// A thread from another server, read whole (roadmap row 217).
//
// A server sends a post to the servers of its author's followers, and a
// reply to its writer's followers' and to whoever it answers. A post that
// arrived here through a repost comes alone: its author's other parts and
// everybody's replies stay on their servers. So when somebody opens a
// thread that began elsewhere, its replies are read from where it began:
// the post's `replies` collection, page by page, then the collection of
// each reply in turn, each reply read from its own server. Everybody's
// public replies, as the thread reads on its own server (the user,
// 2026-12-14), and only when it is opened, never for threads nobody looks
// at.

const (
	// The most replies kept, and requests made, for one thread at a time.
	threadRepliesMost = 200
	threadFetchesMost = 400
	// How many levels of replies under replies are read.
	threadDepthMost = 20
	// How many replies are read from their servers at once.
	threadAtOnce = 6
	// How long the answer waits for the reading, and how long the reading
	// may take in all.
	threadWait    = 10 * time.Second
	threadReading = time.Minute
	// Why a thread is not read.
	errThreadNotKept = "thread_not_kept"
)

// A thread is read once every fifteen minutes at most, as Mastodon does:
// what was said since is read when it is next opened.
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

// RefreshThread reads the replies of a thread that began on another server
// from that server, as somebody opens it. Nothing is said of a failure:
// what was kept stands.
func (h *Handlers) RefreshThread(c echo.Context) error {
	viewer := getViewer(c)

	if ok, reason := h.siteFederates(); !ok {
		return refuse(c, http.StatusConflict, reason)
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return refuse(c, http.StatusNotFound, errThreadNotKept)
	}
	root := h.threadRoot(id, viewer)
	if root == nil {
		return refuse(c, http.StatusNotFound, errThreadNotKept)
	}

	over := func() error { return c.JSON(http.StatusOK, ThreadRefreshed{Done: true}) }
	if h.Fetcher == nil || (h.Blocks != nil && h.Blocks.IsBlocked(hostOf(root.URI))) {
		return over()
	}
	if h.Limiter != nil && ratelimit.Exceeded(h.Limiter, "activitypub_thread_reader", fmt.Sprint(viewer.ID), lookupLimit) {
		return over()
	}
	if h.Limiter != nil && ratelimit.Exceeded(h.Limiter, "activitypub_thread", fmt.Sprint(root.ID), threadLimit) {
		return over()
	}

	reading := &threadRead{}
	done := make(chan struct{})
	h.later(func() {
		defer close(done)
		ctx, cancel := context.WithTimeout(context.Background(), threadReading)
		defer cancel()
		h.readThread(ctx, root, reading)
	})

	select {
	case <-done:
		return c.JSON(http.StatusOK, ThreadRefreshed{Kept: reading.keptSoFar(), Done: true})
	case <-time.After(threadWait):
	case <-c.Request().Context().Done():
	}
	return c.JSON(http.StatusOK, ThreadRefreshed{Kept: reading.keptSoFar()})
}

// threadRoot is the post a thread from another server begins with, given
// it or a reply in it, when the viewer may see it and it is one whose
// replies can be read: kept from the fediverse, open to everybody. Nil for
// anything else.
func (h *Handlers) threadRoot(id int64, viewer *entities.Viewer) *entities.AnahitaNode {
	node, err := h.Nodes.Read(id)
	if err != nil || node == nil || node.ID == 0 || !isPost(node) {
		return nil
	}
	root := node
	if node.RootID > 0 {
		if root, err = h.Nodes.Read(node.RootID); err != nil || root == nil || root.ID == 0 {
			return nil
		}
	}
	if !isPost(root) || !root.IsRemote() || !strings.HasPrefix(root.URI, "https://") {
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

// threadRead counts what one reading of a thread has done, for the
// readers working at once.
type threadRead struct {
	mu      sync.Mutex
	kept    int
	fetches int
}

func (r *threadRead) keptSoFar() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.kept
}

// spend takes one request from what may be made, false when none is left.
func (r *threadRead) spend() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fetches >= threadFetchesMost {
		return false
	}
	r.fetches++
	return true
}

func (r *threadRead) keptOne() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.kept++
}

func (r *threadRead) full() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.kept >= threadRepliesMost || r.fetches >= threadFetchesMost
}

// answered is a post whose replies are to be read: kept here, with the
// list of its replies as its server gave it.
type answered struct {
	node    *entities.AnahitaNode
	replies json.RawMessage
}

// readThread reads a thread's replies, level by level, the post's first.
func (h *Handlers) readThread(ctx context.Context, root *entities.AnahitaNode, reading *threadRead) {
	var first ap.ReceivedNote
	if !h.readObject(ctx, reading, root.URI, &first) || first.ID != root.URI {
		return
	}
	level := []answered{{node: root, replies: first.Replies}}

	for depth := 0; depth < threadDepthMost && len(level) > 0; depth++ {
		var next []answered
		for _, parent := range level {
			if ctx.Err() != nil || reading.full() {
				return
			}
			for _, note := range h.repliesTo(ctx, reading, parent) {
				if reading.full() {
					break
				}
				if kept := h.keepThreadReply(ctx, reading, note, parent.node); kept != nil {
					next = append(next, answered{node: kept, replies: note.Replies})
				}
			}
		}
		level = next
	}
}

// readObject reads something from another server, signed, counted.
func (h *Handlers) readObject(ctx context.Context, reading *threadRead, address string, into any) bool {
	if !reading.spend() {
		return false
	}
	final, err := h.Fetcher.Object(ctx, address, into)
	if err != nil {
		return false
	}
	// Only from the server the address is on, wherever it was sent.
	return sameHost(final, address)
}

// replyList is a list of replies, or a page of one: a collection whose
// items are on its first page and the pages after it.
type replyList struct {
	ID           string            `json:"id"`
	First        json.RawMessage   `json:"first"`
	Next         json.RawMessage   `json:"next"`
	Items        []json.RawMessage `json:"items"`
	OrderedItems []json.RawMessage `json:"orderedItems"`
}

// repliesTo reads the replies a post's server lists for it, each from its
// own server: the notes, in the order listed.
func (h *Handlers) repliesTo(ctx context.Context, reading *threadRead, parent answered) []*ap.ReceivedNote {
	// The list is on the server of the post it is of.
	host := hostOf(parent.node.URI)
	var items []json.RawMessage

	page, ok := h.listPage(ctx, reading, parent.replies, host)
	if ok && len(page.Items)+len(page.OrderedItems) == 0 && len(page.First) > 0 {
		page, ok = h.listPage(ctx, reading, page.First, host)
	}
	for pages := 0; ok && pages < 10; pages++ {
		items = append(items, page.Items...)
		items = append(items, page.OrderedItems...)
		if len(items) >= threadRepliesMost || len(page.Next) == 0 {
			break
		}
		page, ok = h.listPage(ctx, reading, page.Next, host)
	}

	// Each read from its own server, a few at once, kept in their order.
	notes := make([]*ap.ReceivedNote, len(items))
	at := make(chan struct{}, threadAtOnce)
	var wg sync.WaitGroup
	for i, item := range items {
		if reading.full() {
			break
		}
		wg.Add(1)
		at <- struct{}{}
		go func(i int, item json.RawMessage) {
			defer wg.Done()
			defer func() { <-at }()
			notes[i] = h.replyListed(ctx, reading, item, host)
		}(i, item)
	}
	wg.Wait()

	var found []*ap.ReceivedNote
	for _, note := range notes {
		if note != nil {
			found = append(found, note)
		}
	}
	return found
}

// listPage is a list or a page of it, given whole or by its address on
// `host`. False when there is none to be read.
func (h *Handlers) listPage(ctx context.Context, reading *threadRead, raw json.RawMessage, host string) (*replyList, bool) {
	raw = json.RawMessage(strings.TrimSpace(string(raw)))
	if len(raw) == 0 || string(raw) == "null" {
		return nil, false
	}
	page := &replyList{}
	if raw[0] == '{' {
		return page, json.Unmarshal(raw, page) == nil
	}
	var address string
	if json.Unmarshal(raw, &address) != nil || hostOf(address) != host {
		return nil, false
	}
	return page, h.readObject(ctx, reading, address, page)
}

// replyListed is one reply a list names: read from its own server, or as
// the list gave it whole when the list's server is its own. A server that
// is refused is not asked.
func (h *Handlers) replyListed(ctx context.Context, reading *threadRead, item json.RawMessage, host string) *ap.ReceivedNote {
	if len(item) == 0 {
		return nil
	}
	var address string
	if item[0] == '{' {
		given := &ap.ReceivedNote{}
		if json.Unmarshal(item, given) != nil || given.ID == "" {
			return nil
		}
		if hostOf(given.ID) == host && given.Type != "" {
			return given
		}
		// Somebody else's, given by a server that is not theirs: read
		// from theirs.
		address = given.ID
	} else if json.Unmarshal(item, &address) != nil {
		return nil
	}

	if address == "" || len(address) > 512 || h.Site.IsOurs(address) {
		return nil
	}
	if h.Blocks != nil && h.Blocks.IsBlocked(hostOf(address)) {
		return nil
	}
	note := &ap.ReceivedNote{}
	if !h.readObject(ctx, reading, address, note) || note.ID != address {
		return nil
	}
	return note
}

// keepThreadReply keeps a reply read from its server under the post it
// answers, when it is one that is kept: a note open to everybody, its
// writer's own, at an address on their own server, from a server and a
// profile that are not refused. Its writer is looked up and kept. It
// answers with the reply as it is kept, whether it was now or before; nil
// when it is not.
func (h *Handlers) keepThreadReply(ctx context.Context, reading *threadRead, note *ap.ReceivedNote, parent *entities.AnahitaNode) *entities.AnahitaNode {
	if note.Type != "Note" || !note.IsPublic() || note.Answers() != parent.URI {
		return nil
	}
	writer := note.Author()
	if writer == "" || !sameHost(note.ID, writer) || h.Site.IsOurs(note.ID) || len(note.ID) > 512 {
		return nil
	}
	if (h.Blocks != nil && h.Blocks.IsBlocked(hostOf(note.ID))) || h.accountRefused(writer) {
		return nil
	}

	if kept, err := h.Nodes.ReadByURI(note.ID); err == nil && kept != nil && kept.ID != 0 {
		if kept.ParentID != parent.ID {
			return nil
		}
		return kept
	}

	if known, err := h.Actors.ReadByURI(writer); err != nil || known == nil {
		// Somebody not heard of before: their profile is read too.
		if !reading.spend() {
			return nil
		}
	}
	author, err := h.known(ctx, &remote.Actor{ID: writer})
	if err != nil || author == nil || author.ID == 0 {
		return nil
	}
	if err := h.store(author.ID, note, parent.ID); err != nil {
		log.Printf("a reply in the thread of %s, %s, is not kept: %v", parent.URI, note.ID, err)
		return nil
	}
	kept, err := h.Nodes.ReadByURI(note.ID)
	if err != nil || kept == nil || kept.ID == 0 {
		return nil
	}
	reading.keptOne()
	return kept
}
