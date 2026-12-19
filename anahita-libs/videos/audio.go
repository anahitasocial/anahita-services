package videos

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Audio posts (roadmap row 137, docs/plans/audio-and-video.md): a sound as
// a post of its own kind, made and kept by video-service, which has the
// worker and ffmpeg. Uploaded as a video is, and made by the worker into
// one file, AAC in an M4A, with the picture the file carried (an album's
// cover) as its cover when it had one.

const (
	// AudioNodeType is an audio post.
	AudioNodeType = "node.medium.video-service.audio.v1"

	MimeAudio = "audio/mp4"

	// The names of an audio post's files, under its folder.
	AudioFile = "audio.m4a"
	CoverFile = "cover.jpg"
	// The sound as a video, for Bluesky, which takes no sound (roadmap row
	// 188 of anahita-web): one still picture, square, for its whole
	// length.
	StillFile = "audio.mp4"

	// The kinds of upload: what the worker makes of it.
	KindVideo = "video"
	KindAudio = "audio"
)

// IsOurs says whether a post is one of video-service's: a video post or an
// audio post, whose routes, files and settings are the same.
func IsOurs(nodeType string) bool {
	return nodeType == NodeType || nodeType == AudioNodeType
}

// Audio is what an audio post has: its one file, how long it plays, and
// its cover, when it has one.
type Audio struct {
	// Seconds.
	Duration float64 `json:"duration"`
	Key      string  `json:"key"`
	Bytes    int64   `json:"bytes"`
	Cover    string  `json:"cover,omitempty"`
	// Its waveform: 100 bars from 0 to 255, measured when it was made
	// (roadmap row 184 of anahita-web). None for what was made before.
	Peaks []int `json:"peaks,omitempty"`
	// The sound as a video, for Bluesky (roadmap row 188 of anahita-web):
	// its picture, the cover or its author's profile photo, still and
	// square, StillSize on a side. None for a sound longer than Bluesky
	// takes, one with no picture, or one made before.
	Still      string `json:"still,omitempty"`
	StillBytes int64  `json:"still_bytes,omitempty"`
	// Its name, in an audio album (anahita-web row 205): the first
	// recording's. And an album's recordings, every one, the first among
	// them, in order; none for a sound alone.
	Name  string      `json:"name,omitempty"`
	Album []Recording `json:"album,omitempty"`
	// The picture its own file carried, kept for a recording of an audio
	// album (anahita-web row 226): its Cover, or, where a cover was chosen
	// for the album, beside it. "" for none.
	Art string `json:"art,omitempty"`
}

// Recording is one recording of an audio album: its name, how long it
// plays, its file and its waveform. Its cover is the album's.
type Recording struct {
	Name     string  `json:"name"`
	Duration float64 `json:"duration"`
	Key      string  `json:"key"`
	Bytes    int64   `json:"bytes"`
	Peaks    []int   `json:"peaks,omitempty"`
	// The picture its file carried, shown beside its name and behind the
	// play button while it plays (anahita-web row 226); "" for none.
	Cover string `json:"cover,omitempty"`
}

// AlbumMax is the most recordings an audio album may hold: AUDIO_MAX_FILES,
// twenty unless the installation says fewer.
const (
	EnvAudioMaxFiles     = "AUDIO_MAX_FILES"
	AudioMaxFilesCeiling = 20
)

func AlbumMax() int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(EnvAudioMaxFiles)))
	if err != nil || value < 1 || value > AudioMaxFilesCeiling {
		return AudioMaxFilesCeiling
	}
	return value
}

// RecordingFile is the name an album's recording is asked for by, under
// its post's files, counted from 1: "audio-3.m4a". The first is also
// AudioFile.
func RecordingFile(n int) string {
	return fmt.Sprintf("audio-%d.m4a", n)
}

// RecordingNumber reads RecordingFile's number back, or false.
func RecordingNumber(name string) (int, bool) {
	return numberIn(name, "audio-%d.m4a", RecordingFile)
}

// RecordingCoverFile is the name a recording's picture is asked for by,
// counted from 1: "cover-3.jpg" (anahita-web row 226).
func RecordingCoverFile(n int) string {
	return fmt.Sprintf("cover-%d.jpg", n)
}

// RecordingCoverNumber reads RecordingCoverFile's number back, or false.
func RecordingCoverNumber(name string) (int, bool) {
	return numberIn(name, "cover-%d.jpg", RecordingCoverFile)
}

func numberIn(name, pattern string, back func(int) string) (int, bool) {
	var n int
	if _, err := fmt.Sscanf(name, pattern, &n); err != nil || n < 1 || back(n) != name {
		return 0, false
	}
	return n, true
}

// StillSize is the side of a sound's video, in pixels, and
// StillSecondsMax the longest sound made one: the longest video Bluesky
// takes, ten minutes since August 2026.
const (
	StillSize       = 720
	StillSecondsMax = 600
)

const audioKey = "audio"

// AudioFromMeta reads an audio post's sound out of its meta, or nil.
func AudioFromMeta(meta []byte) *Audio {
	raw := field(meta, audioKey)
	if raw == nil {
		return nil
	}
	audio := &Audio{}
	if err := json.Unmarshal(raw, audio); err != nil || audio.Key == "" {
		return nil
	}
	return audio
}

// AudioIntoMeta puts a sound into a post's meta, beside whatever else is
// there.
func AudioIntoMeta(meta []byte, audio *Audio) ([]byte, error) {
	raw, err := json.Marshal(audio)
	if err != nil {
		return nil, err
	}
	return withField(meta, audioKey, raw), nil
}

// Keys is every file an audio post has, for removing them.
func (a *Audio) Keys() []string {
	if a == nil {
		return nil
	}
	keys := []string{a.Key}
	if a.Cover != "" {
		keys = append(keys, a.Cover)
	}
	if a.Still != "" {
		keys = append(keys, a.Still)
	}
	if a.Art != "" && a.Art != a.Cover {
		keys = append(keys, a.Art)
	}
	for _, recording := range a.Album {
		if recording.Key != a.Key {
			keys = append(keys, recording.Key)
		}
		if recording.Cover != "" && recording.Cover != a.Cover && recording.Cover != a.Art {
			keys = append(keys, recording.Cover)
		}
	}
	return keys
}

// AudioKey and CoverKey are where an audio post's files are kept.
func AudioKey(folder string) string { return folder + AudioFile }
func CoverKey(folder string) string { return folder + CoverFile }
func StillKey(folder string) string { return folder + StillFile }

// ArtFile is where the picture a recording's file carried is kept when a
// cover was chosen for its album (anahita-web row 226).
const ArtFile = "art.jpg"

func ArtKey(folder string) string { return folder + ArtFile }

// GivenCoverFile is the picture its author chose for an audio post while
// uploading it (roadmap row 184 of anahita-web), kept beside the upload as
// it was sent until the worker makes the post's cover of it.
const GivenCoverFile = "cover-given"

func GivenCoverKey(folder string) string { return folder + GivenCoverFile }

// GivenCoverMax is the most a cover chosen while uploading may be.
const GivenCoverMax = 15 << 20

// PictureFile is the square picture of an audio post, asked for by name
// under its files: its cover, the file's picture or its author's profile
// photo. Sent to the fediverse, whose players show a square, where the
// wide listening card would be cut to its middle.
const PictureFile = "picture.jpg"

// FilesOf is every file a post of video-service's keeps, whichever kind it
// is: for the sweep that keeps what is named, and for removing a post.
func FilesOf(meta []byte) []string {
	return append(FromMeta(meta).Keys(), AudioFromMeta(meta).Keys()...)
}

// RenameAlbum gives an audio album's recordings new names, in order, one
// for each, none empty: the recordings themselves stay as they are, final
// once posted (anahita-web row 205). False, and the meta as it was, when
// the post is no album or the names do not fit it.
func RenameAlbum(meta []byte, names []string) ([]byte, bool) {
	audio := AudioFromMeta(meta)
	if audio == nil || len(audio.Album) < 2 || len(names) != len(audio.Album) {
		return meta, false
	}
	for i, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			return meta, false
		}
		audio.Album[i].Name = name
	}
	audio.Name = audio.Album[0].Name
	renamed, err := AudioIntoMeta(meta, audio)
	if err != nil {
		return meta, false
	}
	return renamed, true
}
