package responses

import (
	"testing"

	"anahita-libs/data/entities"
	"anahita-libs/videos"
)

// A video's captions are listed with the address each is read at, in the
// order they are kept, named for their files (roadmap row 231 of
// anahita-web).
func TestAVideoListsItsCaptions(t *testing.T) {
	meta, err := videos.IntoMeta(nil, &videos.Video{
		Renditions: []videos.Rendition{{Height: 720, Width: 1280, Key: "f/720.mp4"}},
		Captions: []videos.Caption{
			{Lang: "en", Label: "English SDH", Key: "f/captions-1.vtt"},
			// Changed after posting: its file's number, not its place.
			{Key: "f/captions-4.vtt"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	node := &entities.AnahitaNode{}
	node.ID = 42
	node.Type = videos.NodeType
	node.Meta = meta

	video := NewVideo(node)
	if video == nil || len(video.Captions) != 2 {
		t.Fatalf("video: %+v", video)
	}
	if got := video.Captions[0]; got.Lang != "en" || got.Label != "English SDH" || got.URL != "/videos/42/files/captions-1.vtt" {
		t.Errorf("first: %+v", got)
	}
	if got := video.Captions[1]; got.Lang != "" || got.URL != "/videos/42/files/captions-4.vtt" {
		t.Errorf("second: %+v", got)
	}
}
