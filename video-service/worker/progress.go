package worker

import (
	"context"
	"log"
	"time"

	"video/data/repositories"
	"video/encode"
)

// How much of an upload is made, kept on it as the worker goes, so that
// the person waiting sees it move rather than a wait that looks the same
// whether work is going on or not (anahita-web roadmap row 226). Each step
// is a share of the whole: fetching the file, then the long steps ffmpeg
// reports on (a video's sizes, a sound, Bluesky's video), each told in the
// seconds it has made.

// progressEvery is how often, at most, it is written.
const progressEvery = 3 * time.Second

type tracker struct {
	uploads repositories.UploadsInterface
	id      string
	now     func() time.Time
	last    time.Time
	sent    int
}

type trackerKey struct{}

// withTracker keeps an upload's progress for the work under ctx.
func withTracker(ctx context.Context, uploads repositories.UploadsInterface, id string) context.Context {
	return context.WithValue(ctx, trackerKey{}, &tracker{uploads: uploads, id: id, now: time.Now})
}

// trackerOf is the work's tracker, or nil, whose methods then do nothing.
func trackerOf(ctx context.Context) *tracker {
	t, _ := ctx.Value(trackerKey{}).(*tracker)
	return t
}

// at says that the work has reached `percent` of the whole. Never back,
// and written at most every progressEvery, the whole of it at once.
func (t *tracker) at(percent int) {
	if t == nil || percent <= t.sent {
		return
	}
	now := t.now()
	if percent < 100 && now.Sub(t.last) < progressEvery {
		return
	}
	if err := t.uploads.EditProgress(t.id, percent); err != nil {
		log.Printf("video %s: its progress not kept: %v", t.id, err)
		return
	}
	t.sent, t.last = percent, now
}

// step is ctx for a step from `from` to `to` per cent of the whole, for
// ffmpeg to report on as it makes `seconds` of the file.
func (t *tracker) step(ctx context.Context, from, to int, seconds float64) context.Context {
	if t == nil {
		return ctx
	}
	t.at(from)
	return encode.WithProgress(ctx, func(made float64) {
		if seconds <= 0 {
			return
		}
		t.at(from + int(float64(to-from)*min(1, made/seconds)))
	})
}
