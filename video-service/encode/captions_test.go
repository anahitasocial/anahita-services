package encode

import (
	"errors"
	"strings"
	"testing"
)

// The text tracks a file carries are listed, numbered among all its
// subtitle tracks as -map 0:s:N counts them; pictures are left out.
func TestProbeListsTextTracks(t *testing.T) {
	output := `{"streams":[
		{"codec_type":"video","codec_name":"h264","width":1280,"height":720},
		{"codec_type":"audio","codec_name":"aac"},
		{"codec_type":"subtitle","codec_name":"hdmv_pgs_subtitle","tags":{"language":"eng"}},
		{"codec_type":"subtitle","codec_name":"subrip","tags":{"language":"fre","title":"Français"}},
		{"codec_type":"subtitle","codec_name":"mov_text"}
	],"format":{"duration":"12"}}`
	info, err := ParseProbe([]byte(output), 600)
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Texts) != 2 {
		t.Fatalf("texts: %+v", info.Texts)
	}
	if got := info.Texts[0]; got.Index != 1 || got.Language != "fre" || got.Title != "Français" {
		t.Errorf("first: %+v", got)
	}
	if got := info.Texts[1]; got.Index != 2 || got.Language != "" {
		t.Errorf("second: %+v", got)
	}
}

const srt = "1\r\n00:00:01,000 --> 00:00:02,500\r\nHello there\r\n\r\n2\r\n0:00:03,000 --> 0:00:04,000\r\n<i>Thunder</i>\r\n"

func TestSRTIsMadeWebVTT(t *testing.T) {
	got, err := WebVTT(append([]byte{0xEF, 0xBB, 0xBF}, srt...))
	if err != nil {
		t.Fatal(err)
	}
	want := "WEBVTT\n\n1\n00:00:01.000 --> 00:00:02.500\nHello there\n\n2\n00:00:03.000 --> 00:00:04.000\n<i>Thunder</i>\n"
	if string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestWebVTTIsKeptAsItIs(t *testing.T) {
	vtt := "WEBVTT - made in an editor\n\n00:01.000 --> 00:02.000\nHi\n"
	got, err := WebVTT([]byte(vtt))
	if err != nil || string(got) != vtt {
		t.Errorf("got %q, %v", got, err)
	}
}

// An SRT file in Windows-1252, as many are, is read as such.
func TestSRTNotInUTF8(t *testing.T) {
	latin := []byte("1\n00:00:01,000 --> 00:00:02,000\nCaf\xe9\n")
	got, err := WebVTT(latin)
	if err != nil || !strings.Contains(string(got), "Café") {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestNotCaptions(t *testing.T) {
	for _, given := range []string{
		"",
		"hello, this is a letter",
		"WEBVTTX\n\n00:01.000 --> 00:02.000\nHi\n",
		"WEBVTT\n\nno cues here\n",
		"{\\rtf1 not a caption file}",
	} {
		if _, err := WebVTT([]byte(given)); !errors.Is(err, ErrNotCaptions) {
			t.Errorf("%q: %v", given, err)
		}
	}
}
