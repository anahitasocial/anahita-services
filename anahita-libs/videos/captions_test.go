package videos

import (
	"fmt"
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

// A caption file added again in a language replaces the one before; no
// more than 20 are taken; and the list is kept and read back as it was.
func TestGivenCaptionsAreOneALanguage(t *testing.T) {
	given, ok := WithGivenCaption(nil, GivenCaption{Lang: "en", Key: "a", Bytes: 1})
	if !ok {
		t.Fatal("the first refused")
	}
	given, _ = WithGivenCaption(given, GivenCaption{Lang: "fr", Key: "b", Bytes: 2})
	given, _ = WithGivenCaption(given, GivenCaption{Lang: "en", Key: "c", Bytes: 3})
	if len(given) != 2 || given[0].Lang != "fr" || given[1].Key != "c" {
		t.Fatalf("%+v", given)
	}
	back := GivenCaptions(KeptGivenCaptions(given))
	if len(back) != 2 || back[1] != given[1] {
		t.Fatalf("read back: %+v", back)
	}
	if GivenCaptions("") != nil || GivenCaptions("{") != nil || KeptGivenCaptions(nil) != "" {
		t.Fatal("none is none")
	}

	full := []GivenCaption{}
	for i := 0; i < CaptionsMax; i++ {
		full = append(full, GivenCaption{Lang: fmt.Sprintf("x%d", i)})
	}
	if _, ok := WithGivenCaption(full, GivenCaption{Lang: "de"}); ok {
		t.Fatal("a 21st taken")
	}
	if replaced, ok := WithGivenCaption(full, GivenCaption{Lang: "x3", Key: "new"}); !ok || replaced[CaptionsMax-1].Key != "new" {
		t.Fatal("one in a language there not replaced when full")
	}
}

// A track added in a language the video has already takes its number; any
// other comes after, while there is room.
func TestAnAddedTrackTakesTheNumberOfItsLanguage(t *testing.T) {
	captions := []Caption{{Lang: "en"}, {}, {Lang: "fr"}}
	for lang, want := range map[string]int{"fr": 3, "en": 1, "de": 4, "": 4} {
		if got := WithCaption(captions, lang); got != want {
			t.Errorf("%q: %d, want %d", lang, got, want)
		}
	}
	full := make([]Caption, CaptionsMax)
	if WithCaption(full, "de") != 0 {
		t.Fatal("room found in a full list")
	}
}

// A track added after posting goes in a file of its own, never over one a
// track has; the folder is the sizes'.
func TestATrackAddedLaterHasAFileOfItsOwn(t *testing.T) {
	video := &Video{Renditions: []Rendition{{Key: "assets/v/9/u/720.mp4"}}}
	folder := FolderOf(video)
	if folder != "assets/v/9/u/" {
		t.Fatalf("folder %q", folder)
	}
	captions := []Caption{{Key: folder + "captions-1.vtt"}, {Key: folder + "captions-3.vtt"}}
	if got := NewCaptionsKey(folder, captions); got != folder+"captions-2.vtt" {
		t.Fatalf("%q", got)
	}
	if got := NewCaptionsKey(folder, nil); got != folder+"captions-1.vtt" {
		t.Fatalf("%q", got)
	}
	if FolderOf(nil) != "" || FolderOf(&Video{}) != "" {
		t.Fatal("a folder for nothing")
	}
}

// A track's address names its file, and finds it again.
func TestATrackIsFoundByItsFile(t *testing.T) {
	captions := []Caption{{Lang: "fr", Key: "f/captions-2.vtt"}, {Lang: "de", Key: "f/captions-1.vtt"}}
	if captions[0].Number() != 2 || (Caption{Key: "f/poster.jpg"}).Number() != 0 {
		t.Fatal("numbers")
	}
	if got, ok := CaptionByFile(captions, "captions-1.vtt"); !ok || got.Lang != "de" {
		t.Fatalf("%+v %v", got, ok)
	}
	if _, ok := CaptionByFile(captions, "captions-3.vtt"); ok {
		t.Fatal("found what is not there")
	}
}

// A video from elsewhere offers only the tracks that may be fetched: each
// with a language, at an https address, made BCP 47, up to 20.
func TestOnlyUsableTracksFromElsewhere(t *testing.T) {
	e := &Elsewhere{Captions: []ElsewhereCaption{
		{Lang: "eng", Source: "https://pds.social.example/xrpc/com.atproto.sync.getBlob?cid=a"},
		{Lang: "", Source: "https://pds.social.example/b"},
		{Lang: "fr", Source: "http://pds.social.example/c"},
		{Lang: "de", Source: "https://user:pass@pds.social.example/d"},
	}}
	got := e.UsableCaptions()
	if len(got) != 1 || got[0].Lang != "en" {
		t.Fatalf("%+v", got)
	}
	var none *Elsewhere
	if none.UsableCaptions() != nil {
		t.Fatal("tracks of nothing")
	}
}

// A track's language is named in English, as PeerTube names one.
func TestCaptionName(t *testing.T) {
	for lang, want := range map[string]string{"fr": "French", "pt-BR": "Brazilian Portuguese", "en": "English"} {
		if got := CaptionName(lang); got != want {
			t.Errorf("%s: %q", lang, got)
		}
	}
}
