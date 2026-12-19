package encode

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// Sounds, for audio posts (roadmap row 137, docs/plans/audio-and-video.md):
// read as the kinds a browser records or a person has on their computer,
// and made into one file, AAC at 128 kbit/s in an M4A, with the picture a
// file carries (an album's cover) taken out as the post's cover.

// ErrNotASound is a file that has no sound to make an audio post of.
var ErrNotASound = errors.New("the file has no sound")

// AudioContainer says which kind of sound file a file is, from its first
// bytes, in ffmpeg's own names; "" for none it takes. M4A and WebM sound
// are the containers videos come in.
func AudioContainer(head []byte) string {
	switch {
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WAVE":
		return "wav"
	case len(head) >= 4 && string(head[:4]) == "fLaC":
		return "flac"
	case len(head) >= 4 && string(head[:4]) == "OggS":
		return "ogg"
	case len(head) >= 3 && string(head[:3]) == "ID3":
		return "mp3"
	// An MPEG audio frame's sync: eleven bits set. Layer III is MP3; the
	// layer bits zero, ADTS, is a bare AAC stream.
	case len(head) >= 2 && head[0] == 0xFF && head[1]&0xE0 == 0xE0:
		if head[1]&0x06 == 0 {
			return "aac"
		}
		return "mp3"
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		return "mov"
	case len(head) >= 4 && bytes.Equal(head[:4], []byte{0x1A, 0x45, 0xDF, 0xA3}):
		return "matroska"
	}
	return ""
}

// AudioContainerOf reads the first bytes of a file and says what it is.
func AudioContainerOf(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	head := make([]byte, 16)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", err
	}
	container := AudioContainer(head[:n])
	if container == "" {
		return "", ErrNotASound
	}
	return container, nil
}

// SoundInfo is what is known of a sound file once read.
type SoundInfo struct {
	Duration float64
	// It carries a picture: an album's cover.
	HasCover bool
	// The title its own tags give it, "" for none: a recording's name in
	// an audio album when its uploader gave none (anahita-web row 205).
	Title string
}

type probedSound struct {
	Streams []struct {
		CodecType   string `json:"codec_type"`
		Disposition struct {
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
	} `json:"streams"`
	Format struct {
		Duration string            `json:"duration"`
		Tags     map[string]string `json:"tags"`
	} `json:"format"`
}

// titleTagMax is the longest title kept from a file's tags.
const titleTagMax = 255

// titleOf is the title a file's tags give, whatever case the tag is named
// in (`title` in MP3s, `TITLE` in FLAC and Ogg), cut to titleTagMax.
func titleOf(tags map[string]string) string {
	for name, value := range tags {
		if strings.EqualFold(name, "title") {
			title := strings.TrimSpace(value)
			if runes := []rune(title); len(runes) > titleTagMax {
				title = string(runes[:titleTagMax])
			}
			return title
		}
	}
	return ""
}

// ParseSoundProbe reads what ffprobe said of a sound file: it has to have
// a sound, and be no longer than `maxSeconds`.
func ParseSoundProbe(output []byte, maxSeconds int) (*SoundInfo, error) {
	var p probedSound
	if err := json.Unmarshal(output, &p); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotASound, err)
	}
	info := &SoundInfo{}
	sound := false
	for _, stream := range p.Streams {
		switch {
		case stream.CodecType == "audio":
			sound = true
		case stream.CodecType == "video" && stream.Disposition.AttachedPic == 1:
			info.HasCover = true
		}
	}
	if !sound {
		return nil, ErrNotASound
	}
	duration, ok := seconds(p.Format.Duration)
	if !ok {
		return nil, ErrNotASound
	}
	info.Duration = duration
	info.Title = titleOf(p.Format.Tags)
	if maxSeconds > 0 && duration > float64(maxSeconds)+1 {
		return nil, ErrTooLong
	}
	return info, nil
}

// ProbeSound reads a sound file.
func ProbeSound(ctx context.Context, path string, maxSeconds int) (*SoundInfo, string, error) {
	container, err := AudioContainerOf(path)
	if err != nil {
		return nil, "", err
	}
	args := append([]string{"-v", "error", "-print_format", "json", "-show_format", "-show_streams"},
		input(container, path)[:4]...)
	args = append(args, path)
	out, err := run(ctx, "ffprobe", args...)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrNotASound, err)
	}
	info, err := ParseSoundProbe(out, maxSeconds)
	return info, container, err
}

// EncodeSound makes the one file an audio post keeps: its first sound, as
// AAC at 256 kbit/s in an M4A, at its own sample rate up to 48 kHz, made to
// start playing before it has all arrived, and nothing else of the file.
// High enough for music (the user, 2026-12-19: "I can't think of any
// scenarios that less quality would be useful").
//
// Its loudness is measured first and brought toward the loudness podcasts
// are made at, -16 LUFS, by one gain for the whole of it, never so much
// that its peaks pass -1.5 dB: a quiet voice note is heard as easily as any
// other sound, and music keeps its quiet and its loud passages as they
// were mastered. Nothing presses its range: the one-pass levelling it had
// until then did, which a voice can take and music cannot.
//
// It is written by ffmpeg's ipod muxer, which labels the file an M4A
// (`ftyp M4A `). The mp4 muxer labelled it `isom`, a video's label, and
// Mastodon, which reads what a file is from its first bytes, took it for a
// video with no picture and showed it as a file of no known kind (roadmap
// row 184 of anahita-web).
func EncodeSound(ctx context.Context, container, in, out string, maxSeconds int) error {
	// Measured: a sound that cannot be is made as it is.
	gain := 0.0
	if loudness, peak, err := measureLoudness(ctx, container, in); err == nil {
		gain = GainFor(loudness, peak)
	}
	rate := SoundRate(probeRate(ctx, container, in))

	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}
	args = append(args, input(container, in)...)
	args = append(args, "-map", "0:a:0", "-vn")
	if gain != 0 {
		args = append(args, "-af", fmt.Sprintf("volume=%.2fdB", gain))
	}
	args = append(args,
		"-c:a", "aac", "-b:a", SoundBitrate, "-ac", "2", "-ar", strconv.Itoa(rate),
		"-map_metadata", "-1", "-map_chapters", "-1", "-sn", "-dn",
		"-movflags", "+faststart",
	)
	if maxSeconds > 0 {
		args = append(args, "-t", strconv.Itoa(maxSeconds+1))
	}
	args = append(args, "-f", "ipod", out)
	return ffmpeg(ctx, args...)
}

// SoundBitrate is what every sound is made at.
const SoundBitrate = "256k"

// The loudness a sound is brought toward, and the highest its peaks may
// reach; a change smaller than gainLeft is not made.
const (
	loudnessTarget = -16.0
	peakCeiling    = -1.5
	gainLeft       = 0.5
)

// GainFor is the gain, in dB, that brings a sound measured at `loudness`
// LUFS, its loudest peak at `peak` dBTP, toward loudnessTarget without its
// peaks passing peakCeiling: down for a loud one, up for a quiet one only
// as far as its peaks allow. 0 for silence, or for a change too small to
// hear.
func GainFor(loudness, peak float64) float64 {
	if math.IsInf(loudness, 0) || math.IsNaN(loudness) || loudness < -70 {
		return 0
	}
	gain := loudnessTarget - loudness
	if !math.IsInf(peak, 0) && !math.IsNaN(peak) && gain > peakCeiling-peak {
		gain = peakCeiling - peak
	}
	if math.Abs(gain) < gainLeft {
		return 0
	}
	return math.Round(gain*100) / 100
}

// SoundRate is the sample rate a sound is made at: its own, which AAC
// takes, up to 48 kHz; 48 kHz for one higher or not known.
func SoundRate(rate int) int {
	switch rate {
	case 8000, 11025, 12000, 16000, 22050, 24000, 32000, 44100, 48000:
		return rate
	}
	return 48000
}

// measureLoudness reads a sound's integrated loudness (LUFS) and its true
// peak (dBTP) with ffmpeg's loudnorm, which says them on its error output
// when asked for JSON.
func measureLoudness(ctx context.Context, container, in string) (float64, float64, error) {
	args := []string{"-nostdin", "-hide_banner", "-y"}
	args = append(args, input(container, in)...)
	args = append(args, "-map", "0:a:0", "-vn",
		"-af", fmt.Sprintf("loudnorm=I=%.0f:TP=%.1f:LRA=11:print_format=json", loudnessTarget, peakCeiling),
		"-f", "null", "-")
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	if err := cmd.Run(); err != nil {
		return 0, 0, err
	}
	return ParseLoudness(stderr.String())
}

// ParseLoudness reads loudnorm's JSON from the end of ffmpeg's output.
func ParseLoudness(output string) (float64, float64, error) {
	start := strings.LastIndex(output, "{")
	end := strings.LastIndex(output, "}")
	if start < 0 || end < start {
		return 0, 0, fmt.Errorf("no loudness in what ffmpeg said")
	}
	var measured struct {
		Loudness string `json:"input_i"`
		Peak     string `json:"input_tp"`
	}
	if err := json.Unmarshal([]byte(output[start:end+1]), &measured); err != nil {
		return 0, 0, err
	}
	loudness, err := strconv.ParseFloat(strings.TrimSpace(measured.Loudness), 64)
	if err != nil {
		return 0, 0, err
	}
	peak, err := strconv.ParseFloat(strings.TrimSpace(measured.Peak), 64)
	if err != nil {
		return 0, 0, err
	}
	return loudness, peak, nil
}

// probeRate is a sound's sample rate, 0 when it cannot be read.
func probeRate(ctx context.Context, container, path string) int {
	args := append([]string{"-v", "error", "-select_streams", "a:0",
		"-show_entries", "stream=sample_rate", "-of", "default=noprint_wrappers=1:nokey=1"},
		input(container, path)[:4]...)
	args = append(args, path)
	out, err := run(ctx, "ffprobe", args...)
	if err != nil {
		return 0
	}
	rate, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return rate
}

// PeakBars is how many bars an audio post's waveform has (roadmap row 184
// of anahita-web).
const PeakBars = 100

// peakRate is how many samples a second the waveform is measured from:
// plenty for 100 bars, and little to hold for the longest sound allowed.
const peakRate = 2000

// Peaks measures a sound for its waveform: `bars` numbers from 0 to 255,
// each the loudest moment of its share of the sound, the loudest of all at
// 255. Read from the file the post keeps, mixed to one channel.
func Peaks(ctx context.Context, path string, bars int) ([]int, error) {
	out, err := run(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error",
		"-i", path, "-vn", "-ac", "1", "-ar", strconv.Itoa(peakRate),
		"-f", "s16le", "-acodec", "pcm_s16le", "-")
	if err != nil {
		return nil, err
	}
	return PeaksOf(out, bars), nil
}

// PeaksOf is Peaks over samples already read: signed 16-bit, little-endian,
// one channel. Silence, or nothing, is bars of 0.
func PeaksOf(samples []byte, bars int) []int {
	if bars <= 0 {
		return nil
	}
	peaks := make([]int, bars)
	count := len(samples) / 2
	if count == 0 {
		return peaks
	}
	loudest := 0
	raw := make([]int, bars)
	for i := 0; i < count; i++ {
		v := int(int16(uint16(samples[2*i]) | uint16(samples[2*i+1])<<8))
		if v < 0 {
			v = -v
		}
		bar := i * bars / count
		if v > raw[bar] {
			raw[bar] = v
		}
		if v > loudest {
			loudest = v
		}
	}
	if loudest == 0 {
		return peaks
	}
	for i, v := range raw {
		peaks[i] = v * 255 / loudest
	}
	return peaks
}

// Cover takes out the picture a sound file carries, as a JPEG no wider
// than a poster is.
func Cover(ctx context.Context, container, in, out string) error {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}
	args = append(args, input(container, in)...)
	args = append(args,
		"-map", "0:v:0",
		"-frames:v", "1",
		"-vf", "scale='min(1280,iw)':-2",
		"-c:v", "mjpeg",
		"-map_metadata", "-1",
		"-f", "image2", out,
	)
	_, err := run(ctx, "ffmpeg", args...)
	return err
}
