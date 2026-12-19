package repositories

import (
	"anahita-libs/videos"
	"testing"
)

// THE RULE THIS GUARDS (the user, 2026-12-19, anahita-web row 205): an
// audio album's post is made once every recording it was begun with is
// done, the ones that failed left out; or, after a wait, of whatever was
// made, those never sent given up. Never while one is still being sent or
// made, and never of nothing.
func TestAlbumDone(t *testing.T) {
	album := func(size int, states ...string) []*Upload {
		uploads := make([]*Upload, 0, len(states))
		for i, state := range states {
			id := "rec-" + string(rune('a'+i))
			if i == 0 {
				id = "first"
			}
			uploads = append(uploads, &Upload{ID: id, AlbumID: "first", AlbumPosition: i, AlbumSize: size, Status: state})
		}
		return uploads
	}
	made, failed, sending, making := videos.StatusMade, videos.StatusFailed, videos.StatusUploading, videos.StatusProcessing

	cases := []struct {
		name     string
		uploads  []*Upload
		waited   bool
		expected bool
	}{
		{"all made", album(3, made, made, made), false, true},
		{"one failed, the rest made", album(3, made, failed, made), false, true},
		{"the first failed, the rest made", album(3, failed, made, made), false, true},
		{"one still being sent", album(3, made, sending, made), false, false},
		{"one still being made", album(3, made, making, made), true, false},
		{"one never begun", album(3, made, made), false, false},
		{"one never begun, waited", album(3, made, made), true, true},
		{"all failed", album(2, failed, failed), true, false},
		{"taken by another", album(2, videos.StatusAssembling, made), false, false},
	}
	for _, c := range cases {
		if got := AlbumDone(c.uploads, "first", c.waited); got != c.expected {
			t.Errorf("%s: %v, want %v", c.name, got, c.expected)
		}
	}
}
