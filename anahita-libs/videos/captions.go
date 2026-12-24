package videos

import (
	"encoding/json"
	"fmt"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// Captions and subtitles of a video (roadmap row 231 of anahita-web): its
// words, as WebVTT files kept beside its sizes, shown by the browser's own
// controls. Made elsewhere, in a video editor or a captioning tool, and
// either carried in the uploaded file or added as a file of their own:
// nothing here writes them. Captions and subtitles are not told apart.

// Caption is one track of a video's words, as it is kept.
type Caption struct {
	// Its language, BCP 47 ("en", "pt-BR"), or empty when nobody said.
	Lang string `json:"lang,omitempty"`
	// What the file named it, when it did ("English SDH").
	Label string `json:"label,omitempty"`
	Key   string `json:"key"`
	Bytes int64  `json:"bytes"`
}

const (
	MimeCaptions = "text/vtt"

	// CaptionsMax is how many tracks a video may have: Bluesky's limit, in
	// every case.
	CaptionsMax = 20
	// CaptionMaxBytes is the largest track kept, where a post goes to no
	// network that takes less: an hour of dialogue is about 100 KB.
	CaptionMaxBytes = 1 << 20
	// CaptionBlueskyMaxBytes is the largest Bluesky takes
	// (app.bsky.embed.video's captions). A post is held to the smallest
	// limit of the networks it goes to (the user, 2026-12-23).
	CaptionBlueskyMaxBytes = 20000
)

// CaptionsFile is the name a track is asked for by, under its post's
// files, counted from 1: "captions-2.vtt".
func CaptionsFile(n int) string {
	return fmt.Sprintf("captions-%d.vtt", n)
}

// CaptionsNumber reads CaptionsFile's number back, or false.
func CaptionsNumber(name string) (int, bool) {
	return numberIn(name, "captions-%d.vtt", CaptionsFile)
}

// CaptionsKey is where a track is kept, beside the video's sizes.
func CaptionsKey(folder string, n int) string {
	return folder + CaptionsFile(n)
}

// Number is the number of the file a track is kept in, captions-<n>.vtt,
// which its address is named for: a track changed after posting is a new
// file, at a new address. 0 for a key that is not one.
func (c Caption) Number() int {
	name := c.Key[strings.LastIndex(c.Key, "/")+1:]
	n, _ := CaptionsNumber(name)
	return n
}

// CaptionByFile is the track kept in the file an address names
// ("captions-3.vtt"), or false.
func CaptionByFile(captions []Caption, name string) (Caption, bool) {
	n, ok := CaptionsNumber(name)
	if !ok {
		return Caption{}, false
	}
	for _, each := range captions {
		if each.Number() == n {
			return each, true
		}
	}
	return Caption{}, false
}

// CaptionsPath is the address a track is asked for at.
func CaptionsPath(nodeID int64, n int) string {
	return fmt.Sprintf("%s%d/files/%s", FilesPath, nodeID, CaptionsFile(n))
}

// CaptionLang is a language as a video file or a person gave it, made
// BCP 47: a file's three letters ("eng", "fre") become the two a browser
// knows ("en", "fr"). Empty for none, "und", or what is no language.
func CaptionLang(given string) string {
	given = strings.TrimSpace(given)
	if given == "" || len(given) > 35 {
		return ""
	}
	tag, err := language.Parse(given)
	if err != nil || tag == language.Und {
		return ""
	}
	return tag.String()
}

// GivenCaption is a caption file its uploader added to a video while
// sending it, waiting in storage, as WebVTT, for the worker to keep it with
// the video. One a language: added again, the last is kept.
type GivenCaption struct {
	Lang  string `json:"lang"`
	Key   string `json:"key"`
	Bytes int64  `json:"bytes"`
}

// GivenCaptionKey is where a caption file added while uploading waits,
// beside the upload, for its language.
func GivenCaptionKey(folder, lang string) string {
	return folder + "captions-given-" + lang + ".vtt"
}

// GivenCaptions reads what an upload keeps of them: none for "" or what
// cannot be read.
func GivenCaptions(kept string) []GivenCaption {
	if kept == "" {
		return nil
	}
	var given []GivenCaption
	if err := json.Unmarshal([]byte(kept), &given); err != nil {
		return nil
	}
	return given
}

// WithGivenCaption is the list with one more, in place of any in the same
// language, and whether it was taken: no more than CaptionsMax.
func WithGivenCaption(given []GivenCaption, added GivenCaption) ([]GivenCaption, bool) {
	out := make([]GivenCaption, 0, len(given)+1)
	for _, each := range given {
		if each.Lang != added.Lang {
			out = append(out, each)
		}
	}
	if len(out) >= CaptionsMax {
		return given, false
	}
	return append(out, added), true
}

// KeptGivenCaptions is the list as an upload keeps it.
func KeptGivenCaptions(given []GivenCaption) string {
	if len(given) == 0 {
		return ""
	}
	raw, err := json.Marshal(given)
	if err != nil {
		return ""
	}
	return string(raw)
}

// WithCaption puts a track among a video's: in place of one in the same
// language, which it is stored over, or after them, numbered next. The
// number it is to be kept under, from 1, or 0 when there is no room.
func WithCaption(captions []Caption, lang string) int {
	if lang != "" {
		for i, each := range captions {
			if each.Lang == lang {
				return i + 1
			}
		}
	}
	if len(captions) >= CaptionsMax {
		return 0
	}
	return len(captions) + 1
}

// FolderOf is where a video's files are kept, from its sizes' keys: "" for
// none.
func FolderOf(video *Video) string {
	if video == nil || len(video.Renditions) == 0 {
		return ""
	}
	key := video.Renditions[0].Key
	at := strings.LastIndex(key, "/")
	if at < 0 {
		return ""
	}
	return key[:at+1]
}

// NewCaptionsKey is where a track added after posting is kept: the first
// captions-<n>.vtt of the folder no track has, so that none is written
// over while the one before it may still be read.
func NewCaptionsKey(folder string, captions []Caption) string {
	used := map[string]bool{}
	for _, each := range captions {
		used[each.Key] = true
	}
	for n := 1; ; n++ {
		if key := CaptionsKey(folder, n); !used[key] {
			return key
		}
	}
}

// CaptionName is a track's language by its English name, as PeerTube
// names one ("French", "Brazilian Portuguese"), or its tag when it has
// none.
func CaptionName(lang string) string {
	tag, err := language.Parse(lang)
	if err != nil {
		return lang
	}
	if name := display.English.Tags().Name(tag); name != "" {
		return name
	}
	return lang
}
