package videos

import (
	"fmt"
	"strings"

	"golang.org/x/text/language"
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
