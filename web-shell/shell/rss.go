package shell

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/federation"
	"anahita-libs/feeds"
	"anahita-libs/linkpreviews"
	"anahita-libs/policy"
	"anahita-libs/posts"
	"anahita-libs/videos"
)

// RSS feeds (roadmap row 186 of anahita-web), for somebody reading in a
// feed reader with no account anywhere: a profile's newest public posts at
// its alias and .rss, /@ana.rss, as Mastodon gives them; a hashtag's,
// /hashtags/garden.rss; a location's, /locations/12.rss; and a shared custom
// feed's, /feeds/12-arts-design.rss. Read as somebody not signed in, by the
// same rules as a page's tags: only what is public, on a profile that is
// public. Nothing is counted: a reader is not told apart from anybody else.

// feedSuffix ends the address of a feed.
const feedSuffix = ".rss"

// How many posts a feed holds, and how long readers may keep it.
const (
	feedItems  = 20
	feedMaxAge = 15 * 60
)

var (
	// A username is letters, digits, "_" and "-": the dot before rss is
	// never part of it.
	profileFeedPath = regexp.MustCompile(`^/@([A-Za-z0-9_-]+)\.rss$`)
	// A hashtag is letters, digits and "_" of any script, and has no dot.
	hashtagFeedPath  = regexp.MustCompile(`^/(?:hashtags|tags)/([^/.]+)\.rss$`)
	locationFeedPath = regexp.MustCompile(`^/locations/(\d+)(?:-[^/.]*)?\.rss$`)
	customFeedPath   = regexp.MustCompile(`^/feeds/(\d+)(?:-[^/.]*)?\.rss$`)
)

type keptFeed struct {
	// The feed as written, or nil for one there is not.
	body  []byte
	until time.Time
}

// feed sends a profile's RSS feed.
func (s *Server) feed(w http.ResponseWriter, r *http.Request, clean string) {
	if policy.MembersOnly() || s.Reader == nil {
		http.NotFound(w, r)
		return
	}
	base := s.base(r)
	body := s.keptFeed(base+clean, func() []byte { return s.writeFeed(base, clean) })
	if body == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", feedMaxAge))
	_, _ = w.Write(body)
}

// keptFeed is a feed written at most once a minute, as a page's tags are
// read: one made private stops being sent within that time, here.
func (s *Server) keptFeed(key string, write func() []byte) []byte {
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	s.mu.Lock()
	if found, ok := s.keptFeeds[key]; ok && now().Before(found.until) {
		s.mu.Unlock()
		return found.body
	}
	s.mu.Unlock()

	body := write()

	s.mu.Lock()
	if s.keptFeeds == nil || len(s.keptFeeds) >= keptPages {
		s.keptFeeds = map[string]keptFeed{}
	}
	s.keptFeeds[key] = keptFeed{body: body, until: now().Add(keptFor)}
	s.mu.Unlock()
	return body
}

// writeFeed writes the feed at a path, or nil for none.
func (s *Server) writeFeed(base, clean string) []byte {
	var (
		channel *rssChannel
		nodes   []*entities.AnahitaNode
		err     error
	)
	switch {
	case profileFeedPath.MatchString(clean):
		channel, nodes, err = s.profileFeed(base, profileFeedPath.FindStringSubmatch(clean)[1])
	case hashtagFeedPath.MatchString(clean):
		channel, nodes, err = s.hashtagFeed(base, hashtagFeedPath.FindStringSubmatch(clean)[1])
	case locationFeedPath.MatchString(clean):
		id, _ := strconv.ParseInt(locationFeedPath.FindStringSubmatch(clean)[1], 10, 64)
		channel, nodes, err = s.locationFeed(base, id)
	case customFeedPath.MatchString(clean):
		id, _ := strconv.ParseInt(customFeedPath.FindStringSubmatch(clean)[1], 10, 64)
		channel, nodes, err = s.customFeed(base, id)
	}
	if channel == nil || err != nil {
		return nil
	}

	channel.Self = rssAtomLink{Href: base + clean, Rel: "self", Type: "application/rss+xml"}
	channel.Generator = "Anahita"
	channel.Items = []rssItem{}
	if channel.Description == "" && s.Template != nil {
		channel.Description = s.Template.SiteDescription
	}
	pictures := s.picturesOf(nodes)
	for _, node := range nodes {
		if item, ok := s.feedItem(base, node, pictures[node.ID]); ok {
			channel.Items = append(channel.Items, item)
		}
	}
	if len(nodes) > 0 && !nodes[0].CreatedAt.IsZero() {
		channel.LastBuildDate = nodes[0].CreatedAt.UTC().Format(time.RFC1123Z)
	}

	var out bytes.Buffer
	out.WriteString(xml.Header)
	encoder := xml.NewEncoder(&out)
	encoder.Indent("", "  ")
	err = encoder.Encode(rssDocument{
		Version: "2.0",
		Atom:    "http://www.w3.org/2005/Atom",
		DC:      "http://purl.org/dc/elements/1.1/",
		Media:   "http://search.yahoo.com/mrss/",
		Channel: *channel,
	})
	if err != nil {
		return nil
	}
	return out.Bytes()
}

// profileFeed is a profile's own posts: one made here and public, and not
// one from another server, whose own server has its feed.
func (s *Server) profileFeed(base, alias string) (*rssChannel, []*entities.AnahitaNode, error) {
	profile, kind := profileByAlias(s.Reader, alias)
	if profile == nil || profile.URI != "" {
		return nil, nil, nil
	}
	subject := actor(profile, kind)
	if subject == nil {
		return nil, nil, nil
	}
	channel := &rssChannel{
		Title:       subject.Tags.Title,
		Link:        base + subject.Path,
		Description: subject.Tags.Description,
	}
	if subject.ImageKey != "" {
		channel.Image = &rssImage{URL: base + ImagePath + subject.ImageName, Title: channel.Title, Link: channel.Link}
	}
	nodes, err := s.Reader.Posts(profile.ID, feedItems)
	return channel, nodes, err
}

// hashtagFeed is the public posts carrying a hashtag, newest first, from
// here and from elsewhere, as its page lists them, read as a custom feed of
// that hashtag alone. Its page puts the most relevant first; a feed is
// read in order of time.
func (s *Server) hashtagFeed(base, tag string) (*rssChannel, []*entities.AnahitaNode, error) {
	def := &feeds.Definition{Filters: feeds.Filters{Hashtags: []string{tag}}}
	if def.Check() != nil || len(def.Filters.Hashtags) != 1 {
		return nil, nil, nil
	}
	tag = def.Filters.Hashtags[0]
	channel := &rssChannel{Title: "#" + tag, Link: base + "/hashtags/" + url.PathEscape(tag)}
	nodes, err := s.Reader.CustomPosts(def, 0, feedItems)
	return channel, nodes, err
}

// locationFeed is the public posts tagged with a location, newest first.
func (s *Server) locationFeed(base string, id int64) (*rssChannel, []*entities.AnahitaNode, error) {
	place, err := s.Reader.Location(id)
	if err != nil || place == nil || place.ID == 0 || place.Type != constants.NodeBaseLocationEntityType ||
		!place.Enabled || place.DeletedAt != nil {
		return nil, nil, nil
	}
	def := &feeds.Definition{Filters: feeds.Filters{Locations: []int64{place.ID}}}
	if def.Check() != nil {
		return nil, nil, nil
	}
	channel := &rssChannel{
		Title:       strings.TrimSpace(place.Name),
		Link:        fmt.Sprintf("%s/locations/%d", base, place.ID),
		Description: Plain(place.Body, maxDescription),
	}
	nodes, err := s.Reader.CustomPosts(def, 0, feedItems)
	return channel, nodes, err
}

// customFeed is a shared custom feed, as a visitor reads it: one open to
// anybody, of a person open to anybody, the same as its page's tags. Its
// owner's follows are its owner's; what it shows is what a visitor may
// see. One of what is near its reader has no feed: a reader sends no point.
func (s *Server) customFeed(base string, id int64) (*rssChannel, []*entities.AnahitaNode, error) {
	subject := feed(s.Reader, id)
	if subject == nil {
		return nil, nil, nil
	}
	node, err := s.Reader.Feed(id)
	if err != nil || node == nil {
		return nil, nil, nil
	}
	stored, err := feeds.ReadStored(node.Meta)
	if err != nil || stored.Definition == nil || stored.Definition.NeedsPoint() {
		return nil, nil, nil
	}
	channel := &rssChannel{
		Title:       subject.Tags.Title,
		Link:        base + subject.Path,
		Description: subject.Tags.Description,
	}
	nodes, err := s.Reader.CustomPosts(stored.Definition, node.OwnerID, feedItems)
	return channel, nodes, err
}

// feedItem is one post as a feed holds it, and whether it is held: only a
// post that is public, on a profile that is public, and not a reply.
func (s *Server) feedItem(base string, node *entities.AnahitaNode, pictures []*entities.PhotoFile) (rssItem, bool) {
	if !IsPublic(node) || !node.Enabled || !strings.HasPrefix(node.Type, constants.NodeMediumPrefixEntityType) {
		return rssItem{}, false
	}
	if node.RootID > 0 && node.RootID != node.ID {
		return rssItem{}, false
	}

	link := base + posts.Page(node.Type, node.ID)
	item := rssItem{
		Title: strings.TrimSpace(node.Name),
		Link:  link,
		GUID:  rssGUID{Value: link, IsPermaLink: true},
	}
	if !node.CreatedAt.IsZero() {
		item.PubDate = node.CreatedAt.UTC().Format(time.RFC1123Z)
	}
	if node.Author != nil {
		item.Creator = node.Author.Name
	}
	// A note has no title: its opening is.
	if item.Title == "" {
		item.Title = Plain(node.Body, 80)
	}

	switch {
	// A post with a content warning says its warning, and nothing of
	// itself: a reader shows a feed's items as they are, unwarned.
	case entities.WarningHides(node.Warning):
		if strings.TrimSpace(node.Name) == "" {
			item.Title = warningDescription(node)
		}
		item.Description = "<p>" + html.EscapeString(warningDescription(node)) + "</p>"
		return item, true
	// A site that shows visitors the start of things gives a feed the
	// start too.
	case policy.PreviewOnly():
		item.Description = "<p>" + html.EscapeString(Plain(node.Body, maxDescription)) + "</p>"
	default:
		item.Description = federation.ToHTML(node.Body, federation.Links{
			Mention: func(user, host string) string {
				if host != "" {
					return base + "/@" + user + "@" + host
				}
				return base + "/@" + user
			},
			Hashtag: func(tag string) string { return base + "/hashtags/" + tag },
		}).HTML
	}
	item.Enclosure = s.enclosure(base, node)
	// The same again as Media RSS, as Mastodon's feeds give it: some
	// readers and services read that and not the enclosure (rss.app gave
	// its player the enclosure whole, 2026-12-01). And every picture of a
	// photo post, every recording of an audio album, each with what it
	// shows or its name (anahita-web row 226): an enclosure is one file,
	// the first, which podcast apps play.
	item.Media = s.mediaOf(base, node, pictures)
	if len(item.Media) == 0 && item.Enclosure != nil {
		item.Media = []rssMediaContent{{
			URL:      item.Enclosure.URL,
			Type:     item.Enclosure.Type,
			Medium:   strings.SplitN(item.Enclosure.Type, "/", 2)[0],
			FileSize: item.Enclosure.Length,
		}}
	}
	return item, true
}

// picturesOf is the pictures of the photo posts among these, by post, read
// together; none where they cannot be read, and the first alone is given.
func (s *Server) picturesOf(nodes []*entities.AnahitaNode) map[int64][]*entities.PhotoFile {
	byPost := map[int64][]*entities.PhotoFile{}
	var ids []int64
	for _, node := range nodes {
		if node != nil && node.Type == constants.NodeMediumPhotoEntityType {
			ids = append(ids, node.ID)
		}
	}
	if len(ids) == 0 || s.Reader == nil {
		return byPost
	}
	files, err := s.Reader.PhotoFiles(ids)
	if err != nil {
		return byPost
	}
	for _, file := range files {
		byPost[file.NodeID] = append(byPost[file.NodeID], file)
	}
	for id := range byPost {
		sort.SliceStable(byPost[id], func(a, b int) bool {
			return byPost[id][a].Position < byPost[id][b].Position
		})
	}
	return byPost
}

// mediaOf is every picture of a photo post of more than one, or every
// recording of an audio album, as Media RSS; none for anything else, which
// is given its enclosure.
func (s *Server) mediaOf(base string, node *entities.AnahitaNode, pictures []*entities.PhotoFile) []rssMediaContent {
	var media []rssMediaContent
	if node.Type == constants.NodeMediumPhotoEntityType && len(pictures) > 1 {
		for i, picture := range pictures {
			name := "post-" + fmt.Sprint(node.ID)
			if i > 0 {
				name += "-" + fmt.Sprint(i+1)
			}
			each := rssMediaContent{URL: base + ImagePath + name, Type: "image/jpeg", Medium: "image"}
			if alt := strings.TrimSpace(picture.AltText); alt != "" {
				each.Description = &rssMediaText{Type: "plain", Value: alt}
			}
			media = append(media, each)
		}
	}
	if node.Type == videos.AudioNodeType && s.APIURL != "" {
		if audio := videos.AudioFromMeta(node.Meta); audio != nil && len(audio.Album) > 1 {
			for i, recording := range audio.Album {
				each := rssMediaContent{
					URL:      fmt.Sprintf("%s/videos/%d/files/%s", s.APIURL, node.ID, videos.RecordingFile(i+1)),
					Type:     videos.MimeAudio,
					Medium:   "audio",
					FileSize: recording.Bytes,
				}
				if name := strings.TrimSpace(recording.Name); name != "" {
					each.Title = &rssMediaText{Type: "plain", Value: name}
				}
				media = append(media, each)
			}
		}
	}
	return media
}

// enclosure is a post's first picture, video or sound, at an address that
// asks each time whether it may be seen: the shell's own for a picture, the
// API's for a video's and a sound's file.
func (s *Server) enclosure(base string, node *entities.AnahitaNode) *rssEnclosure {
	switch {
	case node.Type == videos.NodeType:
		clip := videos.FromMeta(node.Meta)
		file := clip.Shared(0)
		if file == nil || s.APIURL == "" {
			return nil
		}
		return &rssEnclosure{
			URL:    fmt.Sprintf("%s/videos/%d/files/%s", s.APIURL, node.ID, path.Base(file.Key)),
			Length: file.Bytes,
			Type:   videos.MimeVideo,
		}
	case node.Type == videos.AudioNodeType:
		audio := videos.AudioFromMeta(node.Meta)
		if audio == nil || s.APIURL == "" {
			return nil
		}
		return &rssEnclosure{
			URL:    fmt.Sprintf("%s/videos/%d/files/%s", s.APIURL, node.ID, videos.AudioFile),
			Length: audio.Bytes,
			Type:   videos.MimeAudio,
		}
	}
	picture := pathOf(node.Portrait, entities.PortraitSizeLarge)
	if picture == "" {
		picture = pathOf(node.Cover, entities.CoverSizeLarge)
	}
	if picture == "" {
		if card := linkpreviews.FromMeta(node.Meta); card != nil && card.ImageKey != "" {
			picture = card.ImageKey
		}
	}
	if picture == "" {
		return nil
	}
	// Its weight is not known without reading it: 0, as feeds say then.
	return &rssEnclosure{URL: base + ImagePath + "post-" + fmt.Sprint(node.ID), Type: "image/jpeg"}
}

// profileByAlias is the profile made here at an alias, of whichever kind,
// and its kind.
func profileByAlias(reader Reader, alias string) (*entities.AnahitaNode, string) {
	for _, each := range []struct{ kind, nodeType string }{
		{"person", constants.NodeActorPersonEntityType},
		{"group", groupType},
		{"event", constants.NodeActorEventEntityType},
		{"channel", constants.NodeActorChannelEntityType},
	} {
		if node, err := reader.ActorByAlias(alias, each.nodeType); err == nil && node != nil && node.ID != 0 {
			return node, each.kind
		}
	}
	return nil, ""
}

type rssDocument struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Atom    string     `xml:"xmlns:atom,attr"`
	DC      string     `xml:"xmlns:dc,attr"`
	Media   string     `xml:"xmlns:media,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title         string      `xml:"title"`
	Link          string      `xml:"link"`
	Description   string      `xml:"description"`
	Self          rssAtomLink `xml:"atom:link"`
	Generator     string      `xml:"generator"`
	LastBuildDate string      `xml:"lastBuildDate,omitempty"`
	Image         *rssImage   `xml:"image,omitempty"`
	Items         []rssItem   `xml:"item"`
}

type rssAtomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
}

type rssImage struct {
	URL   string `xml:"url"`
	Title string `xml:"title"`
	Link  string `xml:"link"`
}

type rssItem struct {
	Title       string        `xml:"title,omitempty"`
	Link        string        `xml:"link"`
	GUID        rssGUID       `xml:"guid"`
	PubDate     string        `xml:"pubDate,omitempty"`
	Creator     string        `xml:"dc:creator,omitempty"`
	Description string        `xml:"description"`
	Enclosure   *rssEnclosure `xml:"enclosure,omitempty"`
	// The enclosure again, as Media RSS's media:content; or every picture
	// or recording of an album.
	Media []rssMediaContent `xml:"media:content"`
}

type rssMediaContent struct {
	URL  string `xml:"url,attr"`
	Type string `xml:"type,attr"`
	// "image", "video" or "audio".
	Medium   string `xml:"medium,attr"`
	FileSize int64  `xml:"fileSize,attr,omitempty"`
	// A recording's name, a picture's description of what it shows.
	Title       *rssMediaText `xml:"media:title,omitempty"`
	Description *rssMediaText `xml:"media:description,omitempty"`
}

type rssMediaText struct {
	Type  string `xml:"type,attr"`
	Value string `xml:",chardata"`
}

type rssGUID struct {
	Value       string `xml:",chardata"`
	IsPermaLink bool   `xml:"isPermaLink,attr"`
}

type rssEnclosure struct {
	URL    string `xml:"url,attr"`
	Length int64  `xml:"length,attr"`
	Type   string `xml:"type,attr"`
}
