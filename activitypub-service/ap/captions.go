package ap

import (
	"encoding/json"
	"fmt"
	"strings"

	"anahita-libs/data/entities"
	"anahita-libs/videos"
)

// A video's captions or subtitles between servers (roadmap row 231 of
// anahita-web), as PeerTube sends them on its videos: `subtitleLanguage`,
// schema.org's, each track a language, its name, and the address of its
// WebVTT file, a Link of `text/vtt`. Mastodon, GoToSocial and Pixelfed
// neither send nor read them; Anahita servers carry them between them.

// SentCaption is one track, as it is sent.
type SentCaption struct {
	Identifier string `json:"identifier"`
	Name       string `json:"name"`
	URL        []Link `json:"url"`
}

// Link is the address of a file, and what it is.
type Link struct {
	Type      string `json:"type"`
	MediaType string `json:"mediaType"`
	Href      string `json:"href"`
}

// Captions is where other servers fetch one of a video post's tracks, by
// the file it is kept in.
func (a Addresses) Captions(uuid string, n int) string {
	return a.Site.API(fmt.Sprintf("/ap/notes/%s/captions/%d.vtt", uuid, n))
}

// WithCaptions gives the note the tracks of its video that have a
// language: one with none could not be named.
func (n *Note) WithCaptions(a Addresses, post *entities.AnahitaNode, video *videos.Video) *Note {
	if video == nil {
		return n
	}
	for _, caption := range video.Captions {
		number := caption.Number()
		if caption.Lang == "" || number == 0 {
			continue
		}
		n.SubtitleLanguage = append(n.SubtitleLanguage, SentCaption{
			Identifier: caption.Lang,
			Name:       videos.CaptionName(caption.Lang),
			URL:        []Link{{Type: "Link", MediaType: videos.MimeCaptions, Href: a.Captions(post.UUID, number)}},
		})
	}
	return n
}

// Captions is the tracks a post's video came with: each a language and
// the address of its WebVTT file, the Link of `text/vtt`, or a plain
// address, as older PeerTube sent it. Checked again before any is fetched
// (videos.Elsewhere.UsableCaptions).
func (n *ReceivedNote) Captions() []videos.ElsewhereCaption {
	if len(n.SubtitleLanguage) == 0 {
		return nil
	}
	var sent []struct {
		Identifier string          `json:"identifier"`
		URL        json.RawMessage `json:"url"`
	}
	if err := json.Unmarshal(n.SubtitleLanguage, &sent); err != nil {
		return nil
	}
	var tracks []videos.ElsewhereCaption
	for _, each := range sent {
		if len(tracks) >= videos.CaptionsMax {
			break
		}
		if address := vttAddress(each.URL); address != "" && each.Identifier != "" {
			tracks = append(tracks, videos.ElsewhereCaption{Lang: each.Identifier, Source: address})
		}
	}
	return tracks
}

// vttAddress is the WebVTT file among a track's addresses: a plain one, or
// the Link of `text/vtt`, or of an address ending in .vtt that says no
// type.
func vttAddress(raw json.RawMessage) string {
	var plain string
	if json.Unmarshal(raw, &plain) == nil {
		return plain
	}
	var links []Link
	if json.Unmarshal(raw, &links) != nil {
		var one Link
		if json.Unmarshal(raw, &one) != nil {
			return ""
		}
		links = []Link{one}
	}
	for _, link := range links {
		if link.MediaType == videos.MimeCaptions || (link.MediaType == "" && strings.HasSuffix(link.Href, ".vtt")) {
			return link.Href
		}
	}
	return ""
}
