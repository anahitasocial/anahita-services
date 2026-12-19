package ap

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"anahita-libs/data/entities"
	"anahita-libs/site"
	"anahita-libs/videos"
)

func TestAPostWithAVideo(t *testing.T) {
	for attachment, want := range map[string]bool{
		`[{"type":"Document","mediaType":"video/mp4","url":"https://elsewhere.example/a.mp4"}]`: true,
		`{"type":"Document","mediaType":"VIDEO/webm","url":"https://elsewhere.example/a.webm"}`: true,
		`[{"type":"Audio","url":"https://elsewhere.example/a.ogg"}]`:                            true,
		`[{"type":"Document","mediaType":"audio/ogg","url":"https://elsewhere.example/a.ogg"}]`: true,
		`[{"type":"Document","mediaType":"image/png","url":"https://elsewhere.example/a.png"}]`: false,
		`not one`: false,
	} {
		note := ReceivedNote{Attachment: json.RawMessage(attachment)}
		if got := note.HasVideo(); got != want {
			t.Errorf("%s: %v", attachment, got)
		}
	}
	if (&ReceivedNote{}).HasVideo() {
		t.Error("a post with nothing attached was said to have a video")
	}
}

func TestThePageOfAPost(t *testing.T) {
	const id = "https://elsewhere.example/users/data/statuses/1"
	for address, want := range map[string]string{
		`"https://elsewhere.example/@data/1"`: "https://elsewhere.example/@data/1",
		`"https://other.example/@data/1"`:     id,
		`"http://elsewhere.example/@data/1"`:  id,
		`""`:                                  id,
	} {
		note := ReceivedNote{ID: id, URL: json.RawMessage(address)}
		if got := note.Page(); got != want {
			t.Errorf("%s: %s", address, got)
		}
	}
	if got := (&ReceivedNote{ID: id}).Page(); got != id {
		t.Errorf("with no address: %s", got)
	}
}

// A video or a sound that came with a post is read with its picture, as
// Mastodon sends it (roadmap rows 120 and 137).
func TestAPostsVideoOrSoundIsReadWithItsPicture(t *testing.T) {
	var note ReceivedNote
	raw := `{"id":"https://m.example/notes/1","attachment":[
		{"type":"Document","mediaType":"image/png","url":"https://m.example/a.png"},
		{"type":"Document","mediaType":"video/mp4","url":"https://m.example/v.mp4","name":"A cat","icon":{"type":"Image","url":"https://m.example/v.jpg"}}]}`
	if err := json.Unmarshal([]byte(raw), &note); err != nil {
		t.Fatal(err)
	}
	media := note.Media()
	if media == nil || !media.IsVideo() || media.URL != "https://m.example/v.mp4" || media.Poster() != "https://m.example/v.jpg" {
		t.Fatalf("media: %+v", media)
	}

	_ = json.Unmarshal([]byte(`{"attachment":{"type":"Audio","mediaType":"audio/mpeg","url":"https://m.example/s.mp3","icon":"http://plain.example/c.jpg"}}`), &note)
	if media := note.Media(); media == nil || !media.IsAudio() || media.Poster() != "" {
		t.Errorf("sound: %+v", media)
	}
	_ = json.Unmarshal([]byte(`{"attachment":{"type":"Video","url":"http://plain.example/v.mp4"}}`), &note)
	if note.Media() != nil {
		t.Errorf("a video at a plain address was taken")
	}
}

// An audio post goes with its sound and, as its picture, its square
// picture at the API: the wide card would be cut to its grey middle
// (roadmap row 184 of anahita-web).
func TestASoundGoesWithItsSquarePicture(t *testing.T) {
	a := Addresses{Site: site.Addresses{Domain: "example.org", WebURL: "https://example.org", APIURL: "https://api.example.org"}}
	post := &entities.AnahitaNode{ID: 42, UUID: "u-42", Type: videos.AudioNodeType}
	note := (&Note{}).WithAudio(a, post, &videos.Audio{Key: "k/audio.m4a", Duration: 20})

	if len(note.Attachment) != 1 {
		t.Fatalf("attachments: %+v", note.Attachment)
	}
	sent := note.Attachment[0]
	if sent.Type != "Audio" || sent.Icon == nil ||
		sent.Icon.URL != "https://api.example.org/videos/42/files/picture.jpg" || sent.Icon.MediaType != "image/jpeg" {
		t.Errorf("sent: %+v %+v", sent, sent.Icon)
	}
}

// THE RULE THIS GUARDS (the user, 2026-12-19, anahita-web row 205): an
// audio album goes to the fediverse as its first four recordings, each
// named, the first at the post's video address; with more, its words end
// with its address here, where they all are.
func TestAnAudioAlbumGoesAsItsFirstFour(t *testing.T) {
	a := Addresses{Site: site.Addresses{Domain: "example.org", WebURL: "https://example.org", APIURL: "https://api.example.org"}}
	post := &entities.AnahitaNode{ID: 42, UUID: "u-42", Type: videos.AudioNodeType}
	album := func(n int) *videos.Audio {
		audio := &videos.Audio{Key: "k/0.m4a"}
		for i := 0; i < n; i++ {
			audio.Album = append(audio.Album, videos.Recording{Name: fmt.Sprintf("Ceres %d", i+1), Key: fmt.Sprintf("k/%d.m4a", i)})
		}
		return audio
	}

	note := (&Note{URL: "https://example.org/audio/42", Content: "<p>Night sounds</p>"}).WithAudio(a, post, album(6))
	if len(note.Attachment) != 4 {
		t.Fatalf("attachments: %d", len(note.Attachment))
	}
	if note.Attachment[0].URL != a.Video("u-42") || note.Attachment[3].URL != "https://api.example.org/ap/notes/u-42/recordings/3" ||
		note.Attachment[2].Name != "Ceres 3" || note.Attachment[1].Type != "Audio" || note.Attachment[1].Icon == nil {
		t.Errorf("sent: %+v", note.Attachment)
	}
	if !strings.HasSuffix(note.Content, `<p><a href="https://example.org/audio/42">example.org/audio/42</a></p>`) {
		t.Errorf("words: %q", note.Content)
	}

	short := (&Note{URL: "https://example.org/audio/42", Content: "<p>Night sounds</p>"}).WithAudio(a, post, album(3))
	if len(short.Attachment) != 3 || short.Content != "<p>Night sounds</p>" {
		t.Errorf("an album of three: %d, %q", len(short.Attachment), short.Content)
	}
}
