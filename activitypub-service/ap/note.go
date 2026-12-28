package ap

import (
	"anahita-libs/focal"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"slices"
	"strings"
	"time"

	"anahita-libs/data/entities"
	"anahita-libs/federation"
	"anahita-libs/videos"
)

// Note is a post, as it is sent to and read from another server.
type Note struct {
	Context      any    `json:"@context,omitempty"`
	ID           string `json:"id"`
	Type         string `json:"type"`
	AttributedTo string `json:"attributedTo"`
	// An Article's title, and the opening it is summed up by. A note has
	// neither: Mastodon shows a note's summary as a warning to click past.
	Name       string            `json:"name,omitempty"`
	Summary    string            `json:"summary,omitempty"`
	Content    string            `json:"content"`
	ContentMap map[string]string `json:"contentMap,omitempty"`
	Published  string            `json:"published,omitempty"`
	Updated    string            `json:"updated,omitempty"`
	URL        string            `json:"url,omitempty"`
	To         []string          `json:"to"`
	Cc         []string          `json:"cc"`
	Tag        []Tag             `json:"tag,omitempty"`
	// Where it is: the first location its author chose for it, a `Place`
	// (roadmap row 82, part 3b). Every one is also a `Place` in Tag.
	Location map[string]any `json:"location,omitempty"`
	// What it answers, by the address that has between servers.
	InReplyTo string `json:"inReplyTo,omitempty"`
	// The pictures of a photo post, or the video of a video post.
	Attachment []SentPicture `json:"attachment,omitempty"`
	// Its content warning (roadmap row 122): sensitive, which has what it
	// carries blurred; and, for a post of words alone, the warning as its
	// Summary, which Mastodon shows to be clicked past.
	Sensitive bool `json:"sensitive,omitempty"`
	// An Article's cover.
	Image *Image `json:"image,omitempty"`
	// The post it quotes, by its address between servers (FEP-044f; roadmap
	// row 156), under each name servers read it by, and the address of the
	// stamp that says its author let it be quoted.
	Quote              string `json:"quote,omitempty"`
	QuoteURI           string `json:"quoteUri,omitempty"`
	MisskeyQuote       string `json:"_misskey_quote,omitempty"`
	QuoteAuthorization string `json:"quoteAuthorization,omitempty"`
	// Who may quote it: Mastodon offers its Quote button by it.
	InteractionPolicy *InteractionPolicy `json:"interactionPolicy,omitempty"`
	// The group of another server it is posted in, by its address
	// (FEP-1b12; roadmap row 73).
	Audience string `json:"audience,omitempty"`
	// A video's captions or subtitles, as PeerTube sends them (captions.go).
	SubtitleLanguage []SentCaption `json:"subtitleLanguage,omitempty"`
	// How many like it and how many have reposted it, as counts alone.
	// Mastodon shows them for a post from here, adding the likes and
	// reposts made there, when it is sent the post or fetches it.
	Likes  *Collection `json:"likes,omitempty"`
	Shares *Collection `json:"shares,omitempty"`
}

// SentPicture is one picture of a post, as it is sent: where to fetch it,
// what it is, how big, and what its author said it shows.
type SentPicture struct {
	Type      string `json:"type"`
	MediaType string `json:"mediaType"`
	URL       string `json:"url"`
	Name      string `json:"name,omitempty"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	// A video's poster, which Mastodon shows before it plays.
	Icon *SentIcon `json:"icon,omitempty"`
	// How a picture was taken, when its author shares it (roadmap row 192
	// of anahita-web; exif.go).
	ExifData []PropertyValue `json:"exifData,omitempty"`
	// Where its subject is, [x, y], as Mastodon sends it (roadmap row 136
	// of anahita-web); left out for the middle.
	FocalPoint []float64 `json:"focalPoint,omitempty"`
}

// SentIcon is a still that stands for a video.
type SentIcon struct {
	Type      string `json:"type"`
	MediaType string `json:"mediaType"`
	URL       string `json:"url"`
}

// VideoMax is the heaviest video file sent to other servers: what
// GoToSocial takes of one from elsewhere unless told otherwise is 40 MB, and
// Mastodon takes 99 MB. A post with no size that light goes as its words and
// a link.
const VideoMax = 40 * 1024 * 1024

// WithVideo gives the note the video of the video post it is, at the size
// sent, and the page it is read at. A video with no sound, as a GIF posted
// here is, is shown by Mastodon as a GIF: silently, on a loop.
func (n *Note) WithVideo(a Addresses, post *entities.AnahitaNode, video *videos.Video, file *videos.Rendition) *Note {
	if file == nil {
		return n
	}
	sent := SentPicture{
		Type:      "Document",
		MediaType: videos.MimeVideo,
		URL:       a.Video(post.UUID),
		Width:     file.Width,
		Height:    file.Height,
	}
	if video.Poster != "" {
		sent.Icon = &SentIcon{Type: "Image", MediaType: videos.MimePoster, URL: a.VideoPoster(post.UUID)}
	}
	n.Attachment = append(n.Attachment, sent)
	return n
}

// WithAudio gives the note the sound of the audio post it is, as Mastodon's
// Audio, with its square picture, and the page an audio post is read at
// (roadmap rows 137 and 184). The sound is sent from the same address a video's file is.
func (n *Note) WithAudio(a Addresses, post *entities.AnahitaNode, audio *videos.Audio) *Note {
	if audio == nil {
		return n
	}
	// Its picture (roadmap row 184 of anahita-web): square, the cover,
	// the file's picture or the author's photo, as Mastodon's player shows
	// one, cut to a square from its middle. The wide listening card would
	// show only the grey between its picture and its length (2026-11-29); it is for Bluesky and link previews.
	icon := &SentIcon{
		Type:      "Image",
		MediaType: videos.MimePoster,
		URL:       a.Site.API(fmt.Sprintf("/videos/%d/files/%s", post.ID, videos.PictureFile)),
	}
	if len(audio.Album) < 2 {
		n.Attachment = append(n.Attachment, SentPicture{
			Type:      "Audio",
			MediaType: videos.MimeAudio,
			URL:       a.Video(post.UUID),
			Icon:      icon,
		})
		return n
	}
	// An audio album (roadmap row 205 of anahita-web): its first four
	// recordings, each named, as many as Mastodon shows; with more, the
	// words end with the album's address here, where they all are (the
	// user, 2026-12-19).
	for position, recording := range audio.Album {
		if position == RecordingsSentMax {
			n.endWithLink(n.URL)
			break
		}
		address := a.Video(post.UUID)
		if position > 0 {
			address = a.Recording(post.UUID, position)
		}
		n.Attachment = append(n.Attachment, SentPicture{
			Type:      "Audio",
			MediaType: videos.MimeAudio,
			URL:       address,
			Name:      recording.Name,
			Icon:      icon,
		})
	}
	return n
}

// RecordingsSentMax is how many of an audio album's recordings go to
// other servers: as many as Mastodon shows of any post's attachments.
const RecordingsSentMax = 4

// WithPictures gives the note the pictures of the photo post it is, and
// the page a photo post is read at.
func (n *Note) WithPictures(a Addresses, post *entities.AnahitaNode, files []*entities.PhotoFile) *Note {
	for position, file := range files {
		n.Attachment = append(n.Attachment, SentPicture{
			Type:       "Document",
			MediaType:  file.Mimetype,
			URL:        a.Picture(post.UUID, position),
			Name:       file.AltText,
			Width:      file.Width,
			Height:     file.Height,
			ExifData:   sharedExifData(file),
			FocalPoint: focal.Parse(file.FocalPoint).Pair(),
		})
	}
	// More than Mastodon shows: every one is sent, for the servers that show
	// them all, and the words end with the post's address here, where they
	// all are (roadmap row 100).
	if len(files) > PicturesShownMax {
		n.endWithLink(n.URL)
	}
	return n
}

// PicturesShownMax is how many pictures of a post a stock Mastodon server
// shows; it keeps no more.
const PicturesShownMax = 4

// endWithLink ends the post's words with a paragraph that is a link to
// `address`, shown without its scheme, in every language they are in.
func (n *Note) endWithLink(address string) {
	shown := strings.TrimPrefix(address, "https://")
	link := fmt.Sprintf(`<p><a href="%s">%s</a></p>`, html.EscapeString(address), html.EscapeString(shown))
	n.Content += link
	for language, words := range n.ContentMap {
		n.ContentMap[language] = words + link
	}
}

// Tag names somebody or a hashtag that a post mentions, beside its text,
// or a location it was tagged with, a `Place` with its point.
type Tag struct {
	Type string `json:"type"`
	Href string `json:"href"`
	Name string `json:"name"`
	// An object link's (FEP-e232): what the address is, an ActivityPub
	// object.
	MediaType string `json:"mediaType,omitempty"`
	// A Place's point.
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
}

// WithPlaces gives the post the locations its author chose for it (the
// user, 2026-10-19: choosing one is their consent, for that post; roadmap
// row 82, part 3b): the first as its `location`, as Pixelfed sends and reads
// one, since servers that read `location` expect one, and every one as a
// `Place` in its `tag`. Mastodon shows neither.
func (n *Note) WithPlaces(places []federation.Place) *Note {
	for i, place := range places {
		if i == 0 {
			n.Location = place.AsLocation()
		}
		latitude, longitude := place.Latitude, place.Longitude
		n.Tag = append(n.Tag, Tag{
			Type:      "Place",
			Href:      place.URL,
			Name:      place.Name,
			Latitude:  &latitude,
			Longitude: &longitude,
		})
	}
	return n
}

// NewNote is a post made here, as other servers are sent it: its Markdown
// as HTML that is safe to show, open to everybody, with its author's
// followers named as who it is for.
func NewNote(a Addresses, note, author *entities.AnahitaNode, links federation.Links) *Note {
	rendered := federation.ToHTML(note.Body, links)

	sent := &Note{
		ID:           a.Note(note.UUID),
		Type:         "Note",
		AttributedTo: a.Actor(author.UUID),
		Content:      rendered.HTML,
		URL:          a.PostPage(note),
		To:           []string{Public},
		Cc:           []string{a.Followers(author.UUID)},
	}

	if !note.CreatedAt.IsZero() && note.CreatedAt.Unix() > 0 {
		sent.Published = note.CreatedAt.UTC().Format(time.RFC3339)
	}
	// Said only when it was changed after it was written.
	if note.UpdatedAt.Sub(note.CreatedAt) > time.Second {
		sent.Updated = note.UpdatedAt.UTC().Format(time.RFC3339)
	}

	// The language its author said it is in, which is what lets a reader
	// elsewhere filter by language, or be offered a translation.
	if language := strings.TrimSpace(note.Language); language != "" && language != "und" {
		sent.ContentMap = map[string]string{language: rendered.HTML}
	}

	sent.Likes = NewCount(a.NoteLikes(note.UUID), note.LikesCount)
	sent.Shares = NewCount(a.NoteShares(note.UUID), note.RepostCount)

	for _, mention := range rendered.Mentions {
		sent.Tag = append(sent.Tag, Tag{Type: "Mention", Href: mention.Href, Name: mention.Name})
	}
	for _, hashtag := range rendered.Hashtags {
		sent.Tag = append(sent.Tag, Tag{Type: "Hashtag", Href: hashtag.Href, Name: hashtag.Name})
	}

	return sent
}

// AsArticle makes the post an Article: its title, its opening as its
// summary, all of it as its content, and its cover. Mastodon shows one as its title and a link to that page;
// WriteFreely, Ghost, Friendica and the like show the article.
func (n *Note) AsArticle(a Addresses, article *entities.AnahitaNode, summary string) *Note {
	n.Type = "Article"
	n.Name = strings.TrimSpace(article.Name)
	n.Summary = summary
	if article.CoverFilename != "" {
		n.Image = &Image{Type: "Image", MediaType: mediaType(article.CoverFilename), URL: a.Cover(article.UUID, article.CoverFilename)}
	}
	return n
}

// Answering makes the note a reply: to what, and, when whoever wrote that
// is on another server, to whom. They are named beside the text as
// mentioned and as somebody it is for, which is what has their server tell
// them. Their name is not written into the reply.
func (n *Note) Answering(what, actor, handle string) *Note {
	n.InReplyTo = what
	if actor == "" {
		return n
	}

	for _, already := range n.Cc {
		if already == actor {
			return n
		}
	}
	n.Cc = append(n.Cc, actor)

	for _, tag := range n.Tag {
		if tag.Type == "Mention" && tag.Href == actor {
			return n
		}
	}
	n.Tag = append(n.Tag, Tag{Type: "Mention", Href: actor, Name: handle})
	return n
}

// InGroup has the note posted in a group of another server (FEP-1b12;
// roadmap row 73): the group is its audience and among those it is
// addressed to, as Lemmy, Pixelfed and NodeBB find a group's posts. A post
// is addressed to the group and names it as mentioned, at the end of its
// words too, unless they name it already: Mastodon and the like, which know
// no groups, show a mention only where the words have it, and so show
// where it was posted. A reply in the group's thread has it in cc, beside
// whoever it answers, and its words are left as they are.
func (n *Note) InGroup(group, handle string) *Note {
	n.Audience = group
	if n.InReplyTo != "" {
		if !slices.Contains(n.Cc, group) {
			n.Cc = append(n.Cc, group)
		}
		return n
	}
	if !slices.Contains(n.To, group) {
		n.To = append(n.To, group)
	}
	if !n.mentions(group) {
		n.endWithMention(group, handle)
	}
	return n.WithPeople([]federation.Named{{Name: handle, Href: group}})
}

// mentions says whether the note names `actor` as mentioned already.
func (n *Note) mentions(actor string) bool {
	for _, tag := range n.Tag {
		if tag.Type == "Mention" && tag.Href == actor {
			return true
		}
	}
	return false
}

// endWithMention ends the post's words with a paragraph that names `actor`,
// marked up as a mention is in its words (federation.ToHTML), in every
// language they are in. `handle` is @name@server; the name alone is shown,
// as Mastodon shows one.
func (n *Note) endWithMention(actor, handle string) {
	name, _, _ := strings.Cut(strings.TrimPrefix(handle, "@"), "@")
	mention := fmt.Sprintf(`<p><span class="h-card"><a href="%s" class="u-url mention">@<span>%s</span></a></span></p>`,
		html.EscapeString(actor), html.EscapeString(name))
	n.Content += mention
	for language, words := range n.ContentMap {
		n.ContentMap[language] = words + mention
	}
}

// WithPeople names who is in a photo or a video as mentioned (roadmap row
// 103), each once, beside whoever its words name.
func (n *Note) WithPeople(people []federation.Named) *Note {
	for _, person := range people {
		already := false
		for _, tag := range n.Tag {
			if tag.Type == "Mention" && tag.Href == person.Href {
				already = true
				break
			}
		}
		if !already {
			n.Tag = append(n.Tag, Tag{Type: "Mention", Href: person.Href, Name: person.Name})
		}
	}
	return n
}

// WithContext is the note as a document of its own, not inside an activity.
func (n *Note) WithContext() *Note {
	alone := *n
	alone.Context = noteContext
	return &alone
}

// Posted is a post having been made, changed or taken away.
type Posted struct {
	Context   any      `json:"@context"`
	ID        string   `json:"id"`
	Type      string   `json:"type"`
	Actor     string   `json:"actor"`
	Published string   `json:"published,omitempty"`
	To        []string `json:"to"`
	Cc        []string `json:"cc,omitempty"`
	Object    any      `json:"object"`
}

// WithWarning carries a post's content warning (roadmap row 122), as the
// web app shows it (2026-11-09): a post with a photo, a video or
// a sound is sensitive, its pictures blurred and its words shown; one of
// words alone has the warning as its summary, which hides them. An
// article keeps its summary, its opening.
func (n *Note) WithWarning(post *entities.AnahitaNode) *Note {
	// Made with AI says what a post is: the fediverse has no field for it,
	// and as a warning it would hide the post (row 122, phase 5).
	if !entities.WarningHides(post.Warning) {
		return n
	}
	n.Sensitive = true
	if len(n.Attachment) == 0 && n.Type == "Note" {
		n.Summary = entities.WarningSaid(post.Warning, post.WarningText)
	}
	return n
}

// NewCreate says a post was made.
func NewCreate(a Addresses, note *Note, noteUUID string) *Posted {
	return &Posted{
		Context: noteContext, ID: a.NoteCreate(noteUUID), Type: "Create",
		Actor: note.AttributedTo, Published: note.Published, To: note.To, Cc: note.Cc, Object: note,
	}
}

// NewUpdate says a post was changed. A new name each time: it is a new
// thing that happened.
func NewUpdate(id string, note *Note) *Posted {
	return &Posted{
		Context: noteContext, ID: id, Type: "Update",
		Actor: note.AttributedTo, Published: note.Updated, To: note.To, Cc: note.Cc, Object: note,
	}
}

// Tombstone stands where something was.
type Tombstone struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

// NewDelete says a post was taken away, to everybody who may have it.
func NewDelete(id, actor, noteID string) *Posted {
	return &Posted{
		Context: contextActivityStreams, ID: id, Type: "Delete",
		Actor: actor, To: []string{Public}, Object: Tombstone{ID: noteID, Type: "Tombstone"},
	}
}

// NewDeletePerson says somebody is gone, to everybody: whatever a server
// has of them is to be removed.
func NewDeletePerson(id, actor string) *Posted {
	return &Posted{Context: contextActivityStreams, ID: id, Type: "Delete", Actor: actor, To: []string{Public}, Object: actor}
}

// NewUpdatePerson says somebody's description changed, and gives it whole.
func NewUpdatePerson(id string, actor *Actor) *Posted {
	described := *actor
	described.Context = nil
	return &Posted{Context: actorContext, ID: id, Type: "Update", Actor: actor.ID, To: []string{Public}, Object: &described}
}

// ReceivedNote is a post as another server sends it. Read leniently: what
// servers send as one thing or as several is kept raw.
type ReceivedNote struct {
	ID           string            `json:"id"`
	Type         string            `json:"type"`
	AttributedTo json.RawMessage   `json:"attributedTo"`
	Content      string            `json:"content"`
	ContentMap   map[string]string `json:"contentMap"`
	Published    string            `json:"published"`
	URL          json.RawMessage   `json:"url"`
	To           json.RawMessage   `json:"to"`
	Cc           json.RawMessage   `json:"cc"`
	// The group a post is in, as its audience names it (FEP-1b12; roadmap
	// row 73).
	Audience  json.RawMessage `json:"audience"`
	InReplyTo json.RawMessage `json:"inReplyTo"`
	// What is listed beside the text. Read for its custom emoji, and for
	// the Places it names.
	Tag json.RawMessage `json:"tag"`
	// Where it was made: a Place, or several (roadmap row 82, part 4).
	Location json.RawMessage `json:"location"`
	// What came with it: pictures, and other things that are not kept.
	Attachment json.RawMessage `json:"attachment"`
	// Marked by its author as something not everybody wants to see.
	Sensitive bool `json:"sensitive"`
	// On a Note, the words its author put before it, which Mastodon shows
	// to be clicked past: its content warning. On an Article, its opening.
	Summary string `json:"summary"`
	// Its title, on a Page: what a post in a group is, as Lemmy, Pixelfed
	// and NodeBB send it (roadmap row 73). Read as the first line of it.
	Name string `json:"name"`
	// The post it quotes, under whichever name its server uses (roadmap row
	// 156), and the stamp that says its author let it.
	Quote              json.RawMessage `json:"quote"`
	QuoteURI           json.RawMessage `json:"quoteUri"`
	QuoteURL           json.RawMessage `json:"quoteUrl"`
	MisskeyQuote       json.RawMessage `json:"_misskey_quote"`
	QuoteAuthorization json.RawMessage `json:"quoteAuthorization"`
	// Who may quote it, by its author's say (FEP-044f): read for whether
	// Quote is offered here (roadmap row 162).
	InteractionPolicy json.RawMessage `json:"interactionPolicy"`
	// The replies to it, as its server lists them: an address, or a
	// collection given whole (roadmap row 217).
	Replies json.RawMessage `json:"replies"`
	// A video's captions or subtitles, as PeerTube sends them (captions.go).
	SubtitleLanguage json.RawMessage `json:"subtitleLanguage"`
	// The conversation it is in, by Mastodon's name and by the one other
	// servers use: how a message is found in its chat (message.go).
	Conversation json.RawMessage `json:"conversation"`
	Context      json.RawMessage `json:"context"`
	// Read because another post quotes it: what it quotes in turn is not
	// read, only found among what is kept already.
	ForAQuote bool `json:"-"`
}

// Addressed says whether a post names an address as its audience, or as
// somebody it is to or copied to: how a post says which group it is in.
func (n *ReceivedNote) Addressed(address string) bool {
	for _, each := range n.Addressees() {
		if each == address {
			return true
		}
	}
	return false
}

// Addressees is everybody a post names as its audience, or as somebody it is
// to or copied to, its audience first, each once.
func (n *ReceivedNote) Addressees() []string {
	var all []string
	seen := map[string]bool{}
	for _, raw := range []json.RawMessage{n.Audience, n.To, n.Cc} {
		for _, each := range strings2(raw) {
			if each != "" && !seen[each] {
				seen[each] = true
				all = append(all, each)
			}
		}
	}
	return all
}

// Quoted is the address of the post it quotes, or nothing: FEP-044f's
// quote first, then the names other servers use.
func (n *ReceivedNote) Quoted() string {
	for _, raw := range []json.RawMessage{n.Quote, n.QuoteURI, n.QuoteURL, n.MisskeyQuote} {
		if address := idOf(raw); strings.HasPrefix(address, "https://") {
			return address
		}
	}
	return ""
}

// QuoteStamp is the address of the stamp its quote carries, or nothing.
func (n *ReceivedNote) QuoteStamp() string {
	return idOf(n.QuoteAuthorization)
}

// Warning is the content warning a post from elsewhere is kept with
// (roadmap row 122): its summary, on a Note, as an Other in those words;
// marked sensitive with none, Sensitive; neither, none.
func (n *ReceivedNote) Warning() (string, string) {
	summary := ""
	if n.Type != "Article" {
		summary = n.Summary
	}
	return entities.WarningFromFediverse(n.Sensitive, summary)
}

// Attachment is something that came with a post.
type Attachment struct {
	Type      string `json:"type"`
	MediaType string `json:"mediaType"`
	URL       string `json:"url"`
	// What it shows, for people who cannot see it.
	Name string `json:"name"`
	// A video's or a sound's picture, as an Image or its address: shown
	// in its place until it plays.
	Icon json.RawMessage `json:"icon,omitempty"`
	// How a picture was taken, as its server sent it (exif.go).
	ExifData json.RawMessage `json:"exifData,omitempty"`
	// Where a picture's subject is, as Mastodon and Pixelfed send it.
	FocalPoint json.RawMessage `json:"focalPoint,omitempty"`
}

// FocalPointOf is where a picture's subject is, as its server sent it:
// [x, y], each from -1 to 1. Anything else is the middle.
func FocalPointOf(sent json.RawMessage) string {
	var pair []float64
	if len(sent) == 0 || json.Unmarshal(sent, &pair) != nil {
		return ""
	}
	point, ok := focal.FromPair(pair)
	if !ok {
		return ""
	}
	return point.String()
}

// IsAudio says whether it is a sound, and IsVideo a video.
func (a Attachment) IsAudio() bool {
	return strings.HasPrefix(strings.ToLower(a.MediaType), "audio/") || a.Type == "Audio"
}

func (a Attachment) IsVideo() bool {
	return !a.IsAudio() && (strings.HasPrefix(strings.ToLower(a.MediaType), "video/") || a.Type == "Video")
}

// Poster is the address of its picture, when it names one on https.
func (a Attachment) Poster() string {
	address := idOf(a.Icon)
	if address == "" {
		var image struct {
			URL json.RawMessage `json:"url"`
		}
		if json.Unmarshal(a.Icon, &image) == nil {
			address = idOf(image.URL)
		}
	}
	if !strings.HasPrefix(address, "https://") || len(address) > 2000 {
		return ""
	}
	return address
}

// Media is the first video or sound that came with a post, at an https
// address, or nil (roadmap rows 120 and 137).
func (n *ReceivedNote) Media() *Attachment {
	for _, each := range n.attachments() {
		if (each.IsVideo() || each.IsAudio()) && strings.HasPrefix(each.URL, "https://") && len(each.URL) <= 2000 {
			found := each
			return &found
		}
	}
	return nil
}

// Pictures is the pictures that came with a post, in the order they came:
// what says it is an image, at an address on the web.
func (n *ReceivedNote) Pictures() []Attachment {
	var pictures []Attachment
	for _, each := range n.attachments() {
		if !strings.HasPrefix(strings.ToLower(each.MediaType), "image/") || !strings.HasPrefix(each.URL, "https://") || len(each.URL) > 2000 {
			continue
		}
		pictures = append(pictures, each)
	}
	return pictures
}

// Sounds are the sounds that came with a post or a message, at addresses
// that can be fetched: a voice note from elsewhere (anahita-web row 256).
func (n *ReceivedNote) Sounds() []Attachment {
	var sounds []Attachment
	for _, each := range n.attachments() {
		media := strings.ToLower(each.MediaType)
		if !(strings.HasPrefix(media, "audio/") || (each.Type == "Audio" && media == "")) ||
			!strings.HasPrefix(each.URL, "https://") || len(each.URL) > 2000 {
			continue
		}
		sounds = append(sounds, each)
	}
	return sounds
}

// HasVideo says whether a video or a sound came with a post.
func (n *ReceivedNote) HasVideo() bool {
	for _, each := range n.attachments() {
		media := strings.ToLower(each.MediaType)
		if strings.HasPrefix(media, "video/") || strings.HasPrefix(media, "audio/") ||
			each.Type == "Video" || each.Type == "Audio" {
			return true
		}
	}
	return false
}

// attachments is what came with a post. One thing or a list of them is read
// alike.
func (n *ReceivedNote) attachments() []Attachment {
	if len(n.Attachment) == 0 {
		return nil
	}
	var many []Attachment
	if json.Unmarshal(n.Attachment, &many) == nil {
		return many
	}
	var one Attachment
	if json.Unmarshal(n.Attachment, &one) != nil {
		return nil
	}
	return []Attachment{one}
}

// Page is the page people read a post at: the address it gives for that when
// it is on the post's own server, otherwise its id.
func (n *ReceivedNote) Page() string {
	page, err := url.Parse(idOf(n.URL))
	id, idErr := url.Parse(n.ID)
	if err != nil || idErr != nil || page.Scheme != "https" || page.Host != id.Host {
		return n.ID
	}
	return page.String()
}

// Author is who a received post says wrote it.
func (n *ReceivedNote) Author() string { return idOf(n.AttributedTo) }

// IsReply says whether it answers another post.
func (n *ReceivedNote) IsReply() bool {
	return len(n.InReplyTo) > 0 && string(n.InReplyTo) != "null" && idOf(n.InReplyTo) != ""
}

// Answers is the address of what it answers, or "" when it answers
// nothing.
func (n *ReceivedNote) Answers() string {
	if !n.IsReply() {
		return ""
	}
	return idOf(n.InReplyTo)
}

// IsPublic says whether it is addressed to everybody. Only such a post is
// kept: one for followers only is not this installation's to show to
// whoever may read a public post here.
func (n *ReceivedNote) IsPublic() bool {
	return addressesPublic(n.To) || addressesPublic(n.Cc)
}

// IsUnlisted says whether it is addressed to everybody only in `cc`, which
// the fediverse calls unlisted, "quiet public" on Mastodon: its author
// asked that it be left out of where posts are found (roadmap row 229 of
// anahita-web).
func (n *ReceivedNote) IsUnlisted() bool {
	return !addressesPublic(n.To) && addressesPublic(n.Cc)
}

// addressesPublic says whether these addresses hold everybody, in any of
// the ways it is written.
func addressesPublic(raw json.RawMessage) bool {
	for _, address := range strings2(raw) {
		if address == Public || address == "as:Public" || address == "Public" {
			return true
		}
	}
	return false
}

// Language is the language it says it is in, when it says one.
func (n *ReceivedNote) Language() string {
	if len(n.ContentMap) != 1 {
		return ""
	}
	for language := range n.ContentMap {
		if len(language) >= 2 && len(language) <= 12 {
			return strings.ToLower(language)
		}
	}
	return ""
}

// Note reads the post an activity carries, or nil when it carries only an
// address.
func (a *Activity) Note() *ReceivedNote {
	var note ReceivedNote
	if len(a.Object) == 0 || a.Object[0] != '{' || json.Unmarshal(a.Object, &note) != nil || note.ID == "" {
		return nil
	}
	return &note
}

// strings2 reads addresses sent as one string or as a list of them.
func strings2(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return []string{one}
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil {
		return many
	}
	return nil
}

// sharedExifData is how a picture was taken, as sent: only when its author
// shares it.
func sharedExifData(file *entities.PhotoFile) []PropertyValue {
	if !file.CameraShown {
		return nil
	}
	return ExifDataOf(file.Camera)
}
