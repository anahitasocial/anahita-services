package worker

import (
	an_const "anahita-libs/constants"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/videos"

	"video/constants"
	"video/data/repositories"
	"video/encode"
)

// The worker, with storage, the graph and ffmpeg stood in for. What ffmpeg
// is told is in package encode; what state an upload may go to, in the
// repository's tests against MySQL.

type fakeUploads struct {
	repositories.UploadsInterface
	upload   *repositories.Upload
	claimed  bool
	released int
	// What was let go after it in a thread, and how often threads were
	// stopped behind a failure.
	followedOn int64
	stopped    int
	progress   []int
}

// The progress told, in order (row 226).
func (f *fakeUploads) EditProgress(id string, percent int) error {
	f.progress = append(f.progress, percent)
	return nil
}

func (f *fakeUploads) FollowOn(id string, parentID int64) error {
	f.followedOn = parentID
	return nil
}

func (f *fakeUploads) StopThreads(reason string) (int64, error) {
	f.stopped++
	return 0, nil
}

func (f *fakeUploads) Claim() (*repositories.Upload, error) {
	if f.claimed || f.upload.Status != videos.StatusProcessing {
		return nil, nil
	}
	f.claimed = true
	f.upload.Attempts++
	copied := *f.upload
	return &copied, nil
}

func (f *fakeUploads) Read(id string) (*repositories.Upload, error) {
	copied := *f.upload
	return &copied, nil
}

func (f *fakeUploads) ToReady(id string, nodeID int64) error {
	if f.upload.Status != videos.StatusProcessing {
		return repositories.ErrNotInState
	}
	f.upload.Status, f.upload.NodeID = videos.StatusReady, nodeID
	return nil
}

func (f *fakeUploads) ToFailed(id, reason string) error {
	if f.upload.Status != videos.StatusProcessing {
		return repositories.ErrNotInState
	}
	f.upload.Status, f.upload.Error = videos.StatusFailed, reason
	return nil
}

func (f *fakeUploads) Release(id string) error {
	f.released++
	f.claimed = false
	return nil
}

// store is storage: what is kept, by key, behind addresses like the real
// ones.
type store struct {
	mu     sync.Mutex
	kept   map[string][]byte
	types  map[string]string
	server *httptest.Server
	// Refuses every write, as a store that is down would.
	down bool
}

func newStore(t *testing.T) *store {
	s := &store{kept: map[string][]byte{}, types: map[string]string{}}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/")
		s.mu.Lock()
		defer s.mu.Unlock()

		switch r.Method {
		case http.MethodGet:
			body, ok := s.kept[key]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(body)
		case http.MethodPut:
			if s.down {
				http.Error(w, "down", http.StatusServiceUnavailable)
				return
			}
			body, _ := io.ReadAll(r.Body)
			s.kept[key] = body
			s.types[key] = r.Header.Get("Content-Type")
		}
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *store) DownloadURL(path string) (string, error) { return s.server.URL + "/" + path, nil }
func (s *store) UploadURL(path, contentType string) (string, error) {
	return s.server.URL + "/" + path, nil
}
func (s *store) UploadStart(path string) (string, error) { return "", nil }
func (s *store) PresignDownload(path, name string) (string, error) {
	return s.server.URL + "/" + path, nil
}
func (s *store) UploadParts(path, id string, n []int32) ([]string, error) {
	return nil, nil
}
func (s *store) UploadComplete(path, id string, max int64) (int64, error) { return 0, nil }
func (s *store) UploadAbort(path, id string) error                        { return nil }
func (s *store) Stat(path string) (bool, int64, error)                    { return false, 0, nil }

func (s *store) Exists(req *services.FileExistsRequest) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, there := s.kept[req.Path]
	return there, nil
}

func (s *store) Delete(req *services.FileDeleteRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.kept, req.Path)
	return nil
}

func (s *store) keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var keys []string
	for key := range s.kept {
		keys = append(keys, key)
	}
	return keys
}

type fakeEncoder struct {
	// How many chosen covers were made JPEGs.
	pictures int
	// How many sounds were made videos for Bluesky.
	stills   int
	info     *encode.Info
	probeErr error
	// "mov" unless said.
	container string
	// The limit of length each size was made with.
	limits []int
	// Called while the sizes are being made.
	during func()
	// How many files were copied as they are, not encoded.
	remuxed int
	// Whether a sound carries a cover.
	cover bool
	// How long a sound plays: 183.4 seconds unless said.
	soundSeconds float64
	// What each text track is made, by its index; one not here fails.
	captions map[int]string
}

func (f *fakeEncoder) Probe(ctx context.Context, path string, max, animationMax int) (*encode.Info, string, error) {
	if f.probeErr != nil {
		return nil, "", f.probeErr
	}
	if f.container != "" {
		return f.info, f.container, nil
	}
	return f.info, "mov", nil
}

func (f *fakeEncoder) Encode(ctx context.Context, container, in, out string, target encode.Target, max int) error {
	f.limits = append(f.limits, max)
	if f.during != nil {
		f.during()
	}
	return os.WriteFile(out, []byte("encoded video"), 0o644)
}

func (f *fakeEncoder) Remux(ctx context.Context, container, in, out string, max int) error {
	f.remuxed++
	f.limits = append(f.limits, max)
	return os.WriteFile(out, []byte("copied video"), 0o644)
}

func (f *fakeEncoder) ProbeSound(ctx context.Context, path string, max int) (*encode.SoundInfo, string, error) {
	if f.probeErr != nil {
		return nil, "", f.probeErr
	}
	seconds := f.soundSeconds
	if seconds == 0 {
		seconds = 183.4
	}
	return &encode.SoundInfo{Duration: seconds, HasCover: f.cover}, "mp3", nil
}

func (f *fakeEncoder) EncodeSound(ctx context.Context, container, in, out string, max int) error {
	f.limits = append(f.limits, max)
	return os.WriteFile(out, []byte("encoded sound"), 0o644)
}

func (f *fakeEncoder) Cover(ctx context.Context, container, in, out string) error {
	return os.WriteFile(out, []byte("a cover"), 0o644)
}

func (f *fakeEncoder) Still(ctx context.Context, picture, sound, out string, size int, seconds float64) error {
	f.stills++
	return os.WriteFile(out, []byte("a sound to watch"), 0o644)
}

func (f *fakeEncoder) Picture(ctx context.Context, in, out string) error {
	f.pictures++
	return os.WriteFile(out, []byte("a cover chosen"), 0o644)
}

func (f *fakeEncoder) Peaks(ctx context.Context, path string, bars int) ([]int, error) {
	peaks := make([]int, bars)
	for i := range peaks {
		peaks[i] = i % 256
	}
	return peaks, nil
}

func (f *fakeEncoder) Poster(ctx context.Context, container, in, out string, info *encode.Info) error {
	return os.WriteFile(out, []byte("a still"), 0o644)
}

func (f *fakeEncoder) Captions(ctx context.Context, container, in, out string, index int) error {
	words, ok := f.captions[index]
	if !ok {
		return errors.New("not a text track")
	}
	return os.WriteFile(out, []byte(words), 0o644)
}

type fakePosts struct {
	added   []*entities.AnahitaNode
	deleted []int64
}

func (f *fakePosts) Add(item *entities.AnahitaNode, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	if viewer.ID != item.CreatedBy {
		return nil, errors.New("posted as somebody else")
	}
	item.ID = 77
	f.added = append(f.added, item)
	return item, nil
}

func (f *fakePosts) Delete(id int64, viewer *entities.Viewer) error {
	f.deleted = append(f.deleted, id)
	return nil
}

type fakeOwners struct{}

func (fakeOwners) Read(id int64, viewer *entities.Viewer) (*entities.AnahitaNode, error) {
	owner := &entities.AnahitaNode{}
	owner.ID = id
	owner.Type = "node.actor.group-service.group.v1"
	return owner, nil
}

type fixture struct {
	worker  *Worker
	uploads *fakeUploads
	store   *store
	posts   *fakePosts
	encoder *fakeEncoder
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	upload := &repositories.Upload{
		ID: "0b8f6a52-1f0e-4a7e-9a52-0a6f6f1f0e4a", PersonID: 5, OwnerID: 9,
		Name: "Sunset from the bridge", Body: "West End", Access: "followers",
		Language: "en", ReplyAccess: "nobody", QuotePolicy: "followers",
		Status: videos.StatusProcessing,
	}
	upload.SourceKey = videos.SourceKey(5, upload.ID)

	f := &fixture{
		uploads: &fakeUploads{upload: upload},
		store:   newStore(t),
		posts:   &fakePosts{},
		encoder: &fakeEncoder{info: &encode.Info{Width: 1920, Height: 1080, Duration: 12.5}},
	}
	f.store.kept[upload.SourceKey] = []byte("what was uploaded")
	f.worker = &Worker{
		Uploads:    f.uploads,
		Transfers:  f.store,
		Files:      f.store,
		Posts:      f.posts,
		Owners:     fakeOwners{},
		Encoder:    f.encoder,
		Dir:        t.TempDir(),
		Heights:    []int{1080, 720, 360},
		MaxBytes:   1 << 20,
		MaxSeconds: 600,
		// What was uploaded is 17 bytes.
		AnimationMaxBytes:   1 << 10,
		AnimationMaxSeconds: 30,
		Timeout:             time.Minute,
	}
	return f
}

func TestAnUploadBecomesAPost(t *testing.T) {
	f := newFixture(t)

	worked, err := f.worker.Once()
	if err != nil || !worked {
		t.Fatalf("worked %v %v", worked, err)
	}

	if f.uploads.upload.Status != videos.StatusReady || f.uploads.upload.NodeID != 77 {
		t.Fatalf("the upload ended as %+v", f.uploads.upload)
	}

	// Stored: each size and the still, as what they are. The upload is gone.
	folder := videos.Folder(9, f.uploads.upload.ID)
	for key, kind := range map[string]string{
		folder + "1080.mp4":   "video/mp4",
		folder + "720.mp4":    "video/mp4",
		folder + "360.mp4":    "video/mp4",
		folder + "poster.jpg": "image/jpeg",
	} {
		if _, ok := f.store.kept[key]; !ok || f.store.types[key] != kind {
			t.Errorf("%s: kept %v as %q", key, ok, f.store.types[key])
		}
	}
	if _, kept := f.store.kept[f.uploads.upload.SourceKey]; kept || len(f.store.keys()) != 4 {
		t.Errorf("left in storage: %v", f.store.keys())
	}

	// The post: as its uploader, on the profile and with everything they
	// chose, saying where its files are.
	if len(f.posts.added) != 1 {
		t.Fatalf("%d posts made", len(f.posts.added))
	}
	post := f.posts.added[0]
	if post.Type != constants.NodeMediumVideoType || post.CreatedBy != 5 || post.OwnerID != 9 ||
		post.Name != "Sunset from the bridge" || post.Body != "West End" || post.Access != "followers" ||
		post.Language != "en" || post.ReplyAccess != "nobody" || post.CommentStatus || post.QuotePolicy != "followers" ||
		!post.Enabled || post.Filename != "" {
		t.Errorf("posted as %+v", post)
	}
	video := videos.FromMeta(post.Meta)
	if video == nil || len(video.Renditions) != 3 || video.Renditions[0].Height != 1080 || video.Renditions[0].Width != 1920 ||
		video.Poster != folder+"poster.jpg" || video.Duration != 12.5 || video.Width != 1920 {
		t.Errorf("the post says its video is %+v", video)
	}

	// Nothing more to do.
	if worked, _ := f.worker.Once(); worked {
		t.Errorf("worked again")
	}
}

// The text tracks a video file carries are kept as WebVTT beside its
// sizes, with their language (roadmap row 231 of anahita-web). One that
// cannot be made, or is too large, is left out, and the video is posted.
func TestTheTextTracksOfAVideoAreKept(t *testing.T) {
	f := newFixture(t)
	f.encoder.info.Texts = []encode.TextTrack{
		{Index: 0, Language: "eng", Title: "English SDH"},
		{Index: 1, Language: "fre"},
		{Index: 2, Language: "ger"},
		{Index: 3},
	}
	f.encoder.captions = map[int]string{
		0: "WEBVTT\n\n00:01.000 --> 00:02.000\nHello\n",
		// 1 cannot be made.
		2: strings.Repeat("x", videos.CaptionMaxBytes+1),
		3: "WEBVTT\n\n00:01.000 --> 00:02.000\n[thunder]\n",
	}

	if worked, err := f.worker.Once(); err != nil || !worked {
		t.Fatalf("worked %v %v", worked, err)
	}
	if f.uploads.upload.Status != videos.StatusReady {
		t.Fatalf("the upload ended as %+v", f.uploads.upload)
	}

	folder := videos.Folder(9, f.uploads.upload.ID)
	video := videos.FromMeta(f.posts.added[0].Meta)
	if video == nil || len(video.Captions) != 2 {
		t.Fatalf("captions: %+v", video)
	}
	if got := video.Captions[0]; got.Lang != "en" || got.Label != "English SDH" || got.Key != folder+"captions-1.vtt" || got.Bytes == 0 {
		t.Errorf("first: %+v", got)
	}
	if got := video.Captions[1]; got.Lang != "" || got.Key != folder+"captions-2.vtt" {
		t.Errorf("second: %+v", got)
	}
	for _, key := range []string{folder + "captions-1.vtt", folder + "captions-2.vtt"} {
		if f.store.types[key] != "text/vtt" {
			t.Errorf("%s kept as %q", key, f.store.types[key])
		}
	}
}

// A caption file added in the composer takes the place of the file's own
// track in its language, or comes after them; what was sent is let go.
func TestCaptionFilesAddedAreKeptWithTheVideo(t *testing.T) {
	f := newFixture(t)
	f.encoder.info.Texts = []encode.TextTrack{{Index: 0, Language: "eng"}, {Index: 1, Language: "fre"}}
	f.encoder.captions = map[int]string{
		0: "WEBVTT\n\n00:01.000 --> 00:02.000\nHello\n",
		1: "WEBVTT\n\n00:01.000 --> 00:02.000\nBonjour\n",
	}
	folder := videos.Folder(9, f.uploads.upload.ID)
	french := "WEBVTT\n\n00:01.000 --> 00:02.000\nSalut\n"
	german := "WEBVTT\n\n00:01.000 --> 00:02.000\nHallo\n"
	given := []videos.GivenCaption{
		{Lang: "fr", Key: videos.GivenCaptionKey(folder, "fr"), Bytes: int64(len(french))},
		{Lang: "de", Key: videos.GivenCaptionKey(folder, "de"), Bytes: int64(len(german))},
		// Never arrived: left out.
		{Lang: "es", Key: videos.GivenCaptionKey(folder, "es"), Bytes: 10},
	}
	f.uploads.upload.Captions = videos.KeptGivenCaptions(given)
	f.store.kept[given[0].Key] = []byte(french)
	f.store.kept[given[1].Key] = []byte(german)

	if worked, err := f.worker.Once(); err != nil || !worked {
		t.Fatalf("worked %v %v", worked, err)
	}
	video := videos.FromMeta(f.posts.added[0].Meta)
	if video == nil || len(video.Captions) != 3 {
		t.Fatalf("captions: %+v", video)
	}
	for i, want := range []struct{ lang, words string }{{"en", "Hello"}, {"fr", "Salut"}, {"de", "Hallo"}} {
		got := video.Captions[i]
		if got.Lang != want.lang || got.Key != videos.CaptionsKey(folder, i+1) {
			t.Errorf("%d: %+v", i, got)
		}
		if body := string(f.store.kept[got.Key]); !strings.Contains(body, want.words) {
			t.Errorf("%d holds %q", i, body)
		}
	}
	for _, each := range given {
		if _, there := f.store.kept[each.Key]; there {
			t.Errorf("%s not let go", each.Key)
		}
	}
}

func TestWhatIsNotAVideoIsRefusedForGood(t *testing.T) {
	for reason, probeErr := range map[string]error{
		constants.FailedNotAVideo: encode.ErrNotAVideo,
		constants.FailedTooLong:   encode.ErrTooLong,
		constants.FailedStill:     encode.ErrStill,
	} {
		f := newFixture(t)
		f.encoder.probeErr = probeErr

		f.worker.Once()

		if f.uploads.upload.Status != videos.StatusFailed || f.uploads.upload.Error != reason {
			t.Errorf("%s: ended as %+v", reason, f.uploads.upload)
		}
		if len(f.posts.added) != 0 || len(f.store.keys()) != 0 || f.uploads.released != 0 {
			t.Errorf("%s: posts %d, kept %v, let go %d", reason, len(f.posts.added), f.store.keys(), f.uploads.released)
		}
	}

	// Larger than was said when it was finished.
	f := newFixture(t)
	f.worker.MaxBytes = 4
	f.worker.Once()
	if f.uploads.upload.Error != constants.FailedTooLarge || len(f.store.keys()) != 0 {
		t.Errorf("a file past the limit: %+v, kept %v", f.uploads.upload, f.store.keys())
	}
}

func TestAGIFBecomesOneClipThatLoops(t *testing.T) {
	f := newFixture(t)
	f.encoder.container = encode.GIF
	f.encoder.info = &encode.Info{Width: 480, Height: 270, Duration: 2.4, Animated: true, Frames: 24}

	f.worker.Once()

	if len(f.posts.added) != 1 {
		t.Fatalf("posts made: %d, upload %+v", len(f.posts.added), f.uploads.upload)
	}
	video := videos.FromMeta(f.posts.added[0].Meta)
	if video == nil || !video.Loop || len(video.Renditions) != 1 || video.Renditions[0].Height != 270 || video.Poster == "" {
		t.Errorf("made %+v", video)
	}
	// Held to an animation's length, not a video's.
	if len(f.encoder.limits) != 1 || f.encoder.limits[0] != 30 {
		t.Errorf("made with limits %v", f.encoder.limits)
	}

	// A video is not one.
	g := newFixture(t)
	g.worker.Once()
	if video := videos.FromMeta(g.posts.added[0].Meta); video.Loop || len(video.Renditions) != 3 {
		t.Errorf("a video was made %+v", video)
	}
}

func TestAGIFLargerThanAnAnimationMayBeIsRefused(t *testing.T) {
	f := newFixture(t)
	f.encoder.container = encode.GIF
	f.encoder.info = &encode.Info{Width: 480, Height: 270, Duration: 2.4, Animated: true, Frames: 24}
	// Within a video's limit, past an animation's.
	f.worker.AnimationMaxBytes = 4

	f.worker.Once()

	if f.uploads.upload.Error != constants.FailedTooLarge || len(f.posts.added) != 0 || len(f.store.keys()) != 0 {
		t.Errorf("ended as %+v, posts %d, kept %v", f.uploads.upload, len(f.posts.added), f.store.keys())
	}
}

func TestATroubleThatMayPassIsTriedAgainAndThenGivenUp(t *testing.T) {
	f := newFixture(t)
	f.store.down = true

	for attempt := 1; attempt <= constants.MaxAttempts; attempt++ {
		if worked, _ := f.worker.Once(); !worked {
			t.Fatalf("attempt %d: nothing taken", attempt)
		}
		if attempt < constants.MaxAttempts {
			// Let go of, with the upload kept for the next try.
			if f.uploads.upload.Status != videos.StatusProcessing || f.uploads.released != attempt {
				t.Fatalf("attempt %d: %+v, let go %d", attempt, f.uploads.upload, f.uploads.released)
			}
			if _, kept := f.store.kept[f.uploads.upload.SourceKey]; !kept {
				t.Fatalf("attempt %d: the upload was thrown away", attempt)
			}
		}
	}

	if f.uploads.upload.Status != videos.StatusFailed || f.uploads.upload.Error != constants.FailedEncoding {
		t.Errorf("ended as %+v", f.uploads.upload)
	}
	if len(f.posts.added) != 0 || len(f.store.keys()) != 0 {
		t.Errorf("posts %d, kept %v", len(f.posts.added), f.store.keys())
	}
}

func TestAVideoGivenUpWhileItIsMadeIsNotPosted(t *testing.T) {
	f := newFixture(t)
	f.encoder.during = func() { f.uploads.upload.Status = videos.StatusCancelled }

	f.worker.Once()

	if len(f.posts.added) != 0 {
		t.Errorf("a post was made of a video that was given up")
	}
	if f.uploads.upload.Status != videos.StatusCancelled {
		t.Errorf("ended as %+v", f.uploads.upload)
	}
	// Nothing made of it is left.
	for _, key := range f.store.keys() {
		if strings.HasPrefix(key, videos.StoragePrefix) {
			t.Errorf("left in storage: %s", key)
		}
	}
}

func TestTheTimeAllowedGrowsWithLengthAndSize(t *testing.T) {
	usual := []int{1080, 720, 360}
	if got := TimeoutFor(600, usual); got != 52*time.Minute+30*time.Second {
		t.Errorf("ten minutes at the usual sizes: %v", got)
	}
	if got := TimeoutFor(60, usual); got != 30*time.Minute {
		t.Errorf("a short limit: %v", got)
	}
	// 4K as well: a great deal longer.
	if got := TimeoutFor(600, []int{2160, 1080, 720, 360}); got < 3*time.Hour {
		t.Errorf("ten minutes with 4K: %v", got)
	}
	if got := TimeoutFor(3600, usual); got < 5*time.Hour {
		t.Errorf("an hour of video: %v", got)
	}
}

type fakeReplies struct {
	may   bool
	err   error
	asked []int64
}

func (f *fakeReplies) MayReplyTo(parentID int64, viewer *entities.Viewer) (bool, error) {
	f.asked = append(f.asked, parentID)
	if viewer.ID != 5 || !viewer.HasScope(an_const.OAuthScopeMediaWrite) {
		return false, errors.New("asked as somebody who could not post")
	}
	return f.may, f.err
}

// THE RULE THIS GUARDS: a video that answers a post is made a reply only if
// its thread still lets its author answer when the video is ready, and then
// with nothing of its own about who sees it, answers it or quotes it.
func TestAVideoReplyIsMadeOnlyWhileItsThreadIsOpen(t *testing.T) {
	f := newFixture(t)
	f.uploads.upload.ParentID = 300
	f.uploads.upload.OwnerID = 5
	replies := &fakeReplies{may: true}
	f.worker.Replies = replies

	f.worker.Once()

	if len(f.posts.added) != 1 {
		t.Fatalf("posts %d, upload %+v", len(f.posts.added), f.uploads.upload)
	}
	reply := f.posts.added[0]
	if reply.ParentID != 300 || reply.Access != "" || reply.ReplyAccess != "" || reply.QuotePolicy != "" || reply.OwnerID != 5 {
		t.Errorf("made %+v", reply)
	}
	if len(replies.asked) != 1 || replies.asked[0] != 300 {
		t.Errorf("asked %v", replies.asked)
	}

	// Closed meanwhile: refused for good, and nothing kept.
	g := newFixture(t)
	g.uploads.upload.ParentID = 300
	g.worker.Replies = &fakeReplies{may: false}
	g.worker.Once()
	if g.uploads.upload.Status != videos.StatusFailed || g.uploads.upload.Error != constants.FailedClosed || len(g.posts.added) != 0 || len(g.store.keys()) != 0 {
		t.Errorf("a closed thread: %+v, posts %d, kept %v", g.uploads.upload, len(g.posts.added), g.store.keys())
	}

	// The graph not answering may pass: tried again.
	h := newFixture(t)
	h.uploads.upload.ParentID = 300
	h.worker.Replies = &fakeReplies{err: errors.New("unavailable")}
	h.worker.Once()
	if h.uploads.upload.Status == videos.StatusFailed || h.uploads.released != 1 {
		t.Errorf("a passing trouble: %+v, let go %d", h.uploads.upload, h.uploads.released)
	}
}

// THE RULE THIS GUARDS (roadmap row 137): a sound becomes an audio post,
// one M4A and the cover it carried, under its own limits, and nothing of
// the upload is left.
func TestASoundBecomesAnAudioPost(t *testing.T) {
	f := newFixture(t)
	f.uploads.upload.Kind = videos.KindAudio
	f.encoder.cover = true
	f.worker.AudioMaxBytes, f.worker.AudioMaxSeconds = 1<<20, 3600

	if worked, err := f.worker.Once(); err != nil || !worked {
		t.Fatalf("worked %v %v", worked, err)
	}
	if f.uploads.upload.Status != videos.StatusReady {
		t.Fatalf("the upload ended as %+v", f.uploads.upload)
	}
	folder := videos.Folder(9, f.uploads.upload.ID)
	// Its sound, its cover, and the sound as a video for Bluesky, its
	// cover still (roadmap row 188 of anahita-web).
	for key, kind := range map[string]string{
		folder + "audio.m4a": "audio/mp4",
		folder + "cover.jpg": "image/jpeg",
		folder + "audio.mp4": "video/mp4",
	} {
		if _, ok := f.store.kept[key]; !ok || f.store.types[key] != kind {
			t.Errorf("%s: kept %v as %q", key, ok, f.store.types[key])
		}
	}
	if len(f.store.keys()) != 3 {
		t.Errorf("in storage: %v", f.store.keys())
	}
	post := f.posts.added[0]
	audio := videos.AudioFromMeta(post.Meta)
	if post.Type != videos.AudioNodeType || audio == nil || audio.Duration != 183.4 || audio.Cover == "" || videos.FromMeta(post.Meta) != nil {
		t.Errorf("the post: %s %s", post.Type, post.Meta)
	}
	if audio.Still != folder+"audio.mp4" || audio.StillBytes == 0 || f.encoder.stills != 1 {
		t.Errorf("its video for Bluesky: %q, %d bytes, made %d times", audio.Still, audio.StillBytes, f.encoder.stills)
	}
	// Its waveform, kept with it (roadmap row 184 of anahita-web).
	if len(audio.Peaks) != encode.PeakBars || audio.Peaks[99] != 99 {
		t.Errorf("its waveform: %v", audio.Peaks)
	}
	if f.encoder.limits[0] != 3600 {
		t.Errorf("held to %v seconds", f.encoder.limits)
	}
}

// A sound longer than Bluesky takes, or with no picture to show, is made
// no video: it goes there as its listening card (roadmap row 188 of
// anahita-web).
func TestASoundIsMadeNoVideoForBlueskyWhenItCannotGoAsOne(t *testing.T) {
	for _, c := range []struct {
		what    string
		cover   bool
		seconds float64
	}{
		{"longer than ten minutes", true, 601},
		{"with no picture", false, 60},
	} {
		t.Run(c.what, func(t *testing.T) {
			f := newFixture(t)
			f.uploads.upload.Kind = videos.KindAudio
			f.encoder.cover, f.encoder.soundSeconds = c.cover, c.seconds
			f.worker.AudioMaxBytes, f.worker.AudioMaxSeconds = 1<<20, 3600

			if worked, err := f.worker.Once(); err != nil || !worked {
				t.Fatalf("worked %v %v", worked, err)
			}
			audio := videos.AudioFromMeta(f.posts.added[0].Meta)
			if audio == nil || audio.Still != "" || f.encoder.stills != 0 {
				t.Errorf("made a video for Bluesky: %+v", audio)
			}
		})
	}
}

// threadMedia is the graph for a thread's notes after a video.
type threadMedia struct {
	services.MediaGRPCInterface
	parentID int64
	parts    []*entities.AnahitaNode
	uploads  []*entities.PhotoUpload
	fail     error
}

func (m *threadMedia) AddThread(parentID int64, parts []*entities.AnahitaNode, viewer *entities.Viewer, locationIDs []int64, files map[int]services.ThreadPartFiles) ([]*entities.AnahitaNode, error) {
	if m.fail != nil {
		return nil, m.fail
	}
	m.parentID, m.parts = parentID, parts
	made := make([]*entities.AnahitaNode, len(parts))
	for i, part := range parts {
		copied := *part
		copied.ID = int64(100 + i)
		made[i] = &copied
	}
	return made, nil
}

func (m *threadMedia) ReadPhotoUploads(ids []int64) ([]*entities.PhotoUpload, error) {
	return m.uploads, nil
}

func TestTheNotesAfterAVideoAreMadeWithIt(t *testing.T) {
	f := newFixture(t)
	f.uploads.upload.Warning = "other"
	f.uploads.upload.WarningText = "Spoilers"
	f.uploads.upload.ThreadAfter = `[{"content":"two","language":"en"},{"content":"three"}]`
	media := &threadMedia{}
	f.worker.Threads.Media = media

	if worked, err := f.worker.Once(); err != nil || !worked {
		t.Fatalf("worked %v %v", worked, err)
	}
	if f.uploads.upload.Status != videos.StatusReady {
		t.Fatalf("the upload ended as %+v", f.uploads.upload)
	}
	// Each a reply to the one before, the first to the video's post, by
	// its writer on their own profile, with the thread's warning.
	if media.parentID != 77 || len(media.parts) != 2 {
		t.Fatalf("made under %d: %d notes", media.parentID, len(media.parts))
	}
	for _, part := range media.parts {
		if part.CreatedBy != 5 || part.OwnerID != 5 || part.Type != an_const.NodeMediumNoteEntityType ||
			part.Warning != "other" || part.WarningText != "Spoilers" {
			t.Errorf("a note made as %+v", part)
		}
	}
	if media.parts[0].Body != "two" || media.parts[0].Language != "en" || media.parts[1].Body != "three" {
		t.Errorf("the notes say %q %q", media.parts[0].Body, media.parts[1].Body)
	}
	// The upload after them answers the last.
	if f.uploads.followedOn != 101 {
		t.Errorf("the next upload answers %d", f.uploads.followedOn)
	}
}

func TestAVideoAloneLetsTheNextGoAfterItself(t *testing.T) {
	f := newFixture(t)
	if worked, err := f.worker.Once(); err != nil || !worked {
		t.Fatalf("worked %v %v", worked, err)
	}
	if f.uploads.followedOn != 77 {
		t.Errorf("the next upload answers %d", f.uploads.followedOn)
	}
}

func TestNotesThatMayNotBeMadeStopTheThread(t *testing.T) {
	f := newFixture(t)
	// A picture that is not there to be the writer's.
	f.uploads.upload.ThreadAfter = `[{"uploads":[{"upload_id":4}]}]`
	f.worker.Threads.Media = &threadMedia{}
	f.worker.Threads.Actors = nil

	if worked, err := f.worker.Once(); err != nil || !worked {
		t.Fatalf("worked %v %v", worked, err)
	}
	if f.uploads.upload.Status != videos.StatusFailed || f.uploads.upload.Error != constants.FailedThreadNotes {
		t.Fatalf("the upload ended as %s %q", f.uploads.upload.Status, f.uploads.upload.Error)
	}
	// Its post taken back, and the thread stopped behind it.
	if len(f.posts.deleted) != 1 || f.posts.deleted[0] != 77 || f.uploads.stopped == 0 {
		t.Errorf("deleted %v, threads stopped %d times", f.posts.deleted, f.uploads.stopped)
	}
}

func TestNotesNotMadeForNowAreTriedAgain(t *testing.T) {
	f := newFixture(t)
	f.uploads.upload.ThreadAfter = `[{"content":"two"}]`
	f.worker.Threads.Media = &threadMedia{fail: errors.New("the graph is away")}

	if worked, err := f.worker.Once(); err != nil || !worked {
		t.Fatalf("worked %v %v", worked, err)
	}
	if f.uploads.upload.Status != videos.StatusProcessing || f.uploads.released != 1 || len(f.posts.deleted) != 1 {
		t.Errorf("ended as %s, released %d, deleted %v", f.uploads.upload.Status, f.uploads.released, f.posts.deleted)
	}
}

// A cover its author chose while uploading a sound becomes the post's
// cover, in place of the picture the file carries, and the picture as it
// was sent is let go (roadmap row 184 of anahita-web).
func TestACoverChosenWhileUploadingIsTheSoundsCover(t *testing.T) {
	f := newFixture(t)
	f.uploads.upload.Kind = videos.KindAudio
	f.encoder.cover = true
	f.worker.AudioMaxBytes, f.worker.AudioMaxSeconds = 1<<20, 3600
	folder := videos.Folder(9, f.uploads.upload.ID)
	f.store.kept[videos.GivenCoverKey(folder)] = []byte("a picture chosen")

	if worked, err := f.worker.Once(); err != nil || !worked {
		t.Fatalf("worked %v %v", worked, err)
	}
	if f.encoder.pictures != 1 || string(f.store.kept[folder+"cover.jpg"]) != "a cover chosen" {
		t.Errorf("made %d, its cover %q", f.encoder.pictures, f.store.kept[folder+"cover.jpg"])
	}
	if _, left := f.store.kept[videos.GivenCoverKey(folder)]; left {
		t.Error("the picture as sent is still there")
	}
	audio := videos.AudioFromMeta(f.posts.added[0].Meta)
	if audio == nil || audio.Cover != folder+"cover.jpg" {
		t.Errorf("the post: %+v", audio)
	}
}
