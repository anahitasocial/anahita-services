package worker

// Audio albums (anahita-web roadmap row 205, docs/plans/audio-albums.md):
// an audio post of many recordings. Each is uploaded and made as a sound
// is, then kept, made, until the rest of its album are; the worker that
// finishes the last makes the album's post of all that were made, in
// order, the ones that failed left out. Its first upload carries the post:
// its title, words, audience and chosen cover.

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"anahita-libs/videos"

	"video/data/repositories"
)

// RecordingName is a recording's name: as its uploader gave it, else the
// title its file's tags give, else its file's name without its ending.
func RecordingName(upload *repositories.Upload, title string) string {
	if name := strings.TrimSpace(upload.RecordingName); name != "" {
		return name
	}
	if title != "" {
		return title
	}
	name := strings.TrimSpace(upload.FileName)
	return strings.TrimSpace(strings.TrimSuffix(name, filepath.Ext(name)))
}

// recordingMade keeps a recording made, and makes its album's post if it
// was the last.
func (w *Worker) recordingMade(upload *repositories.Upload, audio *videos.Audio, keys []string) {
	made, err := json.Marshal(audio)
	if err == nil {
		err = w.Uploads.ToMade(upload.ID, string(made))
	}
	if err != nil {
		// Given up meanwhile, or not kept: what was made goes.
		w.failed(upload, keys, err)
		return
	}
	w.remove([]string{upload.SourceKey})
	log.Printf("video %s: made, recording %d of album %s", upload.ID, upload.AlbumPosition+1, upload.AlbumID)
	w.album(upload.AlbumID, false)
}

// album makes an album's post, if it is done: every recording it was
// begun with made or failed, or, `waited`, nothing of it still being sent
// or made.
func (w *Worker) album(albumID string, waited bool) {
	uploads, err := w.Uploads.TakeAlbum(albumID, waited)
	if err != nil {
		log.Printf("album %s: %v", albumID, err)
		return
	}
	if uploads == nil {
		return
	}

	var first *repositories.Upload
	var made []*videos.Audio
	for _, upload := range uploads {
		if upload.ID == albumID {
			first = upload
		}
		if upload.Status != videos.StatusAssembling {
			continue
		}
		audio := &videos.Audio{}
		if err := json.Unmarshal([]byte(upload.Made), audio); err != nil || audio.Key == "" {
			log.Printf("album %s: recording %s unreadable: %v", albumID, upload.ID, err)
			continue
		}
		made = append(made, audio)
	}
	if first == nil || len(made) == 0 {
		_ = w.Uploads.AlbumFailed(albumID, "nothing_made")
		return
	}

	audio := AlbumOf(made, w.albumCover(first, made))
	meta, err := videos.AudioIntoMeta(nil, audio)
	if err != nil {
		log.Printf("album %s: %v", albumID, err)
		_ = w.Uploads.AlbumBack(albumID)
		return
	}
	node, viewer, err := w.post(first, meta)
	if err != nil {
		// Tried again by the tidying, after a while.
		log.Printf("album %s: %v", albumID, err)
		_ = w.Uploads.AlbumBack(albumID)
		return
	}
	if err := w.Uploads.AlbumReady(albumID, node.ID); err != nil {
		log.Printf("album %s: made, but %v", albumID, err)
		if err := w.Posts.Delete(node.ID, viewer); err != nil {
			log.Printf("album %s: post %d could not be taken back: %v", albumID, node.ID, err)
		}
		return
	}
	log.Printf("album %s: ready as post %d, %d recordings", albumID, node.ID, len(made))
}

// AlbumOf is an album's sound as its post keeps it: the first recording
// made, as a sound alone is, with the album's cover, and every recording,
// in order, beside it. One recording made is a sound alone, with its name.
func AlbumOf(made []*videos.Audio, cover string) *videos.Audio {
	audio := *made[0]
	if cover != "" {
		audio.Cover = cover
	}
	audio.Album = nil
	if len(made) < 2 {
		return &audio
	}
	for _, each := range made {
		audio.Album = append(audio.Album, videos.Recording{
			Name:     each.Name,
			Duration: each.Duration,
			Key:      each.Key,
			Bytes:    each.Bytes,
			Peaks:    each.Peaks,
			Cover:    each.Art,
		})
	}
	return &audio
}

// albumCover is an album's cover: the picture chosen for it, made with its
// first recording, or made now when that one failed; else the first
// recording's own that carried one; "" for none.
func (w *Worker) albumCover(first *repositories.Upload, made []*videos.Audio) string {
	if first.Status == videos.StatusAssembling && made[0].Cover != "" {
		return made[0].Cover
	}
	if first.Status != videos.StatusAssembling {
		dir, err := os.MkdirTemp(w.Dir, "album-")
		if err == nil {
			defer os.RemoveAll(dir)
			ctx, cancel := context.WithTimeout(context.Background(), coverTimeout)
			defer cancel()
			if given := w.givenCover(ctx, first, dir, videos.Folder(first.OwnerID, first.ID)); given != "" {
				return given
			}
		}
	}
	for _, each := range made {
		if each.Cover != "" {
			return each.Cover
		}
	}
	return ""
}

// coverTimeout is how long making an album's chosen cover may take, when
// its first recording failed and did not make it.
const coverTimeout = 2 * time.Minute
