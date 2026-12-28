// Package voice makes a voice note (anahita-web roadmap row 256;
// plans/done/voice-notes.md): what a browser records, WebM with Opus or MP4
// with AAC, or a sound another server sends, made into the one file
// message-service keeps, AAC in an M4A, mono, at 32 kbit/s, labelled an
// M4A in its first bytes as an audio post is (video-service/encode), so
// that Mastodon takes it for a sound; with its length and its waveform.
// ffmpeg does the work, in message-service's own image, so that the
// recording is never in the clear outside the service that seals it.
package voice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"anahita-libs/videos"
)

var (
	// ErrNotASound is a file with no sound to make a voice note of.
	ErrNotASound = errors.New("the file has no sound")
	// ErrTooLong is a sound longer than a voice note may be.
	ErrTooLong = errors.New("the sound is too long")
)

// Bitrate is what every voice note is made at: a conversation's quality,
// not music's (2026-12-27), and small, 1.2 MB for five minutes.
const Bitrate = "32k"

// Rate is the sample rate it is made at: Signal's, the usual rate for
// sound, which every player and server takes as a matter of course. Tried
// against 24 kHz on 2026-12-27: at 32 kbit/s a voice sounds the same at
// either, so the common one.
const Rate = "44100"

// peakRate is how many samples a second the waveform is measured from.
const peakRate = 2000

// working is the longest ffmpeg is given for one voice note.
const working = 90 * time.Second

// Worker is the user ffmpeg runs as when message-service runs as root, as
// in its image: nobody in particular, who can read neither the service's
// keys in its environment nor anything else of it
// (dockerfiles/message-service.dockerfile).
const Worker = 10001

// Made is a voice note made, in the clear, before it is sealed.
type Made struct {
	M4A        []byte
	DurationMS int
	Peaks      []int
}

// Make makes a voice note of a recording: refused with ErrNotASound when
// it has no sound ffmpeg reads, and ErrTooLong past maxSeconds and a
// second. Its length is read from what was made, for a browser's WebM
// says none.
func Make(ctx context.Context, content []byte, maxSeconds, bars int) (*Made, error) {
	container := videos.AudioContainer(content[:min(len(content), 16)])
	if container == "" {
		return nil, ErrNotASound
	}
	ctx, cancel := context.WithTimeout(ctx, working)
	defer cancel()

	dir, err := os.MkdirTemp("", "voice-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "in")
	out := filepath.Join(dir, "voice.m4a")
	if err := os.WriteFile(in, content, 0o600); err != nil {
		return nil, err
	}
	if os.Geteuid() == 0 {
		for _, path := range []string{dir, in} {
			if err := os.Chown(path, Worker, Worker); err != nil {
				return nil, err
			}
		}
	}

	// Its loudness brought toward a voice's, in one pass; cut a little past
	// the longest, so that one too long is known by its length.
	_, err = run(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-protocol_whitelist", "file", "-f", container, "-i", in,
		"-map", "0:a:0", "-vn",
		"-af", "loudnorm=I=-16:TP=-1.5:LRA=11",
		"-c:a", "aac", "-b:a", Bitrate, "-ac", "1", "-ar", Rate,
		"-map_metadata", "-1", "-map_chapters", "-1", "-sn", "-dn",
		"-movflags", "+faststart",
		"-t", strconv.Itoa(maxSeconds+2),
		"-f", "ipod", out)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotASound, err)
	}

	probed, err := run(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file",
		"-show_entries", "format=duration", "-of", "csv=p=0", out)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotASound, err)
	}
	seconds, err := ParseDuration(probed)
	if err != nil {
		return nil, err
	}
	if seconds > float64(maxSeconds)+1 {
		return nil, ErrTooLong
	}

	samples, err := run(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error",
		"-protocol_whitelist", "file", "-i", out, "-vn", "-ac", "1", "-ar", strconv.Itoa(peakRate),
		"-f", "s16le", "-acodec", "pcm_s16le", "-")
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotASound, err)
	}
	m4a, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	return &Made{M4A: m4a, DurationMS: int(seconds * 1000), Peaks: videos.PeaksOf(samples, bars)}, nil
}

// ParseDuration reads ffprobe's length of a file, in seconds: a sound of
// none, or of nothing, is not a voice note.
func ParseDuration(probed []byte) (float64, error) {
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(probed)), 64)
	if err != nil || seconds <= 0 {
		return 0, ErrNotASound
	}
	return seconds, nil
}

func run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// Nothing of this process's own is handed on: no keys or credentials in
	// the environment of a program reading a stranger's file.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	if os.Geteuid() == 0 {
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: Worker, Gid: Worker}}
	}
	out, err := cmd.Output()
	if err != nil {
		tail := stderr.String()
		if len(tail) > 600 {
			tail = tail[len(tail)-600:]
		}
		return nil, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(tail))
	}
	return out, nil
}
