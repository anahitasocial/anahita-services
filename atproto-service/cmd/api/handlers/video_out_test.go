package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/event"
	"anahita-libs/videos"
)

// fakeTransfers gives the address of a little server that answers with
// what is kept under each key.
type fakeTransfers struct {
	services.FileTransfersInterface
	server *httptest.Server
	kept   map[string][]byte
	asked  []string
}

func newTransfers(t *testing.T) *fakeTransfers {
	f := &fakeTransfers{kept: map[string][]byte{}}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, ok := f.kept[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(content)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeTransfers) DownloadURL(key string) (string, error) {
	f.asked = append(f.asked, key)
	return f.server.URL + "/" + key, nil
}

const clipFolder = "assets/v1/video-service/videos/1/abc/"

func aClipPost(id int64, duration float64) *entities.AnahitaNode {
	meta, _ := videos.IntoMeta(nil, &videos.Video{
		Duration: duration, Width: 1920, Height: 1080, Loop: true, Poster: clipFolder + "poster.jpg",
		Renditions: []videos.Rendition{
			{Height: 1080, Width: 1920, Key: clipFolder + "1080.mp4", Bytes: 9},
			{Height: 720, Width: 1280, Key: clipFolder + "720.mp4", Bytes: 5},
		},
	})
	return &entities.AnahitaNode{
		ID: id, Type: videos.NodeType, Enabled: true, OwnerID: anaID, CreatedBy: anaID,
		Access: constants.AnahitaAccessPublic, Name: "Beans growing", Body: "Day three", Meta: meta,
	}
}

func writtenPost(t *testing.T, w *writing) string {
	t.Helper()
	if len(w.sent.rows) == 0 {
		t.Fatal("nothing was written")
	}
	out, _ := json.Marshal(w.writer.records["app.bsky.feed.post/"+w.sent.rows[0].RKey])
	return string(out)
}

// THE RULE THIS GUARDS: a video post goes to Bluesky with its video, the
// 720p size read from storage a part at a time and given to Bluesky's
// video service (roadmap row 188 of anahita-web), its title above its
// words.
func TestAVideoPostGoesWithItsVideo(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()
	transfers := newTransfers(t)
	transfers.kept[clipFolder+"720.mp4"] = []byte("clip!")
	w.h.Transfers = transfers

	w.nodes.kept = append(w.nodes.kept, aClipPost(91, 2.4))
	w.heard("node.medium.video-service.video.added.v1", event.EventPayload{ObjectType: videos.NodeType, ObjectID: 91})
	if failed := w.drain(); len(failed) != 0 {
		t.Fatal(failed)
	}

	out := writtenPost(t, w)
	for _, want := range []string{
		`"text":"Beans growing\n\nDay three"`,
		`"embed":{"$type":"app.bsky.embed.video","video":{"$type":"blob","ref":{"$link":"video1"},"mimeType":"video/mp4","size":5}`,
		`"aspectRatio":{"width":1280,"height":720}`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the video post lacks %s:\n%s", want, out)
		}
	}
	// In two parts, as the video service takes them, and whole.
	if len(transfers.asked) != 2 || transfers.asked[0] != clipFolder+"720.mp4" {
		t.Errorf("read %v", transfers.asked)
	}
	if len(w.writer.videos) != 1 || w.writer.videos[0] != "clip!" {
		t.Errorf("sent %q", w.writer.videos)
	}
}

// THE RULE THIS GUARDS: a video goes to Bluesky with its captions or
// subtitles (roadmap row 231 of anahita-web), each a WebVTT file uploaded
// with its language; one with no language, or larger than Bluesky takes,
// is left out, and so is one that cannot be read.
func TestAVideoGoesToBlueskyWithItsCaptions(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()
	transfers := newTransfers(t)
	transfers.kept[clipFolder+"720.mp4"] = []byte("clip!")
	w.h.Transfers = transfers

	post := aClipPost(92, 2.4)
	clip := videos.FromMeta(post.Meta)
	clip.Captions = []videos.Caption{
		{Lang: "en", Key: clipFolder + "captions-1.vtt", Bytes: 30},
		{Key: clipFolder + "captions-2.vtt", Bytes: 30},                // no language
		{Lang: "fr", Key: clipFolder + "captions-3.vtt", Bytes: 20001}, // too large
		{Lang: "de", Key: clipFolder + "captions-4.vtt", Bytes: 30},    // not there
		{Lang: "pt-BR", Key: clipFolder + "captions-5.vtt", Bytes: 30},
	}
	post.Meta, _ = videos.IntoMeta(post.Meta, clip)
	w.files.content[clipFolder+"captions-1.vtt"] = []byte("WEBVTT\n\n00:01.000 --> 00:02.000\nHello\n")
	w.files.content[clipFolder+"captions-2.vtt"] = []byte("WEBVTT\n\n00:01.000 --> 00:02.000\n[rain]\n")
	w.files.content[clipFolder+"captions-3.vtt"] = []byte("WEBVTT")
	w.files.content[clipFolder+"captions-5.vtt"] = []byte("WEBVTT\n\n00:01.000 --> 00:02.000\nOlá\n")

	w.nodes.kept = append(w.nodes.kept, post)
	w.heard("node.medium.video-service.video.added.v1", event.EventPayload{ObjectType: videos.NodeType, ObjectID: 92})
	if failed := w.drain(); len(failed) != 0 {
		t.Fatal(failed)
	}

	out := writtenPost(t, w)
	if !strings.Contains(out, `"captions":[{"lang":"en","file":{"$type":"blob","ref":{"$link":"blob1"},"mimeType":"text/vtt"`) ||
		!strings.Contains(out, `{"lang":"pt-BR","file":{"$type":"blob","ref":{"$link":"blob2"}`) {
		t.Errorf("the captions sent:\n%s", out)
	}
	if strings.Count(out, `"lang":`) != 2 {
		t.Errorf("more than the two that may go:\n%s", out)
	}
}

// A video Bluesky's video service will not take, over the account's daily
// limit or not made ready, goes as a card that leads to it.
func TestAVideoBlueskyRefusesGoesAsACard(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()
	w.writer.refuseVideos = true
	transfers := newTransfers(t)
	transfers.kept[clipFolder+"720.mp4"] = []byte("clip!")
	w.h.Transfers = transfers
	w.files.content[clipFolder+"poster.jpg"] = aPicture(t)

	w.nodes.kept = append(w.nodes.kept, aClipPost(94, 2.4))
	w.heard("node.medium.video-service.video.added.v1", event.EventPayload{ObjectType: videos.NodeType, ObjectID: 94})
	if failed := w.drain(); len(failed) != 0 {
		t.Fatal(failed)
	}
	if out := writtenPost(t, w); !strings.Contains(out, `"$type":"app.bsky.embed.external"`) ||
		!strings.Contains(out, `"uri":"https://anahita.example/videos/94"`) {
		t.Errorf("not a card:\n%s", out)
	}
}

const soundFolder = "assets/v1/video-service/videos/1/def/"

func aSoundPost(id int64, still string) *entities.AnahitaNode {
	meta, _ := videos.AudioIntoMeta(nil, &videos.Audio{
		Key: soundFolder + "audio.m4a", Duration: 95, Bytes: 40,
		Still: still, StillBytes: 7,
	})
	return &entities.AnahitaNode{
		ID: id, Type: videos.AudioNodeType, Enabled: true, OwnerID: anaID, CreatedBy: anaID,
		Access: constants.AnahitaAccessPublic, Name: "Morning on Ceres", Body: "Birds", Meta: meta,
	}
}

// THE RULE THIS GUARDS: an audio post goes to Bluesky, which takes no
// sound, as a video, its picture still and square, with its title above
// its words (roadmap row 188 of anahita-web).
func TestASoundGoesToBlueskyAsAVideo(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()
	transfers := newTransfers(t)
	transfers.kept[soundFolder+"audio.mp4"] = []byte("a sound")
	w.h.Transfers = transfers

	w.nodes.kept = append(w.nodes.kept, aSoundPost(95, soundFolder+"audio.mp4"))
	w.heard("node.medium.video-service.audio.added.v1", event.EventPayload{ObjectType: videos.AudioNodeType, ObjectID: 95})
	if failed := w.drain(); len(failed) != 0 {
		t.Fatal(failed)
	}

	out := writtenPost(t, w)
	for _, want := range []string{
		`"text":"Morning on Ceres\n\nBirds"`,
		`"embed":{"$type":"app.bsky.embed.video","video":{"$type":"blob","ref":{"$link":"video1"},"mimeType":"video/mp4","size":7}`,
		`"aspectRatio":{"width":720,"height":720}`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the audio post lacks %s:\n%s", want, out)
		}
	}
	if len(w.writer.videos) != 1 || w.writer.videos[0] != "a sound" {
		t.Errorf("sent %q", w.writer.videos)
	}
}

// One with no video made, as before row 188, or one Bluesky will not take,
// goes as its listening card, "Listen on …".
func TestASoundWithNoVideoGoesAsItsCard(t *testing.T) {
	for _, c := range []struct {
		what   string
		still  string
		refuse bool
	}{
		{"made before", "", false},
		{"refused", soundFolder + "audio.mp4", true},
	} {
		t.Run(c.what, func(t *testing.T) {
			w, _ := writingWorld(t)
			w.connect()
			w.writer.refuseVideos = c.refuse
			transfers := newTransfers(t)
			transfers.kept[soundFolder+"audio.mp4"] = []byte("a sound")
			w.h.Transfers = transfers

			w.nodes.kept = append(w.nodes.kept, aSoundPost(96, c.still))
			w.heard("node.medium.video-service.audio.added.v1", event.EventPayload{ObjectType: videos.AudioNodeType, ObjectID: 96})
			if failed := w.drain(); len(failed) != 0 {
				t.Fatal(failed)
			}
			if out := writtenPost(t, w); !strings.Contains(out, `"title":"Listen on anahita.example · 1:35"`) {
				t.Errorf("not its card:\n%s", out)
			}
		})
	}
}

// A video longer than Bluesky takes goes as a card that leads to it, with
// its poster; nothing of the video is read.
func TestAVideoTooLongForBlueskyGoesAsACard(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()
	transfers := newTransfers(t)
	w.h.Transfers = transfers
	w.files.content[clipFolder+"poster.jpg"] = aPicture(t)

	w.nodes.kept = append(w.nodes.kept, aClipPost(92, 601))
	w.heard("node.medium.video-service.video.added.v1", event.EventPayload{ObjectType: videos.NodeType, ObjectID: 92})
	if failed := w.drain(); len(failed) != 0 {
		t.Fatal(failed)
	}

	out := writtenPost(t, w)
	for _, want := range []string{
		`"$type":"app.bsky.embed.external"`, `"uri":"https://anahita.example/videos/92"`, `"title":"Beans growing"`,
		`"thumb":{"$type":"blob","ref":{"$link":"blob1"}`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the card lacks %s:\n%s", want, out)
		}
	}
	if len(transfers.asked) != 0 {
		t.Errorf("the video was read: %v", transfers.asked)
	}
}

func TestAVideoPostWithNoVideoYetIsNotWritten(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()
	post := aClipPost(93, 2)
	post.Meta = nil
	w.nodes.kept = append(w.nodes.kept, post)

	w.heard("node.medium.video-service.video.added.v1", event.EventPayload{ObjectType: videos.NodeType, ObjectID: 93})
	if len(w.queue.waiting) != 0 {
		t.Errorf("waiting %d", len(w.queue.waiting))
	}
}

// An audio post's card on Bluesky says where it is listened to and for how
// long; its own words are the post's text, said once (roadmap row 184 of
// anahita-web).
func TestAnAudioCardSaysWhereAndHowLong(t *testing.T) {
	note := &entities.AnahitaNode{Type: videos.AudioNodeType, Body: "Morning on Ceres"}
	note.Meta, _ = videos.AudioIntoMeta(nil, &videos.Audio{Key: "k/audio.m4a", Duration: 20.2})
	if got := listenTitle("banu.io", note); got != "Listen on banu.io · 0:20" {
		t.Errorf("title: %q", got)
	}
	note.Meta = nil
	if got := listenTitle("banu.io", note); got != "Listen on banu.io" {
		t.Errorf("with no length: %q", got)
	}
}

// THE RULE THIS GUARDS (the user, 2026-12-19, anahita-web row 205): an
// audio album goes to Bluesky as its first recording, a video as a sound
// alone does, and its words end with its address here, where they all
// are.
func TestAnAudioAlbumGoesToBlueskyAsItsFirst(t *testing.T) {
	w, _ := writingWorld(t)
	w.connect()
	transfers := newTransfers(t)
	transfers.kept[soundFolder+"audio.mp4"] = []byte("a sound")
	w.h.Transfers = transfers

	post := aSoundPost(97, soundFolder+"audio.mp4")
	audio := videos.AudioFromMeta(post.Meta)
	audio.Album = []videos.Recording{{Name: "Dawn", Key: audio.Key}, {Name: "Dusk", Key: soundFolder + "b.m4a"}}
	post.Meta, _ = videos.AudioIntoMeta(post.Meta, audio)
	w.nodes.kept = append(w.nodes.kept, post)
	w.heard("node.medium.video-service.audio.added.v1", event.EventPayload{ObjectType: videos.AudioNodeType, ObjectID: 97})
	if failed := w.drain(); len(failed) != 0 {
		t.Fatal(failed)
	}

	out := writtenPost(t, w)
	for _, want := range []string{
		`"$type":"app.bsky.embed.video"`,
		`anahita.example/audio/97`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the album lacks %s:\n%s", want, out)
		}
	}
	if len(w.writer.videos) != 1 {
		t.Errorf("sent %d videos", len(w.writer.videos))
	}
}
