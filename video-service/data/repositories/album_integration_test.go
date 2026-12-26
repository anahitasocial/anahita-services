package repositories

import (
	"sync"
	"testing"
	"time"

	"anahita-libs/videos"

	"github.com/google/uuid"
)

// An audio album against MySQL (anahita-web row 205): its uploads kept
// with their place, its post taken by one worker alone, and an album whose
// last recordings never came found after the wait.

func addAlbum(t *testing.T, r *UploadsRepo, size int) []*Upload {
	t.Helper()
	first := &Upload{
		ID: uuid.NewString(), PersonID: 5, OwnerID: 5, Kind: videos.KindAudio, Name: "Ceres at night",
		Access: "public", DeclaredBytes: 1000, AlbumSize: size, FileName: "01 Dawn.flac",
	}
	first.AlbumID = first.ID
	first.SourceKey = videos.SourceKey(5, first.ID)
	if err := r.Add(first); err != nil {
		t.Fatal(err)
	}
	uploads := []*Upload{first}
	for i := 1; i < size; i++ {
		next := *first
		next.ID, next.AlbumPosition, next.AlbumSize, next.RecordingName = uuid.NewString(), i, 0, "Tycho"
		next.SourceKey = videos.SourceKey(5, next.ID)
		if err := r.Add(&next); err != nil {
			t.Fatal(err)
		}
		uploads = append(uploads, &next)
	}
	return uploads
}

func makeAll(t *testing.T, r *UploadsRepo, uploads ...*Upload) {
	t.Helper()
	for _, upload := range uploads {
		if err := r.ToProcessing(upload.ID, 1000); err != nil {
			t.Fatal(err)
		}
		if err := r.ToMade(upload.ID, `{"key":"k"}`); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAlbumUploadsAreKeptInOrder(t *testing.T) {
	r := testRepo(t)
	uploads := addAlbum(t, r, 3)

	got, err := r.Album(uploads[0].ID)
	if err != nil || len(got) != 3 {
		t.Fatalf("%d, %v", len(got), err)
	}
	for i, upload := range got {
		if upload.AlbumPosition != i || upload.AlbumID != uploads[0].ID {
			t.Errorf("%d: %+v", i, upload)
		}
	}
	if got[0].AlbumSize != 3 || got[0].FileName != "01 Dawn.flac" || got[1].RecordingName != "Tycho" {
		t.Errorf("kept as %+v / %+v", got[0], got[1])
	}
	// One post: counted once a day.
	if n, err := r.CountSince(5, time.Now().UTC().Add(-time.Hour)); err != nil || n != 1 {
		t.Errorf("counted %d, %v", n, err)
	}
}

func TestAnAlbumIsTakenOnceAllAreMade(t *testing.T) {
	r := testRepo(t)
	uploads := addAlbum(t, r, 3)
	makeAll(t, r, uploads[0], uploads[1])

	if got, err := r.TakeAlbum(uploads[0].ID, false); err != nil || got != nil {
		t.Fatalf("taken with one still to come: %v %v", got, err)
	}
	if err := r.ToProcessing(uploads[2].ID, 1000); err != nil {
		t.Fatal(err)
	}
	if err := r.ToFailed(uploads[2].ID, "not_a_video"); err != nil {
		t.Fatal(err)
	}

	// Two workers ask at once: one takes it.
	var wg sync.WaitGroup
	taken := make(chan []*Upload, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := r.TakeAlbum(uploads[0].ID, false)
			if err != nil {
				t.Error(err)
			}
			taken <- got
		}()
	}
	wg.Wait()
	close(taken)
	takers := 0
	for got := range taken {
		if got != nil {
			takers++
			if len(got) != 3 || got[0].Status != videos.StatusAssembling || got[2].Status != videos.StatusFailed {
				t.Errorf("taken as %s %s %s", got[0].Status, got[1].Status, got[2].Status)
			}
		}
	}
	if takers != 1 {
		t.Fatalf("taken by %d", takers)
	}

	if err := r.AlbumReady(uploads[0].ID, 77); err != nil {
		t.Fatal(err)
	}
	first, _ := r.Read(uploads[0].ID)
	if first.Status != videos.StatusReady || first.NodeID != 77 || first.Made != "" {
		t.Errorf("ended as %s %d %q", first.Status, first.NodeID, first.Made)
	}
}

func TestAnAlbumTakenBackWaitsAgain(t *testing.T) {
	r := testRepo(t)
	uploads := addAlbum(t, r, 2)
	makeAll(t, r, uploads...)
	if got, _ := r.TakeAlbum(uploads[0].ID, false); got == nil {
		t.Fatal("not taken")
	}
	if err := r.AlbumBack(uploads[0].ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.TakeAlbum(uploads[0].ID, false); got == nil {
		t.Fatal("not taken again")
	}
}

func TestAnAlbumWhoseLastNeverCameIsFoundAfterTheWait(t *testing.T) {
	r := testRepo(t)
	uploads := addAlbum(t, r, 3)
	makeAll(t, r, uploads[0])
	// Its second never sent, its third never begun.
	if err := r.ToCancelled(uploads[1].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec("DELETE FROM video_uploads WHERE id = ?", uploads[2].ID); err != nil {
		t.Fatal(err)
	}

	r.now = func() time.Time { return time.Now().UTC() }
	if ids, err := r.AlbumsWaiting(); err != nil || len(ids) != 0 {
		t.Fatalf("found before the wait: %v %v", ids, err)
	}
	r.now = func() time.Time { return time.Now().UTC().Add(2 * time.Hour) }
	ids, err := r.AlbumsWaiting()
	if err != nil || len(ids) != 1 || ids[0] != uploads[0].ID {
		t.Fatalf("found %v %v", ids, err)
	}
	if got, _ := r.TakeAlbum(uploads[0].ID, true); got == nil {
		t.Fatal("not taken after the wait")
	}
}

// How much of an upload is made is kept while a worker has it, and
// whether one has it is read with it (anahita-web row 226).
func TestProgressIsKeptWhileItIsMade(t *testing.T) {
	r := testRepo(t)
	upload := add(t, r, 5)
	if err := r.ToProcessing(upload.ID, 1000); err != nil {
		t.Fatal(err)
	}
	read, _ := r.Read(upload.ID)
	if read.Taken || read.Progress != 0 {
		t.Fatalf("before a worker took it: %+v", read)
	}
	if _, err := r.Claim(); err != nil {
		t.Fatal(err)
	}
	if err := r.EditProgress(upload.ID, 140); err != nil {
		t.Fatal(err)
	}
	read, _ = r.Read(upload.ID)
	if !read.Taken || read.Progress != 100 {
		t.Fatalf("while it is made: taken %v, %d", read.Taken, read.Progress)
	}
}
