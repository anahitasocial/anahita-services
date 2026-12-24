package videos

import (
	"testing"
)

// A track's language, as a video file gives it (three letters, the
// bibliographic codes too) or a person chooses it, is what a browser
// knows.
func TestCaptionLang(t *testing.T) {
	for given, want := range map[string]string{
		"eng":   "en",
		"fre":   "fr",
		"ger":   "de",
		"por":   "pt",
		"pt-BR": "pt-BR",
		"fr-CA": "fr-CA",
		" en ":  "en",
		"und":   "",
		"":      "",
		"xx":    "",
		"not a language at all, nor anything like one": "",
	} {
		if got := CaptionLang(given); got != want {
			t.Errorf("CaptionLang(%q) = %q, want %q", given, got, want)
		}
	}
}

func TestCaptionsFileNames(t *testing.T) {
	if got := CaptionsFile(2); got != "captions-2.vtt" {
		t.Errorf("CaptionsFile(2) = %q", got)
	}
	if n, ok := CaptionsNumber("captions-12.vtt"); !ok || n != 12 {
		t.Errorf("CaptionsNumber(captions-12.vtt) = %d, %v", n, ok)
	}
	for _, name := range []string{"captions-0.vtt", "captions-01.vtt", "captions-2.srt", "captions.vtt", "720.mp4"} {
		if _, ok := CaptionsNumber(name); ok {
			t.Errorf("CaptionsNumber(%q) took it", name)
		}
	}
	if got := CaptionsPath(7, 3); got != "/videos/7/files/captions-3.vtt" {
		t.Errorf("CaptionsPath = %q", got)
	}
}

// A video's tracks are among its files, for removing them with it, and
// kept in its meta.
func TestCaptionsInAVideo(t *testing.T) {
	video := &Video{
		Renditions: []Rendition{{Height: 720, Key: "f/720.mp4"}},
		Poster:     "f/poster.jpg",
		Captions:   []Caption{{Lang: "en", Key: "f/captions-1.vtt", Bytes: 900}},
	}
	keys := video.Keys()
	if len(keys) != 3 || keys[2] != "f/captions-1.vtt" {
		t.Errorf("keys: %v", keys)
	}
	meta, err := IntoMeta(nil, video)
	if err != nil {
		t.Fatal(err)
	}
	back := FromMeta(meta)
	if back == nil || len(back.Captions) != 1 || back.Captions[0].Lang != "en" || back.Captions[0].Bytes != 900 {
		t.Errorf("back: %+v", back)
	}
}
