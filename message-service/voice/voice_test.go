package voice

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A file that is no sound is refused before ffmpeg is asked.
func TestMakeRefusesWhatIsNoSound(t *testing.T) {
	for _, content := range [][]byte{nil, []byte("hello"), []byte("\x89PNG\r\n\x1a\n0000000000")} {
		if _, err := Make(context.Background(), content, 300, 48); !errors.Is(err, ErrNotASound) {
			t.Errorf("%q: %v", content, err)
		}
	}
}

func TestParseDuration(t *testing.T) {
	if s, err := ParseDuration([]byte("12.480000\n")); err != nil || s != 12.48 {
		t.Fatalf("%v %v", s, err)
	}
	for _, probed := range []string{"", "N/A", "0", "-1"} {
		if _, err := ParseDuration([]byte(probed)); !errors.Is(err, ErrNotASound) {
			t.Errorf("%q: %v", probed, err)
		}
	}
}

// With the real ffmpeg, which is in message-service's image and nowhere
// else needed:
//
//	GOOS=linux go test -c -o voice.test ./voice
//	docker run --rm -v "$PWD/voice.test:/voice.test:ro" --entrypoint /voice.test \
//	  anahita-services-message-service -test.run Ffmpeg -test.v
func TestFfmpegMakesAVoiceNote(t *testing.T) {
	for _, program := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Skipf("%s is not installed", program)
		}
	}
	for _, c := range []struct {
		name, format, codec string
		seconds             string
		err                 error
	}{
		{"webm", "webm", "libopus", "3", nil},
		{"m4a", "ipod", "aac", "3", nil},
		{"too long", "webm", "libopus", "8", ErrTooLong},
	} {
		// Written to a file, for an M4A cannot be written to a pipe.
		path := filepath.Join(t.TempDir(), "recorded")
		if err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error",
			"-f", "lavfi", "-i", "sine=frequency=440:duration="+c.seconds,
			"-c:a", c.codec, "-f", c.format, path).Run(); err != nil {
			t.Fatalf("%s: making the recording: %v", c.name, err)
		}
		recorded, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		made, err := Make(context.Background(), recorded, 5, 48)
		if !errors.Is(err, c.err) {
			t.Fatalf("%s: %v", c.name, err)
		}
		if c.err != nil {
			continue
		}
		if string(made.M4A[4:12]) != "ftypM4A " {
			t.Errorf("%s: labelled %q", c.name, made.M4A[4:12])
		}
		if made.DurationMS < 2900 || made.DurationMS > 3200 || len(made.Peaks) != 48 {
			t.Errorf("%s: %d ms, %d peaks", c.name, made.DurationMS, len(made.Peaks))
		}
	}
}
