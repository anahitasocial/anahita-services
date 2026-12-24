package bsky

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/posts"
	"regexp"
	"sort"
	"strings"
	"time"
)

// What is written here, made into what Bluesky takes.
//
// A post here is Markdown. A Bluesky post is plain words, with a list
// beside them saying which stretch is a link and which a hashtag, and may
// be three hundred letters long. So the Markdown's marks are taken out,
// each link is left as its words with the address beside them, and what
// is too long is cut, with a mark to say so.

// PostMax is how long a post may be, in letters.
const PostMax = 300

// CaptionMaxBytes is how large a video's caption file may be, in bytes
// (app.bsky.embed.video's captions).
const CaptionMaxBytes = 20000

// OutPost is a post as it is written to Bluesky.
type OutPost struct {
	Type      string     `json:"$type"`
	Text      string     `json:"text"`
	Facets    []OutFacet `json:"facets,omitempty"`
	CreatedAt string     `json:"createdAt"`
	Langs     []string   `json:"langs,omitempty"`
	Reply     *OutReply  `json:"reply,omitempty"`
	Embed     *OutEmbed  `json:"embed,omitempty"`
	// Its content warning, as a self-label (roadmap row 122).
	Labels *OutLabels `json:"labels,omitempty"`
	// Cut is that its words were more than a post may hold, and were cut:
	// not sent, and for whoever sends it to add the way to the rest.
	Cut bool `json:"-"`
}

// OutLabels are the labels a post's author gives it: Bluesky blurs its
// pictures for those who asked to be warned of what they say.
type OutLabels struct {
	Type   string     `json:"$type"`
	Values []OutLabel `json:"values"`
}

// OutLabel is one of them.
type OutLabel struct {
	Val string `json:"val"`
}

// WithLabel gives a post a self-label, none when it is "".
func (p *OutPost) WithLabel(label string) {
	if label == "" {
		return
	}
	p.Labels = &OutLabels{Type: "com.atproto.label.defs#selfLabels", Values: []OutLabel{{Val: label}}}
}

// OutEmbed is what a post carries besides its words: the card of a link,
// its pictures, or its video.
type OutEmbed struct {
	Type     string       `json:"$type"`
	External *OutExternal `json:"external,omitempty"`
	Images   []OutImage   `json:"images,omitempty"`
	// A video, and its shape, and its captions or subtitles.
	Video       *OutBlob     `json:"video,omitempty"`
	AspectRatio *OutRatio    `json:"aspectRatio,omitempty"`
	Captions    []OutCaption `json:"captions,omitempty"`
	// A post it quotes: a Ref in app.bsky.embed.record; in
	// app.bsky.embed.recordWithMedia, an app.bsky.embed.record beside
	// Media, what the post carries of its own.
	Record any       `json:"record,omitempty"`
	Media  *OutEmbed `json:"media,omitempty"`
}

// OutCaption is a track of a video's words: its language and its WebVTT
// file, uploaded (app.bsky.embed.video#caption).
type OutCaption struct {
	Lang string   `json:"lang"`
	File *OutBlob `json:"file"`
}

// CaptionsMax is how many tracks a video may carry.
const CaptionsMax = 20

// WithCaption gives a post's video a track, while it has room.
func (p *OutPost) WithCaption(lang string, file *OutBlob) bool {
	if p.Embed == nil || p.Embed.Video == nil || file == nil || lang == "" || len(p.Embed.Captions) >= CaptionsMax {
		return false
	}
	p.Embed.Captions = append(p.Embed.Captions, OutCaption{Lang: lang, File: file})
	return true
}

// OutRatio is the shape of a picture or a video, which lets it be laid out
// before it has loaded.
type OutRatio struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// OutExternal is the card of a link.
type OutExternal struct {
	URI         string   `json:"uri"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Thumb       *OutBlob `json:"thumb,omitempty"`
}

// OutImage is one picture of a post.
type OutImage struct {
	Alt         string   `json:"alt"`
	Image       *OutBlob `json:"image"`
	AspectRatio *struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"aspectRatio,omitempty"`
}

// OutBlob names a file that was uploaded to the account's server, as that
// server named it.
type OutBlob struct {
	Type string `json:"$type"`
	Ref  struct {
		Link string `json:"$link"`
	} `json:"ref"`
	MimeType string `json:"mimeType"`
	Size     int64  `json:"size"`
}

// GetImages is the pictures a post carries so far.
func (e *OutEmbed) GetImages() []OutImage {
	if e == nil {
		return nil
	}
	return e.Images
}

// BlobMax is the most a picture may weigh: 2 MB since 2025, before which
// it was 1 MB (app.bsky.embed.images).
const BlobMax = 2000000

// ImagesMax is the most pictures a post may carry.
const ImagesMax = 4

// WithVideo gives a post a video, uploaded, with its shape. A post carries
// a video or pictures or a card, one of them.
func (p *OutPost) WithVideo(blob *OutBlob, width, height int) {
	if blob == nil || p.Embed != nil {
		return
	}
	p.Embed = &OutEmbed{Type: "app.bsky.embed.video", Video: blob}
	if width > 0 && height > 0 {
		p.Embed.AspectRatio = &OutRatio{Width: width, Height: height}
	}
}

// WithCard gives a post the card of a link: Bluesky draws none of its
// own from an address in a post's words. `thumb` is its picture, uploaded,
// or nil.
func (p *OutPost) WithCard(address, title, description string, thumb *OutBlob) {
	if !strings.HasPrefix(address, "https://") || title == "" || p.Embed != nil {
		return
	}
	p.Embed = &OutEmbed{Type: "app.bsky.embed.external", External: &OutExternal{
		URI:         address,
		Title:       string([]rune(title)[:min(len([]rune(title)), 300)]),
		Description: string([]rune(description)[:min(len([]rune(description)), 1000)]),
		Thumb:       thumb,
	}}
}

// AddImage gives a post a picture, uploaded, with what it shows and its
// shape, which lets it be laid out before it has loaded.
func (p *OutPost) AddImage(blob *OutBlob, alt string, width, height int) {
	if blob == nil {
		return
	}
	if p.Embed == nil || p.Embed.Type != "app.bsky.embed.images" {
		p.Embed = &OutEmbed{Type: "app.bsky.embed.images"}
	}
	if len(p.Embed.Images) >= ImagesMax {
		return
	}
	image := OutImage{Alt: string([]rune(alt)[:min(len([]rune(alt)), 2000)]), Image: blob}
	if width > 0 && height > 0 {
		image.AspectRatio = &struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		}{width, height}
	}
	p.Embed.Images = append(p.Embed.Images, image)
}

// EndWithLink ends a post's words with a link to `address`, on a line of
// its own and shown as `label`, cutting the words shorter to make room
// when they must be. It is for a post that carries pictures or a video,
// and so has no room for a card that leads to the rest.
func (p *OutPost) EndWithLink(label, address string) {
	p.endWith("", label, address)
}

// endWith ends the post with `prefix` and `label`, `label` a link to
// `address`, cutting its words where they would not fit.
func (p *OutPost) endWith(prefix, label, address string) {
	if !strings.HasPrefix(address, "https://") || label == "" {
		return
	}
	tail := "\n\n" + prefix + label
	room := PostMax - len([]rune(tail))
	if letters := []rune(p.Text); len(letters) > room {
		p.Text = strings.TrimRight(string(letters[:room-1]), " \n") + "…"
		p.Cut = true
	}
	// What the words were cut through is left as plain words.
	kept := len(strings.TrimSuffix(p.Text, "…"))
	facets := p.Facets[:0]
	for _, facet := range p.Facets {
		if facet.Index.ByteEnd <= kept {
			facets = append(facets, facet)
		}
	}
	if p.Text == "" {
		tail = prefix + label
	}
	link := OutFacet{Features: []map[string]string{{"$type": "app.bsky.richtext.facet#link", "uri": address}}}
	link.Index.ByteStart = len(p.Text) + len(tail) - len(label)
	p.Text += tail
	link.Index.ByteEnd = len(p.Text)
	p.Facets = append(facets, link)
}

// OutReply says what a post answers, and what began the thread.
type OutReply struct {
	Root   Ref `json:"root"`
	Parent Ref `json:"parent"`
}

// OutFacet marks one stretch of a post's words.
type OutFacet struct {
	Index struct {
		ByteStart int `json:"byteStart"`
		ByteEnd   int `json:"byteEnd"`
	} `json:"index"`
	Features []map[string]string `json:"features"`
}

// Mentioned is who a name in a post's words is, on Bluesky: an account,
// by its DID, which Bluesky makes a mention and tells; or, for somebody
// it has no account for, a page to link the name to. Neither leaves the
// name as words.
type Mentioned struct {
	DID  string
	Page string
}

// WithMentions marks the names in a post's words, @ana, @ana.bsky.social
// and @alice@mastodon.social, as `who` says each is (roadmap row 199). A
// name inside a link is left to the link, and one the cut runs through is
// left as words. Called before anything is added after the words.
func (p *OutPost) WithMentions(who func(entities.Mention) Mentioned) {
	for _, mention := range entities.ParseMentions(p.Text) {
		if p.Cut && mention.End >= len(p.Text)-len("…") {
			continue
		}
		if p.marked(mention.Start, mention.End) {
			continue
		}
		var feature map[string]string
		switch found := who(mention); {
		case strings.HasPrefix(found.DID, "did:"):
			feature = map[string]string{"$type": "app.bsky.richtext.facet#mention", "did": found.DID}
		case strings.HasPrefix(found.Page, "https://"):
			feature = map[string]string{"$type": "app.bsky.richtext.facet#link", "uri": found.Page}
		default:
			continue
		}
		facet := OutFacet{Features: []map[string]string{feature}}
		facet.Index.ByteStart, facet.Index.ByteEnd = mention.Start, mention.End
		p.Facets = append(p.Facets, facet)
	}
	sort.SliceStable(p.Facets, func(i, j int) bool {
		return p.Facets[i].Index.ByteStart < p.Facets[j].Index.ByteStart
	})
}

// marked says whether a stretch of the words is marked already.
func (p *OutPost) marked(start, end int) bool {
	for _, facet := range p.Facets {
		if start < facet.Index.ByteEnd && facet.Index.ByteStart < end {
			return true
		}
	}
	return false
}

// OutSubject is a like or a repost as it is written: of which post.
type OutSubject struct {
	Type      string `json:"$type"`
	Subject   Ref    `json:"subject"`
	CreatedAt string `json:"createdAt"`
}

// Stamp is a time as Bluesky writes one.
func Stamp(at time.Time) string {
	return at.UTC().Format("2006-01-02T15:04:05.000Z")
}

var (
	// A link as Markdown has it, an address standing alone, or a hashtag.
	outToken = regexp.MustCompile(`\[([^\]\n]*)\]\((https?://[^)\s]+)\)|(https?://[^\s<>)\]]+)|(^|[\s(])#([\p{L}\p{N}_]{1,64})`)
	// Marks that mean something in Markdown and nothing in plain words.
	outEmphasis = regexp.MustCompile(`\*\*|__|~~|` + "`")
	outEscape   = regexp.MustCompile(`\\([\\_*#\[\]()~>.!+-])`)
	outHeading  = regexp.MustCompile(`(?m)^#{1,6}\s+`)
	outQuote    = regexp.MustCompile(`(?m)^>\s?`)
)

// ShortLink is how a link standing alone is shown: without its scheme or a
// leading "www.", and cut to posts.LinkLength with "…", what it is counted
// as here.
func ShortLink(address string) string {
	shown := strings.TrimPrefix(strings.TrimPrefix(address, "https://"), "http://")
	shown = strings.TrimPrefix(shown, "www.")
	shown = strings.TrimSuffix(shown, "/")
	if letters := []rune(shown); len(letters) > posts.LinkLength {
		return string(letters[:posts.LinkLength-1]) + "…"
	}
	return shown
}

// plain is words with Markdown's marks taken out.
func plain(markdown string) string {
	markdown = outHeading.ReplaceAllString(markdown, "")
	markdown = outQuote.ReplaceAllString(markdown, "")
	markdown = outEmphasis.ReplaceAllString(markdown, "")
	return outEscape.ReplaceAllString(markdown, "$1")
}

// PlainText is what a post written here says, as Bluesky shows it: its
// words, a link as its words or its short address, Markdown's marks taken
// out. For a card's title, where nothing is marked.
func PlainText(markdown string) string {
	return NewOutPost(markdown, "", time.Time{}).Text
}

// NewOutPost makes a post of what was written here.
func NewOutPost(markdown, language string, at time.Time) *OutPost {
	markdown = strings.TrimSpace(strings.ReplaceAll(markdown, "\r\n", "\n"))

	var (
		text   strings.Builder
		facets []OutFacet
		// The hashtags marked so far, whatever their capitals: only the
		// first constants.MaxHashtagsOfAPost are, as here.
		tagged = map[string]bool{}
	)
	mark := func(words string, feature map[string]string) {
		facet := OutFacet{Features: []map[string]string{feature}}
		facet.Index.ByteStart = text.Len()
		text.WriteString(words)
		facet.Index.ByteEnd = text.Len()
		facets = append(facets, facet)
	}

	at0 := 0
	for _, m := range outToken.FindAllStringSubmatchIndex(markdown, -1) {
		text.WriteString(plain(markdown[at0:m[0]]))
		at0 = m[1]

		switch {
		case m[2] >= 0: // [words](address)
			words := plain(markdown[m[2]:m[3]])
			// A link whose words are only an address, as Mastodon writes
			// one, is shown short, as an address alone is.
			if trimmed := strings.TrimSpace(words); trimmed == "" || strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
				words = ShortLink(markdown[m[4]:m[5]])
			}
			mark(words, map[string]string{"$type": "app.bsky.richtext.facet#link", "uri": markdown[m[4]:m[5]]})
		case m[6] >= 0: // an address alone
			address := strings.TrimRight(markdown[m[6]:m[7]], ".,;:!?")
			at0 = m[6] + len(address)
			// Shown short, as Bluesky's own app shows a link, the whole
			// address beside it: it costs there what it costs here
			// (roadmap row 144).
			mark(ShortLink(address), map[string]string{"$type": "app.bsky.richtext.facet#link", "uri": address})
		default: // #hashtag, after what came before it
			text.WriteString(markdown[m[8]:m[9]])
			tag := markdown[m[10]:m[11]]
			alias := strings.ToLower(tag)
			if !tagged[alias] && len(tagged) >= constants.MaxHashtagsOfAPost {
				text.WriteString("#" + tag)
				continue
			}
			tagged[alias] = true
			mark("#"+tag, map[string]string{"$type": "app.bsky.richtext.facet#tag", "tag": tag})
		}
	}
	text.WriteString(plain(markdown[at0:]))

	post := &OutPost{Type: PostCollection, Text: text.String(), CreatedAt: Stamp(at)}
	if language != "" && language != "und" && len(language) <= 35 {
		post.Langs = []string{language}
	}

	// Cut to what a post may be, at a letter and not inside one. A stretch
	// that the cut runs through is left as plain words.
	if letters := []rune(post.Text); len(letters) > PostMax {
		post.Text = strings.TrimRight(string(letters[:PostMax-1]), " \n") + "…"
		post.Cut = true
	}
	limit := len(post.Text)
	for _, facet := range facets {
		if facet.Index.ByteEnd <= limit-len("…") || (facet.Index.ByteEnd <= limit && limit == text.Len()) {
			post.Facets = append(post.Facets, facet)
		}
	}
	return post
}

// WithQuote makes the post a quote of another on Bluesky (roadmap row 156):
// the quoted post embedded as a record, beside the pictures, video or card
// the post carries of its own.
func (p *OutPost) WithQuote(quoted *Ref) {
	if quoted == nil || quoted.URI == "" || quoted.CID == "" {
		return
	}
	record := &OutEmbed{Type: "app.bsky.embed.record", Record: quoted}
	if p.Embed == nil {
		p.Embed = record
		return
	}
	p.Embed = &OutEmbed{Type: "app.bsky.embed.recordWithMedia", Record: record, Media: p.Embed}
}
