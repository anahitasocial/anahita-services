// Package worker makes posts of the videos people have uploaded: it takes
// each upload that is all there, checks it, makes its sizes and its poster,
// stores them, and only then makes the post.
package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	an_const "anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	an_handlers "anahita-libs/handlers"
	"anahita-libs/threads"
	"anahita-libs/videos"

	"video/cards"
	"video/constants"
	"video/data/repositories"
	"video/encode"

	"github.com/gosimple/slug"
)

// Encoder is what is done to a file. ffmpeg in the worker; something
// quicker in a test.
type Encoder interface {
	Probe(ctx context.Context, path string, maxSeconds, animationSeconds int) (*encode.Info, string, error)
	Encode(ctx context.Context, container, in, out string, target encode.Target, maxSeconds int) error
	Poster(ctx context.Context, container, in, out string, info *encode.Info) error
	// Captions makes one of the file's text tracks WebVTT (roadmap row
	// 231 of anahita-web).
	Captions(ctx context.Context, container, in, out string, index int) error
	// Remux copies a file that already plays as it is (encode.Playable).
	Remux(ctx context.Context, container, in, out string, maxSeconds int) error
	// For audio posts (roadmap row 137): reading a sound, making its one
	// file, and taking out the picture it carries.
	ProbeSound(ctx context.Context, path string, maxSeconds int) (*encode.SoundInfo, string, error)
	EncodeSound(ctx context.Context, container, in, out string, maxSeconds int) error
	Cover(ctx context.Context, container, in, out string) error
	// The cover its author chose while uploading it, made a JPEG.
	Picture(ctx context.Context, in, out string) error
	// Its waveform, measured from the file the post keeps.
	Peaks(ctx context.Context, path string, bars int) ([]int, error)
	// The sound as a video, a picture still, for Bluesky (roadmap row 188
	// of anahita-web).
	Still(ctx context.Context, picture, sound, out string, size int, seconds float64) error
}

// FFmpeg is the Encoder that runs ffmpeg.
type FFmpeg struct{}

func (FFmpeg) Probe(ctx context.Context, path string, maxSeconds, animationSeconds int) (*encode.Info, string, error) {
	return encode.Probe(ctx, path, maxSeconds, animationSeconds)
}

func (FFmpeg) Encode(ctx context.Context, container, in, out string, target encode.Target, maxSeconds int) error {
	return encode.Encode(ctx, container, in, out, target, maxSeconds)
}

func (FFmpeg) Remux(ctx context.Context, container, in, out string, maxSeconds int) error {
	return encode.Remux(ctx, container, in, out, maxSeconds)
}

func (FFmpeg) ProbeSound(ctx context.Context, path string, maxSeconds int) (*encode.SoundInfo, string, error) {
	return encode.ProbeSound(ctx, path, maxSeconds)
}

func (FFmpeg) EncodeSound(ctx context.Context, container, in, out string, maxSeconds int) error {
	return encode.EncodeSound(ctx, container, in, out, maxSeconds)
}

func (FFmpeg) Cover(ctx context.Context, container, in, out string) error {
	return encode.Cover(ctx, container, in, out)
}

func (FFmpeg) Peaks(ctx context.Context, path string, bars int) ([]int, error) {
	return encode.Peaks(ctx, path, bars)
}

func (FFmpeg) Still(ctx context.Context, picture, sound, out string, size int, seconds float64) error {
	return encode.Still(ctx, picture, sound, out, size, seconds)
}

func (FFmpeg) Picture(ctx context.Context, in, out string) error {
	return encode.Picture(ctx, in, out)
}

func (FFmpeg) Card(ctx context.Context, picture, out, length string) error {
	return encode.Card(ctx, picture, out, length)
}

func (FFmpeg) Poster(ctx context.Context, container, in, out string, info *encode.Info) error {
	return encode.Poster(ctx, container, in, out, info)
}

func (FFmpeg) Captions(ctx context.Context, container, in, out string, index int) error {
	return encode.Captions(ctx, container, in, out, index)
}

// Poster is how the post is made, once there is something to show.
type Posts interface {
	Add(item *entities.AnahitaNode, viewer *entities.Viewer) (*entities.AnahitaNode, error)
	Delete(id int64, viewer *entities.Viewer) error
}

type Owners interface {
	Read(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, error)
}

// Replies says whether somebody may answer a post now.
type Replies interface {
	MayReplyTo(parentID int64, viewer *entities.Viewer) (bool, error)
}

type Remover interface {
	Delete(req *services.FileDeleteRequest) error
	// Whether a file is there: an audio post's cover, chosen while it was
	// uploaded.
	Exists(req *services.FileExistsRequest) (bool, error)
}

// Worker does the work on one upload at a time.
type Worker struct {
	Uploads   repositories.UploadsInterface
	Transfers services.FileTransfersInterface
	Files     Remover
	Posts     Posts
	Owners    Owners
	// Draws an audio post's listening card (roadmap row 184 of
	// anahita-web). None, and no card is drawn.
	Cards *cards.Maker
	// Asked before a reply is made. Nil where replies are not made.
	Replies Replies
	// What the notes after a video in a thread are made and checked with
	// (roadmap row 143).
	Threads threads.Readers
	Encoder Encoder
	// Where files are kept while they are worked on.
	Dir string
	// The sizes to make, by height, and the limits a video is held to.
	Heights    []int
	MaxBytes   int64
	MaxSeconds int
	// The limits a moving picture (a GIF, an animated PNG) is held to,
	// far below a video's.
	AnimationMaxBytes   int64
	AnimationMaxSeconds int
	// The limits a sound is held to, for an audio post.
	AudioMaxBytes   int64
	AudioMaxSeconds int
	// How long all the work on one video may take.
	Timeout time.Duration
	Client  *http.Client

	// Videos from other networks, copied the first time they are played
	// (elsewhere.go): the copies asked for, the posts they go into, the
	// client that reaches only public addresses, what it calls itself, the
	// limits a file from elsewhere is held to, how many days a copy is kept
	// unplayed, and the servers this site refuses.
	Elsewhere        repositories.ElsewhereInterface
	Nodes            ElsewhereNodes
	RemoteClient     *http.Client
	UserAgent        string
	RemoteMaxBytes   int64
	RemoteMaxSeconds int
	RemoteDays       int
	Refused          func(host string) bool
}

// Once looks for one upload that is waiting and does it. It says whether
// there was one.
func (w *Worker) Once() (bool, error) {
	upload, err := w.Uploads.Claim()
	if err != nil {
		return false, err
	}
	// Nothing posted here waiting: a video from elsewhere somebody pressed
	// play on.
	if upload == nil {
		return w.OnceElsewhere()
	}

	log.Printf("video %s: taken, attempt %d", upload.ID, upload.Attempts)
	w.process(upload)
	return true, nil
}

// process does everything for one upload and records how it went. Nothing
// it does is left half done where anybody can see it: the post is made
// last, from files that are already stored.
func (w *Worker) process(upload *repositories.Upload) {
	timeout := w.Timeout
	if timeout <= 0 {
		timeout = TimeoutFor(w.MaxSeconds, w.Heights)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	// How much of it is made, kept as it goes (progress.go).
	ctx = withTracker(ctx, w.Uploads, upload.ID)

	dir, err := os.MkdirTemp(w.Dir, "video-")
	if err != nil {
		log.Printf("video %s: %v", upload.ID, err)
		_ = w.Uploads.Release(upload.ID)
		return
	}
	defer os.RemoveAll(dir)

	// A video's sizes and poster, or an audio post's one file and cover,
	// and what the post says of them.
	var (
		keys []string
		meta []byte
	)
	if upload.Kind == videos.KindAudio {
		audio, err := w.makeAudio(ctx, upload, dir)
		keys = audio.Keys()
		// A recording of an audio album: kept until the rest are made,
		// then the album's post is made of them all (album.go).
		if err == nil && upload.AlbumID != "" {
			w.recordingMade(upload, audio, keys)
			return
		}
		if err == nil {
			meta, err = videos.AudioIntoMeta(nil, audio)
		}
		if err != nil {
			w.failed(upload, keys, err)
			return
		}
	} else {
		video, err := w.make(ctx, upload, dir)
		keys = video.Keys()
		if err == nil {
			meta, err = videos.IntoMeta(nil, video)
		}
		if err != nil {
			w.failed(upload, keys, err)
			return
		}
	}

	node, viewer, err := w.post(upload, meta)
	if err != nil {
		w.failed(upload, keys, err)
		return
	}

	// In a thread written in one go: the notes after it, which waited for
	// it, and then the upload after them, let go to answer the last.
	last, err := w.rest(upload, node, viewer)
	if err != nil {
		if err := w.Posts.Delete(node.ID, viewer); err != nil {
			log.Printf("video %s: post %d could not be taken back: %v", upload.ID, node.ID, err)
		}
		w.failed(upload, keys, err)
		return
	}
	if err := w.Uploads.FollowOn(upload.ID, last); err != nil {
		log.Printf("video %s: the rest of its thread was not let go: %v", upload.ID, err)
	}

	if err := w.Uploads.ToReady(upload.ID, node.ID); err != nil {
		// Given up in the moment the post was being made: taken back, with
		// its files.
		log.Printf("video %s: made, but %v", upload.ID, err)
		if err := w.Posts.Delete(node.ID, viewer); err != nil {
			log.Printf("video %s: post %d could not be taken back: %v", upload.ID, node.ID, err)
		}
		w.remove(keys)
		w.remove([]string{upload.SourceKey})
		return
	}

	w.remove([]string{upload.SourceKey})
	log.Printf("video %s: ready as post %d", upload.ID, node.ID)
}

// TimeoutFor is how long the work on one video may take, for the longest
// video allowed and the sizes it is made in.
//
// Encoding takes about as long as there are pixels to make: 720p is the
// measure, at something like half again the time the video plays for on a
// small machine, 1080p is a little over twice that and 4K nine times. Never
// less than half an hour, which is room for fetching and storing as well.
func TimeoutFor(maxSeconds int, heights []int) time.Duration {
	weight := 0.0
	for _, height := range heights {
		scale := float64(height) / 720
		weight += scale * scale
	}
	if weight < 1 {
		weight = 1
	}

	timeout := time.Duration(float64(maxSeconds) * 1.5 * weight * float64(time.Second))
	if timeout < 30*time.Minute {
		timeout = 30 * time.Minute
	}
	return timeout
}

// failed records why a video was not made. What is wrong with the file
// itself is final. Anything else may be the store or the network, and is
// tried again until its attempts run out.
func (w *Worker) failed(upload *repositories.Upload, keys []string, err error) {
	log.Printf("video %s: %v", upload.ID, err)
	w.remove(keys)

	// Given up by its uploader while it was being made: nothing to record.
	if errors.Is(err, repositories.ErrNotInState) {
		w.remove([]string{upload.SourceKey})
		return
	}

	reason := ""
	switch {
	case errors.Is(err, encode.ErrNotAVideo), errors.Is(err, encode.ErrNotASound):
		reason = constants.FailedNotAVideo
	case errors.Is(err, encode.ErrStill):
		reason = constants.FailedStill
	case errors.Is(err, errClosed):
		reason = constants.FailedClosed
	case errors.Is(err, errThreadNotes):
		reason = constants.FailedThreadNotes
	case errors.Is(err, encode.ErrTooLong):
		reason = constants.FailedTooLong
	case errors.Is(err, errTooLarge):
		reason = constants.FailedTooLarge
	case upload.Attempts >= constants.MaxAttempts:
		reason = constants.FailedEncoding
	}

	if reason == "" {
		_ = w.Uploads.Release(upload.ID)
		return
	}
	if err := w.Uploads.ToFailed(upload.ID, reason); err != nil {
		log.Printf("video %s: %v", upload.ID, err)
	}
	w.remove([]string{upload.SourceKey})
	w.stopThreads()
	// A recording of an audio album left out: the album may be done
	// without it (anahita-web row 205).
	if upload.AlbumID != "" {
		w.album(upload.AlbumID, false)
	}
}

// stopThreads fails the uploads waiting in a thread behind one that failed
// or was given up: the thread stops there, and its writer is told.
func (w *Worker) stopThreads() {
	if n, err := w.Uploads.StopThreads(constants.FailedThreadStopped); err != nil {
		log.Printf("video threads: %v", err)
	} else if n > 0 {
		log.Printf("video threads: %d uploads stopped behind one that did not go", n)
	}
}

var errTooLarge = errors.New("the file is larger than is allowed")

// errThreadNotes is a thread whose notes after the video may not be made:
// a picture in them that is not the writer's, or is gone.
var errThreadNotes = errors.New("the notes after it in its thread may not be made")

// rest makes the notes after a video in a thread (roadmap row 143), each a
// reply to the one before, the first to the video's post, as text-service
// makes a thread's; and answers the last made, or the post itself when
// there are none. Their link cards are not made: those are text-service's.
func (w *Worker) rest(upload *repositories.Upload, node *entities.AnahitaNode, viewer *entities.Viewer) (int64, error) {
	all := threads.Rest(upload.ThreadAfter)
	if len(all) == 0 {
		return node.ID, nil
	}
	if w.Threads.Media == nil {
		return 0, errors.New("nothing to make a thread's notes with")
	}

	parts := make([]*entities.AnahitaNode, 0, len(all))
	for _, each := range all {
		part, ok := threads.Next(node, each, viewer.ID)
		if !ok {
			return 0, errThreadNotes
		}
		parts = append(parts, part)
	}
	files, refused, err := threads.Pictures(w.Threads, parts, all, nil, viewer)
	if err != nil {
		return 0, err
	}
	if refused != "" {
		return 0, fmt.Errorf("%w: %s", errThreadNotes, refused)
	}

	made, err := w.Threads.Media.AddThread(node.ID, parts, viewer, nil, files)
	if err != nil || len(made) != len(parts) {
		return 0, fmt.Errorf("the notes after it were not made: %v", err)
	}
	return made[len(made)-1].ID, nil
}

// errClosed is a reply that may no longer be made: its thread closed to its
// author, or what it answers went, while the video was being made.
var errClosed = errors.New("the thread is closed to this reply")

// make fetches the upload and stores every file made of it. It returns
// what was stored, as far as it got, for clearing up after a failure.
func (w *Worker) make(ctx context.Context, upload *repositories.Upload, dir string) (*videos.Video, error) {
	video := &videos.Video{}

	source := filepath.Join(dir, "source")
	if err := w.fetch(ctx, upload.SourceKey, source); err != nil {
		return video, err
	}
	progress := trackerOf(ctx)
	progress.at(5)

	info, container, err := w.Encoder.Probe(ctx, source, w.MaxSeconds, w.AnimationMaxSeconds)
	if err != nil {
		return video, err
	}

	targets := encode.Plan(info, w.Heights)
	limit := w.MaxSeconds
	if info.Animated {
		// Taken as large as a video may be, it is only now known to be a
		// moving picture, held to less.
		if stat, err := os.Stat(source); err == nil && w.AnimationMaxBytes > 0 && stat.Size() > w.AnimationMaxBytes {
			return video, errTooLarge
		}
		targets = encode.PlanAnimation(info)
		limit = w.AnimationMaxSeconds
		video.Loop = true
	}
	if len(targets) == 0 {
		return video, fmt.Errorf("no sizes to make")
	}

	folder := videos.Folder(upload.OwnerID, upload.ID)
	video.Duration = info.Duration

	// Each size an equal share of the work, the poster the last of it.
	share := 90 / len(targets)
	for i, target := range targets {
		out := filepath.Join(dir, fmt.Sprintf("%d.mp4", target.Height))
		making := progress.step(ctx, 5+i*share, 5+(i+1)*share, info.Duration)
		if err := w.Encoder.Encode(making, container, source, out, target, limit); err != nil {
			return video, err
		}

		key := videos.RenditionKey(folder, target.Height)
		size, err := w.store(ctx, out, key, videos.MimeVideo)
		if err != nil {
			return video, err
		}
		video.Renditions = append(video.Renditions, videos.Rendition{
			Height: target.Height,
			Width:  target.Width,
			Key:    key,
			Bytes:  size,
		})
		if i == 0 {
			video.Width, video.Height = target.Width, target.Height
		}
		_ = os.Remove(out)
	}

	if err := w.keepCaptions(ctx, upload, info, container, source, dir, folder, video); err != nil {
		return video, err
	}
	if err := w.keepGivenCaptions(ctx, upload, dir, folder, video); err != nil {
		return video, err
	}

	poster := filepath.Join(dir, "poster.jpg")
	if err := w.Encoder.Poster(ctx, container, source, poster, info); err != nil {
		// A video with no still is still a video.
		log.Printf("video %s: no poster: %v", upload.ID, err)
		return video, nil
	}
	key := videos.PosterKey(folder)
	if _, err := w.store(ctx, poster, key, videos.MimePoster); err != nil {
		return video, err
	}
	video.Poster = key

	return video, nil
}

// keepCaptions keeps the text tracks a video file carries, as WebVTT
// beside its sizes (roadmap row 231 of anahita-web): as many as a video may
// have, each no larger than any is kept. A track that cannot be made, or
// is too large, is left out, and the video posted without it, as one with
// no poster is; only a failure to store one fails the video. Whether a
// track goes to Bluesky, which takes less, is decided when it is sent.
func (w *Worker) keepCaptions(ctx context.Context, upload *repositories.Upload, info *encode.Info, container, source, dir, folder string, video *videos.Video) error {
	for _, track := range info.Texts {
		if len(video.Captions) >= videos.CaptionsMax {
			break
		}
		n := len(video.Captions) + 1
		out := filepath.Join(dir, videos.CaptionsFile(n))
		if err := w.Encoder.Captions(ctx, container, source, out, track.Index); err != nil {
			log.Printf("video %s: text track %d left out: %v", upload.ID, track.Index, err)
			continue
		}
		stat, err := os.Stat(out)
		if err != nil || stat.Size() == 0 || stat.Size() > videos.CaptionMaxBytes {
			log.Printf("video %s: text track %d left out: empty or too large", upload.ID, track.Index)
			_ = os.Remove(out)
			continue
		}
		key := videos.CaptionsKey(folder, n)
		size, err := w.store(ctx, out, key, videos.MimeCaptions)
		if err != nil {
			return err
		}
		video.Captions = append(video.Captions, videos.Caption{
			Lang:  videos.CaptionLang(track.Language),
			Label: track.Title,
			Key:   key,
			Bytes: size,
		})
		_ = os.Remove(out)
	}
	return nil
}

// keepGivenCaptions keeps the caption files added to the video while it
// was sent, checked and made WebVTT then: each in place of a track of its
// language the file carried, or after them. One that cannot be read is
// left out; only a failure to store one fails the video. What was sent is
// let go once kept.
func (w *Worker) keepGivenCaptions(ctx context.Context, upload *repositories.Upload, dir, folder string, video *videos.Video) error {
	given := videos.GivenCaptions(upload.Captions)
	if len(given) == 0 {
		return nil
	}
	keys := make([]string, 0, len(given))
	for _, each := range given {
		keys = append(keys, each.Key)
	}
	defer w.remove(keys)

	for _, each := range given {
		n := videos.WithCaption(video.Captions, each.Lang)
		if n == 0 {
			break
		}
		local := filepath.Join(dir, "captions-given.vtt")
		if err := w.fetchUpTo(ctx, each.Key, local, videos.CaptionMaxBytes); err != nil {
			log.Printf("video %s: captions in %s left out: %v", upload.ID, each.Lang, err)
			continue
		}
		key := videos.CaptionsKey(folder, n)
		size, err := w.store(ctx, local, key, videos.MimeCaptions)
		_ = os.Remove(local)
		if err != nil {
			return err
		}
		kept := videos.Caption{Lang: each.Lang, Key: key, Bytes: size}
		if n <= len(video.Captions) {
			video.Captions[n-1] = kept
		} else {
			video.Captions = append(video.Captions, kept)
		}
	}
	return nil
}

// makeAudio fetches a sound and stores the one file an audio post keeps,
// and its cover when the file carried one. It returns what was stored, as
// far as it got, for clearing up after a failure.
func (w *Worker) makeAudio(ctx context.Context, upload *repositories.Upload, dir string) (*videos.Audio, error) {
	audio := &videos.Audio{}

	source := filepath.Join(dir, "source")
	if err := w.fetchUpTo(ctx, upload.SourceKey, source, w.AudioMaxBytes); err != nil {
		return audio, err
	}
	progress := trackerOf(ctx)
	progress.at(5)
	info, container, err := w.Encoder.ProbeSound(ctx, source, w.AudioMaxSeconds)
	if err != nil {
		return audio, err
	}

	// The sound is most of the work, Bluesky's video the rest, where it is
	// made: not for an album's recordings after its first (row 226).
	soundEnds := 55
	if upload.AlbumID != "" && upload.AlbumPosition > 0 {
		soundEnds = 95
	}
	folder := videos.Folder(upload.OwnerID, upload.ID)
	out := filepath.Join(dir, videos.AudioFile)
	making := progress.step(ctx, 5, soundEnds, info.Duration)
	if err := w.Encoder.EncodeSound(making, container, source, out, w.AudioMaxSeconds); err != nil {
		return audio, err
	}
	key := videos.AudioKey(folder)
	size, err := w.store(ctx, out, key, videos.MimeAudio)
	if err != nil {
		return audio, err
	}
	audio.Key, audio.Bytes, audio.Duration = key, size, info.Duration
	// A recording of an audio album is named (anahita-web row 205).
	if upload.AlbumID != "" {
		audio.Name = RecordingName(upload, info.Title)
	}

	// Its waveform. A sound with none is still a sound: its player draws
	// even bars.
	if peaks, err := w.Encoder.Peaks(ctx, out, encode.PeakBars); err != nil {
		log.Printf("video %s: no waveform: %v", upload.ID, err)
	} else {
		audio.Peaks = peaks
	}

	// The cover its author chose while uploading it, before the picture
	// the file carries (roadmap row 184 of anahita-web). In an audio
	// album, the picture the file carries is kept beside a chosen cover
	// too, as the recording's own (row 226).
	inAlbum := upload.AlbumID != ""
	given := w.givenCover(ctx, upload, dir, folder)
	if given != "" {
		audio.Cover = given
	}
	if info.HasCover && (given == "" || inAlbum) {
		name, key := videos.CoverFile, videos.CoverKey(folder)
		if given != "" {
			name, key = videos.ArtFile, videos.ArtKey(folder)
		}
		picture := filepath.Join(dir, name)
		if err := w.Encoder.Cover(ctx, container, source, picture); err != nil {
			// A sound with no cover is still a sound.
			log.Printf("video %s: no cover: %v", upload.ID, err)
		} else if _, err := w.store(ctx, picture, key, videos.MimePoster); err != nil {
			return audio, err
		} else {
			audio.Art = key
			if given == "" {
				audio.Cover = key
			}
		}
	}
	// An album's recordings after its first are made no listening card
	// and no video for Bluesky: only the first's are used (row 226).
	if inAlbum && upload.AlbumPosition > 0 {
		return audio, nil
	}
	shownWith := w.pictureOf(upload, audio)
	w.drawCard(ctx, audio, shownWith)
	w.makeStill(progress.step(ctx, 60, 95, audio.Duration), upload, dir, folder, out, audio, shownWith)
	return audio, nil
}

// makeStill makes the sound a video for Bluesky, which takes no sound
// (roadmap row 188 of anahita-web): its picture, the cover or its author's
// profile photo, still for its whole length. None for a sound longer than
// Bluesky takes, or with no picture: it goes there as its listening card,
// as does one whose video could not be made, which is still a post.
func (w *Worker) makeStill(ctx context.Context, upload *repositories.Upload, dir, folder, sound string, audio *videos.Audio, source string) {
	if source == "" || audio.Duration <= 0 || audio.Duration > videos.StillSecondsMax {
		return
	}
	picture := filepath.Join(dir, "still-picture")
	if err := w.fetchUpTo(ctx, source, picture, videos.GivenCoverMax); err != nil {
		log.Printf("video %s: no video for Bluesky, its picture could not be read: %v", upload.ID, err)
		return
	}
	out := filepath.Join(dir, videos.StillFile)
	if err := w.Encoder.Still(ctx, picture, sound, out, videos.StillSize, audio.Duration); err != nil {
		log.Printf("video %s: no video for Bluesky: %v", upload.ID, err)
		return
	}
	key := videos.StillKey(folder)
	size, err := w.store(ctx, out, key, videos.MimeVideo)
	if err != nil {
		log.Printf("video %s: its video for Bluesky could not be kept: %v", upload.ID, err)
		return
	}
	audio.Still, audio.StillBytes = key, size
}

// pictureOf is the picture an audio post is shown with where there is no
// player: its cover, or its author's profile photo; "" for none.
func (w *Worker) pictureOf(upload *repositories.Upload, audio *videos.Audio) string {
	var author *entities.AnahitaNode
	if audio.Cover == "" && w.Owners != nil {
		viewer := entities.NewViewer()
		viewer.ID = upload.PersonID
		viewer.Authenticated = true
		viewer.Enabled = true
		if person, err := w.Owners.Read(upload.PersonID, viewer); err == nil {
			author = person
		}
	}
	return videos.CardSource(nil, author, audio)
}

// givenCover makes the picture its author sent with the upload, when
// there is one, its cover, and lets the picture as sent go. Its key, or ""
// when there is none or it could not be made: the post is still a post.
func (w *Worker) givenCover(ctx context.Context, upload *repositories.Upload, dir, folder string) string {
	if w.Files == nil {
		return ""
	}
	given := videos.GivenCoverKey(folder)
	exists := services.NewFileRequest().Exists
	exists.Path = given
	if there, err := w.Files.Exists(exists); err != nil || !there {
		return ""
	}
	defer w.remove([]string{given})

	source := filepath.Join(dir, "cover-given")
	if err := w.fetchUpTo(ctx, given, source, videos.GivenCoverMax); err != nil {
		log.Printf("video %s: its cover could not be read: %v", upload.ID, err)
		return ""
	}
	cover := filepath.Join(dir, videos.CoverFile)
	if err := w.Encoder.Picture(ctx, source, cover); err != nil {
		log.Printf("video %s: its cover could not be made: %v", upload.ID, err)
		return ""
	}
	key := videos.CoverKey(folder)
	if _, err := w.store(ctx, cover, key, videos.MimePoster); err != nil {
		log.Printf("video %s: its cover could not be kept: %v", upload.ID, err)
		return ""
	}
	return key
}

// drawCard draws an audio post's listening card before the post is made,
// so that it is there when the post goes to Bluesky and the fediverse:
// from the picture the file carried, or the author's profile photo. A post
// with none is still a post; its card is drawn when it is first asked for.
func (w *Worker) drawCard(ctx context.Context, audio *videos.Audio, source string) {
	if w.Cards == nil {
		return
	}
	if err := w.Cards.Make(ctx, source, videos.CardKey(audio, source), audio.Duration); err != nil {
		log.Printf("%s: no listening card: %v", audio.Key, err)
	}
}

// post makes the post, as the person who uploaded the video, on the
// profile they chose, with everything they said about it then.
func (w *Worker) post(upload *repositories.Upload, meta []byte) (*entities.AnahitaNode, *entities.Viewer, error) {
	// Given up while it was being made: no post.
	current, err := w.Uploads.Read(upload.ID)
	if err != nil {
		return nil, nil, err
	}
	// An album's is held by the worker making it, whatever its first
	// recording came to (album.go).
	if current == nil || (current.Status != videos.StatusProcessing && upload.AlbumID == "") {
		return nil, nil, repositories.ErrNotInState
	}

	viewer := entities.NewViewer()
	viewer.ID = upload.PersonID
	viewer.Authenticated = true
	viewer.Enabled = true
	viewer.PersonType = an_const.PersonTypeRegistered
	// Posting is what they asked for when they began the upload.
	viewer.Scopes = []string{an_const.OAuthScopeMediaWrite}

	owner, err := w.Owners.Read(upload.OwnerID, viewer)
	if err != nil || owner == nil || owner.ID == 0 {
		return nil, nil, fmt.Errorf("the profile it was posted on is not there: %v", err)
	}

	medium := entities.NewAnahitaNode()
	medium.Type = constants.NodeMediumVideoType
	medium.Mimetype = videos.MimeVideo
	if upload.Kind == videos.KindAudio {
		medium.Type, medium.Mimetype = constants.NodeMediumAudioType, videos.MimeAudio
	}
	medium.Service = constants.VideoService
	medium.OwnerID = owner.ID
	medium.OwnerType = owner.Type
	medium.CreatedBy = upload.PersonID
	medium.ModifiedBy = upload.PersonID
	medium.Name = upload.Name
	medium.Alias = slug.Make(upload.Name)
	medium.Body = upload.Body
	medium.Access = upload.Access
	medium.Language = upload.Language
	medium.QuotePolicy = upload.QuotePolicy
	medium.AllowDownload = upload.AllowDownload
	// Its content warning, as chosen when it was sent.
	medium.Warning = upload.Warning
	medium.WarningText = upload.WarningText
	// In its author's media library only, as chosen when it was sent.
	medium.LibraryOnly = upload.LibraryOnly
	medium.Enabled = true
	medium.CommentStatus = true
	if upload.ReplyAccess != "" {
		medium.ReplyAccess = upload.ReplyAccess
		medium.CommentStatus = upload.ReplyAccess != an_const.ReplyAccessNobody
	}
	// A reply: made only if its thread still lets its author answer, and
	// with no audience, rule for replies or rule for quoting of its own.
	if upload.ParentID > 0 {
		if w.Replies == nil {
			return nil, nil, errClosed
		}
		may, err := w.Replies.MayReplyTo(upload.ParentID, viewer)
		if err != nil {
			return nil, nil, err
		}
		if !may {
			return nil, nil, errClosed
		}
		medium.ParentID = upload.ParentID
		medium.Access, medium.ReplyAccess, medium.QuotePolicy = "", "", ""
	}

	medium.Meta = meta
	// On a channel, the channel's own, written by one of its admins.
	an_handlers.OwnPost(medium, upload.PersonID)

	node, err := w.Posts.Add(medium, viewer)
	if err != nil || node == nil {
		return nil, nil, fmt.Errorf("the post was not made: %v", err)
	}
	return node, viewer, nil
}

func (w *Worker) client() *http.Client {
	if w.Client != nil {
		return w.Client
	}
	return http.DefaultClient
}

// fetch reads the upload from storage into a file, and stops at the most a
// video may be: what was checked when the upload was finished is checked
// again where it is read.
func (w *Worker) fetch(ctx context.Context, key, path string) error {
	return w.fetchUpTo(ctx, key, path, w.MaxBytes)
}

// fetchUpTo reads the upload as fetch does, stopping at `max`.
func (w *Worker) fetchUpTo(ctx context.Context, key, path string, max int64) error {
	address, err := w.Transfers.DownloadURL(key)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	res, err := w.client().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("reading the upload answered %d", res.StatusCode)
	}

	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	written, err := io.Copy(file, io.LimitReader(res.Body, max+1))
	if err != nil {
		return err
	}
	if max > 0 && written > max {
		return errTooLarge
	}
	return nil
}

// store writes one of the worker's files to storage and returns its size.
func (w *Worker) store(ctx context.Context, path, key, contentType string) (int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return 0, err
	}
	if stat.Size() == 0 {
		return 0, fmt.Errorf("nothing was made for %s", key)
	}

	address, err := w.Transfers.UploadURL(key, contentType)
	if err != nil {
		return 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, address, file)
	if err != nil {
		return 0, err
	}
	req.ContentLength = stat.Size()
	req.Header.Set("Content-Type", contentType)

	res, err := w.client().Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("storing %s answered %d", key, res.StatusCode)
	}

	return stat.Size(), nil
}

func (w *Worker) remove(keys []string) {
	for _, key := range keys {
		req := services.NewFileRequest().Delete
		req.Path = key
		if err := w.Files.Delete(req); err != nil {
			log.Printf("could not remove %s: %v", key, err)
		}
	}
}

// Tidy does what is nobody's request: gives up on uploads that were begun
// and never finished, and on videos that were tried as often as they will
// be, and forgets the records of what was settled long ago.
func (w *Worker) Tidy() {
	abandoned, err := w.Uploads.Abandoned()
	if err != nil {
		log.Printf("tidy: %v", err)
	}
	for _, upload := range abandoned {
		if err := w.Uploads.ToCancelled(upload.ID); err != nil {
			continue
		}
		if upload.StorageUploadID != "" {
			if err := w.Transfers.UploadAbort(upload.SourceKey, upload.StorageUploadID); err != nil {
				log.Printf("tidy: %v", err)
			}
		}
		log.Printf("video %s: never finished, given up", upload.ID)
	}

	worn, err := w.Uploads.WornOut()
	if err != nil {
		log.Printf("tidy: %v", err)
	}
	for _, id := range worn {
		upload, err := w.Uploads.Read(id)
		if err != nil || upload == nil {
			continue
		}
		if err := w.Uploads.ToFailed(id, constants.FailedEncoding); err == nil {
			w.remove([]string{upload.SourceKey})
			log.Printf("video %s: tried %d times, given up", id, upload.Attempts)
		}
	}

	// Threads stopped behind an upload given up or failed above, or by
	// its uploader (roadmap row 143).
	w.stopThreads()

	// Audio albums whose recordings made have waited long for the rest:
	// posted with what there is (anahita-web row 205).
	waiting, err := w.Uploads.AlbumsWaiting()
	if err != nil {
		log.Printf("tidy: %v", err)
	}
	for _, albumID := range waiting {
		w.album(albumID, true)
	}

	if err := w.Uploads.Forget(time.Now().UTC().Add(-30 * 24 * time.Hour)); err != nil {
		log.Printf("tidy: %v", err)
	}

	// Copies of videos from elsewhere nobody has played for a while.
	if removed := w.TidyElsewhere(w.RemoteDays, time.Now().UTC()); removed > 0 {
		log.Printf("tidy: %d copies of videos from elsewhere removed", removed)
	}
}

// Run works until the context ends: a video whenever one is waiting, and
// tidying now and then.
func (w *Worker) Run(ctx context.Context) {
	tidy := time.NewTicker(10 * time.Minute)
	defer tidy.Stop()
	w.Tidy()

	for {
		worked, err := w.Once()
		if err != nil {
			log.Printf("worker: %v", err)
		}
		if worked {
			continue
		}

		select {
		case <-ctx.Done():
			return
		case <-tidy.C:
			w.Tidy()
		case <-time.After(5 * time.Second):
		}
	}
}
