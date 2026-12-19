package encode

import (
	"errors"
	"math"
	"strings"
	"testing"
)

// The kinds of sound file taken are told by their first bytes; anything
// else is not a sound (roadmap row 137).
func TestASoundFileIsToldByItsFirstBytes(t *testing.T) {
	for want, head := range map[string][]byte{
		"wav":      []byte("RIFF\x00\x00\x00\x00WAVEfmt "),
		"flac":     []byte("fLaC\x00\x00\x00\x22"),
		"ogg":      []byte("OggS\x00\x02"),
		"mp3":      []byte("ID3\x04\x00\x00"),
		"aac":      {0xFF, 0xF1, 0x50, 0x80},
		"mov":      []byte("\x00\x00\x00\x20ftypM4A "),
		"matroska": {0x1A, 0x45, 0xDF, 0xA3, 0x01},
	} {
		if got := AudioContainer(head); got != want {
			t.Errorf("%s: %q", want, got)
		}
	}
	if got := AudioContainer([]byte{0xFF, 0xFB, 0x90}); got != "mp3" {
		t.Errorf("an MP3 frame: %q", got)
	}
	if got := AudioContainer([]byte("%PDF-1.7")); got != "" {
		t.Errorf("a PDF: %q", got)
	}
}

func TestASoundIsReadWithItsCover(t *testing.T) {
	info, err := ParseSoundProbe([]byte(`{"streams":[{"codec_type":"audio"},{"codec_type":"video","disposition":{"attached_pic":1}}],"format":{"duration":"183.4"}}`), 3600)
	if err != nil || !info.HasCover || info.Duration != 183.4 {
		t.Fatalf("%+v %v", info, err)
	}
	if _, err := ParseSoundProbe([]byte(`{"streams":[{"codec_type":"video"}],"format":{"duration":"5"}}`), 3600); !errors.Is(err, ErrNotASound) {
		t.Errorf("a video with no sound: %v", err)
	}
	if _, err := ParseSoundProbe([]byte(`{"streams":[{"codec_type":"audio"}],"format":{"duration":"4000"}}`), 3600); !errors.Is(err, ErrTooLong) {
		t.Errorf("too long: %v", err)
	}
}

// A waveform is the loudest moment of each share of the sound, the loudest
// of all at 255 (roadmap row 184 of anahita-web).
func TestPeaksAreTheLoudestOfEachShare(t *testing.T) {
	sample := func(values ...int16) []byte {
		out := []byte{}
		for _, v := range values {
			out = append(out, byte(uint16(v)), byte(uint16(v)>>8))
		}
		return out
	}

	got := PeaksOf(sample(100, -400, 0, 0, 200, 50, -800, 10), 4)
	want := []int{127, 0, 63, 255}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	if got := PeaksOf(sample(0, 0, 0), 3); got[0] != 0 || got[1] != 0 || got[2] != 0 {
		t.Errorf("silence: %v", got)
	}
	if got := PeaksOf(nil, 5); len(got) != 5 {
		t.Errorf("nothing: %v", got)
	}
	if got := PeaksOf(sample(1000), 0); got != nil {
		t.Errorf("no bars: %v", got)
	}
}

// A recording in an audio album is named by its file's title tag when its
// uploader gave it none (anahita-web row 205): `title` in an MP3, `TITLE`
// in a FLAC, none at all in many.
func TestParseSoundProbeTitle(t *testing.T) {
	cases := map[string]string{
		`{"streams":[{"codec_type":"audio"}],"format":{"duration":"60","tags":{"title":" Dawn chorus, Ceres "}}}`: "Dawn chorus, Ceres",
		`{"streams":[{"codec_type":"audio"}],"format":{"duration":"60","tags":{"TITLE":"Tycho Station"}}}`:        "Tycho Station",
		`{"streams":[{"codec_type":"audio"}],"format":{"duration":"60"}}`:                                         "",
	}
	for probe, want := range cases {
		info, err := ParseSoundProbe([]byte(probe), 3600)
		if err != nil {
			t.Fatalf("%s: %v", probe, err)
		}
		if info.Title != want {
			t.Errorf("%s: title %q, want %q", probe, info.Title, want)
		}
	}
}

// ffmpeg's report is read as it comes, a block at a time: the seconds
// made, in microseconds whichever key says them (anahita-web row 226).
func TestReadProgress(t *testing.T) {
	report := "frame=0\nout_time_us=1500000\nout_time_ms=2500000\nout_time=00:00:02.5\nout_time_us=N/A\nprogress=continue\n"
	var got []float64
	ReadProgress(strings.NewReader(report), func(seconds float64) { got = append(got, seconds) })
	if len(got) != 2 || got[0] != 1.5 || got[1] != 2.5 {
		t.Fatalf("got %v", got)
	}
}

// THE RULE THIS GUARDS (the user, 2026-12-19): sound is made for music, at
// 256 kbit/s, its range never pressed: one gain for the whole of it, toward
// -16 LUFS, down for a loud master, up for a quiet voice only as far as its
// peaks allow under -1.5 dB, and none at all for silence or a change too
// small to hear.
func TestGainFor(t *testing.T) {
	cases := []struct {
		name           string
		loudness, peak float64
		want           float64
	}{
		{"a loud master is brought down", -8, -0.1, -8},
		{"a quiet voice is brought up", -30, -20, 14},
		{"as far as its peaks allow", -30, -6, 4.5},
		{"near enough is left alone", -16.3, -3, 0},
		{"silence is left alone", math.Inf(-1), math.Inf(-1), 0},
	}
	for _, c := range cases {
		if got := GainFor(c.loudness, c.peak); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if SoundBitrate != "256k" {
		t.Errorf("made at %s", SoundBitrate)
	}
}

// A sound keeps its own sample rate up to 48 kHz.
func TestSoundRate(t *testing.T) {
	for rate, want := range map[int]int{44100: 44100, 48000: 48000, 22050: 22050, 96000: 48000, 0: 48000, 44000: 48000} {
		if got := SoundRate(rate); got != want {
			t.Errorf("%d: %d, want %d", rate, got, want)
		}
	}
}

// loudnorm's measurement is read from the end of what ffmpeg says.
func TestParseLoudness(t *testing.T) {
	output := "[Parsed_loudnorm_0 @ 0x1] \n{\n\t\"input_i\" : \"-23.45\",\n\t\"input_tp\" : \"-4.10\",\n\t\"input_lra\" : \"7.20\"\n}\n"
	loudness, peak, err := ParseLoudness(output)
	if err != nil || loudness != -23.45 || peak != -4.10 {
		t.Fatalf("%v %v %v", loudness, peak, err)
	}
	if _, _, err := ParseLoudness("nothing measured"); err == nil {
		t.Fatal("read loudness from nothing")
	}
	if l, _, err := ParseLoudness(`{"input_i" : "-inf", "input_tp" : "-inf"}`); err != nil || !math.IsInf(l, -1) {
		t.Fatalf("silence: %v %v", l, err)
	}
}
