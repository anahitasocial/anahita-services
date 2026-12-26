package worker

import (
	"context"
	"os"
	"testing"

	"anahita-libs/videos"

	"video/data/repositories"
	"video/encode"
)

// An audio album's uploads, kept as the repository keeps them: each claimed
// in turn, made, and the album taken once AlbumDone says so.
type fakeAlbum struct {
	repositories.UploadsInterface
	uploads []*repositories.Upload
	taken   int
}

func (f *fakeAlbum) find(id string) *repositories.Upload {
	for _, upload := range f.uploads {
		if upload.ID == id {
			return upload
		}
	}
	return nil
}

func (f *fakeAlbum) Claim() (*repositories.Upload, error) {
	for _, upload := range f.uploads {
		if upload.Status == videos.StatusProcessing {
			upload.Attempts++
			copied := *upload
			return &copied, nil
		}
	}
	return nil, nil
}

func (f *fakeAlbum) Read(id string) (*repositories.Upload, error) {
	copied := *f.find(id)
	return &copied, nil
}

func (f *fakeAlbum) ToMade(id, made string) error {
	upload := f.find(id)
	if upload.Status != videos.StatusProcessing {
		return repositories.ErrNotInState
	}
	upload.Status, upload.Made = videos.StatusMade, made
	return nil
}

func (f *fakeAlbum) ToFailed(id, reason string) error {
	upload := f.find(id)
	upload.Status, upload.Error = videos.StatusFailed, reason
	return nil
}

func (f *fakeAlbum) StopThreads(reason string) (int64, error)  { return 0, nil }
func (f *fakeAlbum) EditProgress(id string, percent int) error { return nil }
func (f *fakeAlbum) Release(id string) error                   { return nil }

func (f *fakeAlbum) TakeAlbum(albumID string, waited bool) ([]*repositories.Upload, error) {
	if !repositories.AlbumDone(f.uploads, albumID, waited) {
		return nil, nil
	}
	f.taken++
	out := make([]*repositories.Upload, 0, len(f.uploads))
	for _, upload := range f.uploads {
		if upload.Status == videos.StatusMade {
			upload.Status = videos.StatusAssembling
		}
		copied := *upload
		out = append(out, &copied)
	}
	return out, nil
}

func (f *fakeAlbum) AlbumReady(albumID string, nodeID int64) error {
	for _, upload := range f.uploads {
		if upload.Status == videos.StatusAssembling {
			upload.Status, upload.NodeID = videos.StatusReady, nodeID
		}
	}
	return nil
}

func (f *fakeAlbum) AlbumBack(albumID string) error {
	for _, upload := range f.uploads {
		if upload.Status == videos.StatusAssembling {
			upload.Status = videos.StatusMade
		}
	}
	return nil
}

func albumFixture(t *testing.T, names ...string) (*fixture, *fakeAlbum) {
	t.Helper()
	f := newFixture(t)
	first := f.uploads.upload
	album := &fakeAlbum{}
	for i, name := range names {
		upload := *first
		if i > 0 {
			upload.ID = first.ID[:len(first.ID)-1] + string(rune('a'+i))
		}
		upload.Kind = videos.KindAudio
		upload.AlbumID = first.ID
		upload.AlbumPosition = i
		upload.AlbumSize = len(names)
		upload.FileName = name
		upload.SourceKey = videos.SourceKey(5, upload.ID)
		f.store.kept[upload.SourceKey] = []byte("a recording")
		album.uploads = append(album.uploads, &upload)
	}
	f.worker.Uploads = album
	f.worker.AudioMaxBytes, f.worker.AudioMaxSeconds = 1<<20, 3600
	return f, album
}

func work(t *testing.T, f *fixture) {
	t.Helper()
	for i := 0; i < 30; i++ {
		worked, err := f.worker.Once()
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			return
		}
	}
	t.Fatal("never done")
}

// THE RULE THIS GUARDS (the user, 2026-12-19, anahita-web row 205): an
// audio album is one post, made once its last recording is, of them all
// in order, each named by its uploader, else its file's title, else its
// file's name.
func TestAnAlbumBecomesOnePost(t *testing.T) {
	f, album := albumFixture(t, "01 Dawn chorus.flac", "02 Ceres.mp3", "03 Tycho.ogg")
	album.uploads[1].RecordingName = "Ceres at night"

	work(t, f)

	if len(f.posts.added) != 1 || album.taken != 1 {
		t.Fatalf("%d posts, taken %d times", len(f.posts.added), album.taken)
	}
	post := f.posts.added[0]
	audio := videos.AudioFromMeta(post.Meta)
	if post.Type != videos.AudioNodeType || post.Name != "Sunset from the bridge" || audio == nil {
		t.Fatalf("the post: %s %q %s", post.Type, post.Name, post.Meta)
	}
	names := []string{}
	for _, recording := range audio.Album {
		names = append(names, recording.Name)
	}
	want := []string{"01 Dawn chorus", "Ceres at night", "03 Tycho"}
	if len(names) != 3 || names[0] != want[0] || names[1] != want[1] || names[2] != want[2] {
		t.Fatalf("recordings %v, want %v", names, want)
	}
	if audio.Key != audio.Album[0].Key || audio.Album[1].Key == audio.Album[0].Key {
		t.Errorf("keys: %q %+v", audio.Key, audio.Album)
	}
	for _, upload := range album.uploads {
		if upload.Status != videos.StatusReady || upload.NodeID != 77 {
			t.Errorf("upload %s: %s %d", upload.ID, upload.Status, upload.NodeID)
		}
		if _, ok := f.store.kept[upload.SourceKey]; ok {
			t.Errorf("upload %s: what was sent still kept", upload.ID)
		}
	}
}

// A recording that fails is left out, and the album posted without it.
func TestAnAlbumIsPostedWithoutWhatFailed(t *testing.T) {
	f, album := albumFixture(t, "a.flac", "b.flac", "c.flac")
	f.store.kept[album.uploads[1].SourceKey] = []byte(notASound)
	f.worker.Encoder = &badOne{fakeEncoder: f.encoder}

	work(t, f)

	if len(f.posts.added) != 1 {
		t.Fatalf("%d posts", len(f.posts.added))
	}
	audio := videos.AudioFromMeta(f.posts.added[0].Meta)
	if len(audio.Album) != 2 || audio.Album[0].Name != "a" || audio.Album[1].Name != "c" {
		t.Fatalf("recordings %+v", audio.Album)
	}
	if album.uploads[1].Status != videos.StatusFailed || album.uploads[1].Error == "" {
		t.Errorf("the one that failed: %s %q", album.uploads[1].Status, album.uploads[1].Error)
	}
}

// Nothing is posted while a recording is still to be sent; after the
// wait, the album is posted with what there is.
func TestAnAlbumWaitsForItsRecordings(t *testing.T) {
	f, album := albumFixture(t, "a.flac", "b.flac", "c.flac")
	album.uploads[2].Status = videos.StatusUploading

	work(t, f)
	if len(f.posts.added) != 0 {
		t.Fatalf("posted before its last recording was sent")
	}

	album.uploads[2].Status = videos.StatusCancelled
	f.worker.album(album.uploads[0].ID, true)
	if len(f.posts.added) != 1 || len(videos.AudioFromMeta(f.posts.added[0].Meta).Album) != 2 {
		t.Fatalf("not posted with what there was: %d", len(f.posts.added))
	}
}

// badOne refuses a file that says it is not a sound.
type badOne struct {
	*fakeEncoder
}

const notASound = "not a sound"

func (b *badOne) ProbeSound(ctx context.Context, path string, max int) (*encode.SoundInfo, string, error) {
	if content, err := os.ReadFile(path); err == nil && string(content) == notASound {
		return nil, "", encode.ErrNotASound
	}
	return b.fakeEncoder.ProbeSound(ctx, path, max)
}

// THE RULE THIS GUARDS (the user, 2026-12-19, anahita-web row 226): an
// album's cover image is the one chosen for it, and each recording keeps
// the picture its own file carried, the first's too; only the first is
// made a video for Bluesky.
func TestAnAlbumKeepsEachRecordingsArt(t *testing.T) {
	f, album := albumFixture(t, "a.mp3", "b.mp3", "c.mp3")
	f.encoder.cover = true
	first := album.uploads[0]
	firstFolder := videos.Folder(9, first.ID)
	f.store.kept[videos.GivenCoverKey(firstFolder)] = []byte("a picture chosen")

	work(t, f)

	audio := videos.AudioFromMeta(f.posts.added[0].Meta)
	if audio.Cover != firstFolder+"cover.jpg" || string(f.store.kept[firstFolder+"cover.jpg"]) != "a cover chosen" {
		t.Errorf("the album's cover image: %q", audio.Cover)
	}
	for i, recording := range audio.Album {
		folder := videos.Folder(9, album.uploads[i].ID)
		want := folder + "cover.jpg"
		if i == 0 {
			want = folder + "art.jpg"
		}
		if recording.Cover != want {
			t.Errorf("recording %d's art: %q, want %q", i+1, recording.Cover, want)
		}
	}
	if f.encoder.stills != 1 {
		t.Errorf("made %d videos for Bluesky, want the first's alone", f.encoder.stills)
	}
}

// With no cover chosen, the album's cover image is its first recording's
// own picture.
func TestAnAlbumWithNoCoverChosenHasItsFirstRecordingsArt(t *testing.T) {
	f, _ := albumFixture(t, "a.mp3", "b.mp3")
	f.encoder.cover = true

	work(t, f)

	audio := videos.AudioFromMeta(f.posts.added[0].Meta)
	if audio.Cover == "" || audio.Cover != audio.Album[0].Cover {
		t.Errorf("cover image %q, first recording's art %q", audio.Cover, audio.Album[0].Cover)
	}
}
