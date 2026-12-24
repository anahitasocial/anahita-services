package handlers

import (
	"context"
	"testing"

	"anahita-libs/videos"
	"video/data/repositories"
)

// limitsOf is a stand-in for posts.Limits: the profiles with a Bluesky
// account connected.
type limitsOf map[int64]bool

func (l limitsOf) For(ctx context.Context, profileID int64) int { return 500 }
func (l limitsOf) CaptionMax(ctx context.Context, profileID int64) int64 {
	if l[profileID] {
		return videos.CaptionBlueskyMaxBytes
	}
	return 0
}

// THE RULE THIS GUARDS: a caption file is held to the smallest limit of
// the networks its post goes to (the user, 2026-12-23): Bluesky's 20,000
// bytes where the post goes there, a megabyte where it does not, as a
// private post, one in the media library, or a profile with no Bluesky
// account.
func TestACaptionFileIsHeldToWhereItsPostGoes(t *testing.T) {
	const ana, bo = 7, 8
	h := &videoHandler{&Env{Limits: limitsOf{ana: true}}}
	large := int64(videos.CaptionMaxBytes)
	small := int64(videos.CaptionBlueskyMaxBytes)

	for name, c := range map[string]struct {
		upload repositories.Upload
		want   int64
	}{
		"public, on Bluesky":      {repositories.Upload{PersonID: ana, OwnerID: ana, Access: "public"}, small},
		"followers only":          {repositories.Upload{PersonID: ana, OwnerID: ana, Access: "followers"}, large},
		"in the media library":    {repositories.Upload{PersonID: ana, OwnerID: ana, Access: "public", LibraryOnly: true}, large},
		"a reply, on Bluesky":     {repositories.Upload{PersonID: ana, OwnerID: ana, ParentID: 3}, small},
		"in a thread, on Bluesky": {repositories.Upload{PersonID: ana, OwnerID: ana, AfterUploadID: "x"}, small},
		"public, not on Bluesky":  {repositories.Upload{PersonID: bo, OwnerID: bo, Access: "public"}, large},
	} {
		if got := h.captionMax(context.Background(), &c.upload); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}

	// Where atproto-service is not there to ask, nothing holds it but the
	// installation's own.
	none := &videoHandler{&Env{}}
	if got := none.captionMax(context.Background(), &repositories.Upload{PersonID: ana, OwnerID: ana, Access: "public"}); got != large {
		t.Errorf("with nobody to ask: %d", got)
	}
}

// The tracks kept after posting are named by their numbers, each once and
// each one the video has; anything else is refused, not guessed at.
func TestTheTracksKeptAreNumbersTheVideoHas(t *testing.T) {
	if keep, ok := keptNumbers([]string{"3", " 1"}, 3); !ok || len(keep) != 2 || keep[0] != 3 || keep[1] != 1 {
		t.Fatalf("%v %v", keep, ok)
	}
	if keep, ok := keptNumbers(nil, 3); !ok || len(keep) != 0 {
		t.Fatal("none kept is all removed")
	}
	for _, bad := range [][]string{{"0"}, {"4"}, {"1", "1"}, {"one"}} {
		if _, ok := keptNumbers(bad, 3); ok {
			t.Errorf("%v taken", bad)
		}
	}
}
