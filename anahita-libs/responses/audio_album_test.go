package responses

import (
	"testing"

	"anahita-libs/data/entities"
	"anahita-libs/videos"
)

// An audio album is answered with its recordings, in order, each at its
// own address under the post, the first also at audio.m4a; a sound alone
// with none (anahita-web row 205).
func TestNewAudioAlbum(t *testing.T) {
	node := entities.NewAnahitaNode()
	node.ID = 41
	node.Type = videos.AudioNodeType
	meta, err := videos.AudioIntoMeta(nil, &videos.Audio{
		Key: "f/a.m4a", Duration: 60, Name: "Dawn chorus",
		Album: []videos.Recording{
			{Name: "Dawn chorus", Duration: 60, Key: "f/a.m4a"},
			{Name: "Tycho Station", Duration: 90, Key: "g/a.m4a", Peaks: []int{1, 2}, Cover: "g/cover.jpg"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	node.Meta = meta

	audio := NewAudio(node)
	if audio.Name != "Dawn chorus" || len(audio.Recordings) != 2 {
		t.Fatalf("got %+v", audio)
	}
	second := audio.Recordings[1]
	if second.Name != "Tycho Station" || second.Duration != 90 || second.URL != videos.NamedPath(41, "audio-2.m4a") || len(second.Peaks) != 2 {
		t.Fatalf("second %+v", second)
	}

	// Each with the picture its file carried, at its own address (row 226).
	if audio.Recordings[0].Cover != "" || second.Cover != videos.NamedPath(41, "cover-2.jpg") {
		t.Fatalf("pictures %q, %q", audio.Recordings[0].Cover, second.Cover)
	}

	alone, _ := videos.AudioIntoMeta(nil, &videos.Audio{Key: "f/a.m4a", Duration: 60})
	node.Meta = alone
	if got := NewAudio(node); got.Name != "" || got.Recordings != nil {
		t.Fatalf("a sound alone answered as an album: %+v", got)
	}
}
