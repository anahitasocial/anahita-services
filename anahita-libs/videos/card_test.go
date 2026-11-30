package videos

import (
	"strings"
	"testing"

	"anahita-libs/data/entities"
)

// A card is drawn from the post's cover, then the file's picture, then the
// author's profile photo; and named by what it was drawn from.
func TestACardIsDrawnFromTheFirstPictureThereIs(t *testing.T) {
	audio := &Audio{Key: "assets/v1/video-service/videos/5/u1/audio.m4a", Cover: "assets/v1/video-service/videos/5/u1/cover.jpg"}
	author := &entities.AnahitaNode{ID: 5, Type: "node.actor.person-service.person.v1", AvatarFilename: "face.jpg"}
	post := &entities.AnahitaNode{ID: 9, OwnerID: 5, Type: AudioNodeType, CoverFilename: "given.jpg"}

	if got := CardSource(post, author, audio); !strings.Contains(got, "covers/") || !strings.Contains(got, "given_large.jpg") {
		t.Errorf("with a cover given: %q", got)
	}
	post.CoverFilename = ""
	if got := CardSource(post, author, audio); got != audio.Cover {
		t.Errorf("with the file's picture: %q", got)
	}
	audio.Cover = ""
	if got := CardSource(post, author, audio); !strings.Contains(got, "avatars/") || !strings.Contains(got, "face_large.jpg") {
		t.Errorf("with the profile photo: %q", got)
	}
	if got := CardSource(post, nil, audio); got != "" {
		t.Errorf("with nothing: %q", got)
	}
}

func TestACardIsKeptBesideItsSoundNamedByItsPicture(t *testing.T) {
	audio := &Audio{Key: "assets/v1/video-service/videos/5/u1/audio.m4a"}
	one := CardKey(audio, "covers/a.jpg")
	if !strings.HasPrefix(one, "assets/v1/video-service/videos/5/u1/card-") || !strings.HasSuffix(one, ".jpg") {
		t.Errorf("where: %q", one)
	}
	if CardKey(audio, "covers/a.jpg") != one || CardKey(audio, "covers/b.jpg") == one {
		t.Error("the same picture, the same card; another, another")
	}
	if got := CardKey(audio, ""); got != "assets/v1/video-service/videos/5/u1/card-plain.jpg" {
		t.Errorf("with no picture: %q", got)
	}
	if CardKey(nil, "x") != "" || CardKey(&Audio{}, "x") != "" {
		t.Error("no sound, no card")
	}
}

func TestTheLengthReadsAsAPersonReadsIt(t *testing.T) {
	for seconds, want := range map[float64]string{0: "0:00", 4.4: "0:04", 222: "3:42", 3727: "1:02:07", -3: "0:00"} {
		if got := Clock(seconds); got != want {
			t.Errorf("%v: %q, not %q", seconds, got, want)
		}
	}
}
