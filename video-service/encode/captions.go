package encode

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strconv"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// Captions and subtitles of a video (roadmap row 231 of anahita-web), kept
// as WebVTT, the one kind of text track a browser shows.

// TextTrack is a track of words a video file carries.
type TextTrack struct {
	// Its place among the file's subtitle tracks, pictures counted too,
	// as `-map 0:s:N` counts them.
	Index int
	// As the file names it: three letters ("eng"), or none.
	Language string
	Title    string
}

// textCodecs are the tracks made WebVTT: SRT, MP4's own, ASS and WebVTT.
// Subtitles that are pictures (PGS, DVD, DVB) cannot be, and captions
// inside the picture (CEA-608) are not tracks at all.
var textCodecs = map[string]bool{
	"subrip":   true,
	"mov_text": true,
	"ass":      true,
	"ssa":      true,
	"webvtt":   true,
	"text":     true,
}

// Captions makes one of a file's text tracks a WebVTT file. The WebVTT
// muxer takes one track at a time, so each is a pass of its own. ASS loses
// its styling, which a browser would not show.
func Captions(ctx context.Context, container, in, out string, index int) error {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}
	args = append(args, input(container, in)...)
	args = append(args,
		"-map", "0:s:"+strconv.Itoa(index),
		"-c:s", "webvtt",
		"-map_metadata", "-1",
		"-f", "webvtt", out,
	)
	_, err := run(ctx, "ffmpeg", args...)
	return err
}

// ErrNotCaptions is a file given as captions that is neither WebVTT nor SRT.
var ErrNotCaptions = errors.New("not a WebVTT or SRT file")

var (
	byteOrderMark = []byte{0xEF, 0xBB, 0xBF}
	// A cue's times, as SRT writes them (a comma before the thousandths)
	// or WebVTT does (a full stop, the hours optional).
	srtTimes = regexp.MustCompile(`(?m)^(\d{1,2}:\d{2}:\d{2})[,.](\d{3})\s*-->\s*(\d{1,2}:\d{2}:\d{2})[,.](\d{3})`)
	vttTimes = regexp.MustCompile(`(?m)^(?:\d+:)?\d{2}:\d{2}\.\d{3}\s+-->\s+(?:\d+:)?\d{2}:\d{2}\.\d{3}`)
)

// WebVTT is a caption file made elsewhere, as a person added it, made the
// WebVTT a browser shows: kept as it is when it is WebVTT already, and
// made so when it is SRT, which differs by its header and the comma in its
// times. A file not in UTF-8 is read as Windows-1252, which most SRT files
// that are not are in. ErrNotCaptions when it has no cue in either.
func WebVTT(given []byte) ([]byte, error) {
	text := bytes.TrimPrefix(given, byteOrderMark)
	if !utf8.Valid(text) {
		decoded, err := charmap.Windows1252.NewDecoder().Bytes(text)
		if err != nil {
			return nil, ErrNotCaptions
		}
		text = decoded
	}
	text = bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))
	text = bytes.ReplaceAll(text, []byte("\r"), []byte("\n"))

	if header := bytes.TrimLeft(text, " \t\n"); bytes.HasPrefix(header, []byte("WEBVTT")) {
		rest := header[len("WEBVTT"):]
		// "WEBVTT" alone on its line, or followed by a space or a tab.
		if len(rest) > 0 && rest[0] != '\n' && rest[0] != ' ' && rest[0] != '\t' {
			return nil, ErrNotCaptions
		}
		if !vttTimes.Match(header) {
			return nil, ErrNotCaptions
		}
		return header, nil
	}

	if !srtTimes.Match(text) {
		return nil, ErrNotCaptions
	}
	cues := srtTimes.ReplaceAllFunc(bytes.TrimLeft(text, " \t\n"), func(line []byte) []byte {
		at := srtTimes.FindSubmatch(line)
		return []byte(hours(at[1]) + "." + string(at[2]) + " --> " + hours(at[3]) + "." + string(at[4]))
	})
	return append([]byte("WEBVTT\n\n"), cues...), nil
}

// hours writes a time's hours in two digits at least, as WebVTT asks:
// "0:00:01" is "00:00:01".
func hours(time []byte) string {
	if len(time) == len("0:00:00") {
		return "0" + string(time)
	}
	return string(time)
}
