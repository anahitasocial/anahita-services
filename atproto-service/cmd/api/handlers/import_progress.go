package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"anahita-libs/event"

	"github.com/labstack/echo/v4"
)

// How far an import from Bluesky has got.
//
// An import is carried on after its answer, and takes minutes. Whoever
// asked for it sees how far it has got, on the card they asked from,
// however often they leave the page and come back to it: what is done is
// kept in Valkey, where whichever copy of the service they ask finds it,
// and is told when it ends, by a notification.
//
// Kept a day. One of each kind runs at a time for a profile; one that has
// not moved for a while is taken for stopped, as by a restart, and may be
// asked for again, which brings whoever is still missing.

const (
	// The two kinds of import, as the progress names them.
	partFollowers = "followers"
	partFollows   = "follows"

	// How long what was done is kept.
	progressKept = 24 * time.Hour
	// How long a run may go without moving before it is taken for stopped.
	progressStale = 2 * time.Minute

	// What a run is: going, ended, or stopped before its end.
	progressRunning = "running"
	progressDone    = "done"
	progressStopped = "stopped"

	errImportRunning = "import_running"
)

// ProgressStore keeps a few words a while: Valkey's get and set.
type ProgressStore interface {
	Get(key string) (string, bool, error)
	Set(key string, value string, ttl time.Duration) error
}

// ImportProgress is how far one import has got.
type ImportProgress struct {
	// `running`, `done`, or `stopped` when it stopped before its end, as by
	// a restart; asked for again, it brings whoever is still missing.
	State string `json:"state"`
	// How many of the list were gone through, of how many there are to go
	// through, the most taken in one go at most. 0 when it is not known.
	Done  int `json:"done"`
	Total int `json:"total"`
	// How many of them were new here: followers, or accounts followed.
	Added     int       `json:"added"`
	UpdatedAt time.Time `json:"updated_at"`
	// Who asked for it, to be told when it ends. Not answered.
	Asker int64 `json:"asker,omitempty"`
}

// ImportProgresses is how far each kind of import has got for a profile:
// none for a kind that was not asked for in the last day.
type ImportProgresses struct {
	Followers *ImportProgress `json:"followers"`
	Follows   *ImportProgress `json:"follows"`
}

// importRun is one import as it goes. A nil one keeps nothing and tells
// nobody, for the tests that need neither.
type importRun struct {
	h        *Handlers
	part     string
	profile  int64
	progress ImportProgress
}

func progressKey(part string, profileID int64) string {
	return fmt.Sprintf("atproto:import:%s:%d", part, profileID)
}

// readProgress is how far a kind of import has got for a profile, nil
// when none was asked for in the last day or none can be read.
func (h *Handlers) readProgress(part string, profileID int64) *ImportProgress {
	if h.Progress == nil {
		return nil
	}
	raw, found, err := h.Progress.Get(progressKey(part, profileID))
	if err != nil || !found {
		return nil
	}
	progress := &ImportProgress{}
	if json.Unmarshal([]byte(raw), progress) != nil {
		return nil
	}
	// A run that stopped moving: the service stopped while it went.
	if progress.State == progressRunning && h.now().Sub(progress.UpdatedAt) > progressStale {
		progress.State = progressStopped
	}
	return progress
}

// running says whether a kind of import is going for a profile.
func (h *Handlers) running(part string, profileID int64) bool {
	progress := h.readProgress(part, profileID)
	return progress != nil && progress.State == progressRunning
}

// beginImport starts keeping how far an import gets.
func (h *Handlers) beginImport(part string, profileID, askerID int64, total int) *importRun {
	run := &importRun{h: h, part: part, profile: profileID, progress: ImportProgress{
		State: progressRunning, Total: total, Asker: askerID,
	}}
	run.keep()
	return run
}

// total keeps how many there are to go through, once it is known.
func (r *importRun) total(n int) {
	if r == nil {
		return
	}
	r.progress.Total = n
	r.keep()
}

// step counts one more of the list gone through, and whether it was new.
func (r *importRun) step(added bool) {
	if r == nil {
		return
	}
	r.progress.Done++
	if added {
		r.progress.Added++
	}
	r.keep()
}

// end keeps that it ended, and tells whoever asked.
func (r *importRun) end() {
	if r == nil {
		return
	}
	r.progress.State = progressDone
	// The list may have been shorter than its count said.
	if r.progress.Total < r.progress.Done || r.progress.Total == 0 {
		r.progress.Total = r.progress.Done
	}
	r.keep()

	if r.h.Announce == nil {
		return
	}
	name := event.EventBlueskyFollowersImported
	if r.part == partFollows {
		name = event.EventBlueskyFollowsImported
	}
	payload := &event.EventPayload{
		Name:          name,
		SourceService: "atproto-service",
		SubjectID:     r.profile,
		ObjectID:      r.profile,
		TargetID:      r.profile,
		ViewerID:      r.progress.Asker,
	}
	if err := r.h.Announce(payload, name); err != nil {
		log.Printf("telling that an import from Bluesky ended: %v", err)
	}
}

// stop keeps that it stopped before its end, Bluesky having stopped
// answering; asked for again, it brings whoever is still missing.
func (r *importRun) stop() {
	if r == nil {
		return
	}
	r.progress.State = progressStopped
	r.keep()
}

func (r *importRun) keep() {
	if r.h.Progress == nil {
		return
	}
	r.progress.UpdatedAt = r.h.now()
	raw, err := json.Marshal(r.progress)
	if err != nil {
		return
	}
	if err := r.h.Progress.Set(progressKey(r.part, r.profile), string(raw), progressKept); err != nil {
		log.Printf("how far an import from Bluesky has got: %v", err)
	}
}

// ImportProgressOf says how far each import from Bluesky has got for the
// viewer, or with `profile_id` a channel they look after.
func (h *Handlers) ImportProgressOf(c echo.Context) error {
	if !h.canWrite() {
		return refuse(c, http.StatusNotFound, errConnectOff)
	}
	whom, status := h.whose(c)
	if status != 0 {
		return refuse(c, status, errConnectNotYours)
	}
	answer := ImportProgresses{
		Followers: h.readProgress(partFollowers, whom),
		Follows:   h.readProgress(partFollows, whom),
	}
	for _, each := range []*ImportProgress{answer.Followers, answer.Follows} {
		if each != nil {
			each.Asker = 0
		}
	}
	return c.JSON(http.StatusOK, answer)
}

// lazyProgress opens the store when it is first needed, and again later
// when it could not be: Valkey may still be starting when this service
// does, and an import should not go unseen for it.
type lazyProgress struct {
	mu      sync.Mutex
	open    func() (ProgressStore, error)
	store   ProgressStore
	triedAt time.Time
}

// LazyProgress is a ProgressStore that opens itself when first used.
func LazyProgress(open func() (ProgressStore, error)) ProgressStore {
	return &lazyProgress{open: open}
}

func (l *lazyProgress) ready() ProgressStore {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.store == nil && time.Since(l.triedAt) > 10*time.Second {
		l.triedAt = time.Now()
		store, err := l.open()
		if err != nil {
			log.Printf("Valkey, for how far imports from Bluesky have got: %v", err)
			return nil
		}
		l.store = store
	}
	return l.store
}

func (l *lazyProgress) Get(key string) (string, bool, error) {
	store := l.ready()
	if store == nil {
		return "", false, nil
	}
	return store.Get(key)
}

func (l *lazyProgress) Set(key string, value string, ttl time.Duration) error {
	store := l.ready()
	if store == nil {
		return nil
	}
	return store.Set(key, value, ttl)
}
