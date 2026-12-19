package shell

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/embeds"
	"anahita-libs/feeds"
	"anahita-libs/linkpreviews"
	"anahita-libs/posts"
	"anahita-libs/site"
	"anahita-libs/videos"

	"webshell/shell/cards"
)

// Reader reads what a page is about, as somebody who is not signed in.
// Each answers nil for what is not there or is not theirs to see.
type Reader interface {
	Person(alias string) (*entities.AnahitaNode, error)
	Actor(id int64, nodeType string) (*entities.AnahitaNode, error)
	ActorByAlias(alias, nodeType string) (*entities.AnahitaNode, error)
	Medium(id int64) (*entities.AnahitaNode, error)
	// Feed is a custom feed, as it is kept: whether it may be described is
	// asked of it here.
	Feed(id int64) (*entities.AnahitaNode, error)
	// Posts is a profile's newest posts, for its RSS feed (rss.go).
	Posts(actorID int64, limit uint64) ([]*entities.AnahitaNode, error)
	// CustomPosts is the newest posts a custom feed's definition selects,
	// as a visitor may see them; ownerID is whose follows it reads, 0 for
	// nobody's.
	CustomPosts(def *feeds.Definition, ownerID int64, limit uint64) ([]*entities.AnahitaNode, error)
	// Location is a location, as it is kept.
	Location(id int64) (*entities.AnahitaNode, error)
	// PhotoFiles is the pictures of these photo posts, each post's in
	// order, for an RSS item's every picture (anahita-web row 226).
	PhotoFiles(postIDs []int64) ([]*entities.PhotoFile, error)
}

// How much of a post or a bio is the description.
const maxDescription = 200

// Where a page's picture is asked for, on the shell itself: an address
// that stays the same, which a picture's signed address does not.
const ImagePath = "/_shell/image/"

// Subject is what a page is about: enough to write its tags, and to find
// its picture again when that is asked for.
type Subject struct {
	Tags Tags
	// The key of its picture in storage, or "" when it has none.
	ImageKey string
	// The name its picture is asked for by, under ImagePath.
	ImageName string
	// Or a path under the API its picture is at, which the API makes when
	// it is first asked for: an audio post's listening card (roadmap row
	// 184 of anahita-web).
	APIImage string
	// Its own address, when the page was reached by another: a profile is
	// at its alias, /@ana, however it was reached.
	Path string
	// The address of its RSS feed, /@ana.rss, for a profile made here
	// (roadmap row 186 of anahita-web); "" for none.
	FeedPath string
	// A profile of this server: its link card, drawn and kept in CardFolder
	// (roadmap row 172 of anahita-web), in place of its photo alone.
	Card       *cards.Profile
	CardFolder string
	// A page that is not a profile or a post: its card, drawn and kept in
	// CardFolder (roadmap row 227 of anahita-web; pagecards.go).
	Page *cards.Page
}

var (
	postPath = regexp.MustCompile(`^/(notes|photos|videos|audio|articles|topics)/(\d+)(?:-[^/]*)?/?$`)
	// /websites/… was a channel's address until roadmap row 147: a link to
	// one still has its page's own tags.
	actorPath = regexp.MustCompile(`^/(groups|events|channels|websites)/(\d+)(?:-[^/]*)?(?:/.*)?$`)
	// Not a person's page: /people/add, and a person's settings and
	// notifications, which are theirs alone.
	personPath = regexp.MustCompile(`^/people/([^/]+)(?:/([^/]+))?(?:/.*)?$`)
	// A profile of any kind at its alias, and its tabs: /@ana, /@ana/photos,
	// /@ana@mastodon.social.
	handlePath = regexp.MustCompile(`^/@([^/]+)(?:/.*)?$`)
	// /tags/<name> is what other servers are given for a hashtag's page:
	// see activitypub-service/ap/addresses.go. The web app sends it on.
	tagPath = regexp.MustCompile(`^/(?:hashtags|tags)/([^/]+)/?$`)
	// A custom feed, /feeds/12-arts-design or /feeds/12 (roadmap row 176);
	// not its edit page.
	feedPath = regexp.MustCompile(`^/feeds/(\d+)(?:-[^/]*)?/?$`)
	// A location's page, /locations/12.
	locationPath = regexp.MustCompile(`^/locations/(\d+)(?:-[^/]*)?/?$`)
	// A photo post's picture after its first is `post-<id>-<n>`, from 2
	// (anahita-web row 226).
	imageName = regexp.MustCompile(`^(person|group|event|channel|website|post)-(\d+)(?:-(\d+))?$`)
)

// A group's type, which the shared constants do not name.
const groupType = "node.actor.group-service.group.v1"

var actorTypes = map[string]string{
	"groups":   groupType,
	"events":   constants.NodeActorEventEntityType,
	"channels": constants.NodeActorChannelEntityType,
	"websites": constants.NodeActorChannelEntityType,
}

var actorKinds = map[string]string{
	"groups":   "group",
	"events":   "event",
	"channels": "channel",
	"websites": "channel",
}

// Resolve finds what the page at a path is about. It answers nil for a
// page that is about nothing in particular, and for one about something
// that is not public: those are sent with what the site says of itself.
func Resolve(reader Reader, path string) *Subject {
	if found := postPath.FindStringSubmatch(path); found != nil {
		id, _ := strconv.ParseInt(found[2], 10, 64)
		return post(reader, id, found[1])
	}

	if found := actorPath.FindStringSubmatch(path); found != nil {
		if strings.Contains(path, "/settings") || strings.Contains(path, "/notifications") || strings.HasSuffix(path, "/edit") {
			return nil
		}
		id, _ := strconv.ParseInt(found[2], 10, 64)
		node, err := reader.Actor(id, actorTypes[found[1]])
		if (err != nil || node == nil) && found[1] == "events" {
			// An event from another server (roadmap row 200), at the same
			// address: its own server's page is the one to be found.
			if remote, _ := reader.Actor(id, constants.NodeActorActivityPubEventEntityType); remote != nil {
				return &Subject{Tags: Tags{NoIndex: true}}
			}
		}
		if err != nil {
			return nil
		}
		return actor(node, actorKinds[found[1]])
	}

	if found := handlePath.FindStringSubmatch(path); found != nil {
		for _, each := range []struct{ kind, nodeType string }{
			{"person", constants.NodeActorPersonEntityType},
			{"group", groupType},
			{"event", constants.NodeActorEventEntityType},
			{"channel", constants.NodeActorChannelEntityType},
		} {
			if node, err := reader.ActorByAlias(found[1], each.nodeType); err == nil && node != nil {
				return actor(node, each.kind)
			}
		}
		// A profile from another server, /@ana@mastodon.social: its own
		// server's page is the one to be found, not our copy of it.
		if strings.Contains(found[1], "@") {
			return &Subject{Tags: Tags{NoIndex: true}}
		}
		return nil
	}

	if found := personPath.FindStringSubmatch(path); found != nil {
		if found[1] == "add" || found[2] == "settings" || found[2] == "notifications" {
			return nil
		}
		node, err := reader.Person(found[1])
		if err != nil {
			return nil
		}
		return actor(node, "person")
	}

	if found := feedPath.FindStringSubmatch(path); found != nil {
		id, _ := strconv.ParseInt(found[1], 10, 64)
		return feed(reader, id)
	}

	if found := tagPath.FindStringSubmatch(path); found != nil {
		return tag(found[1])
	}

	if found := directoryPath.FindStringSubmatch(path); found != nil {
		return directory(found[1])
	}

	if found := locationPath.FindStringSubmatch(path); found != nil {
		id, _ := strconv.ParseInt(found[1], 10, 64)
		return location(reader, id)
	}

	return nil
}

// ResolveImage finds the page whose picture is asked for by this name, by
// the same rules as the page itself: a picture is never easier to reach
// than what it is the picture of.
func ResolveImage(reader Reader, name string) *Subject {
	found := imageName.FindStringSubmatch(name)
	if found == nil {
		// A page's card (pagecards.go).
		return resolvePageImage(reader, name)
	}
	id, _ := strconv.ParseInt(found[2], 10, 64)

	switch found[1] {
	case "post":
		subject := post(reader, id, "")
		// A picture of it after its first, by the same rules as the first.
		if subject != nil && found[3] != "" {
			n, _ := strconv.Atoi(found[3])
			subject.ImageKey = pictureKey(reader, id, n)
			subject.Card = nil
		}
		return subject
	case "group":
		node, err := reader.Actor(id, groupType)
		if err != nil {
			return nil
		}
		return actor(node, "group")
	case "event":
		node, err := reader.Actor(id, constants.NodeActorEventEntityType)
		if err != nil {
			return nil
		}
		return actor(node, "event")
	// A channel's picture; website-… is its name as shared before roadmap
	// row 147.
	case "channel", "website":
		node, err := reader.Actor(id, constants.NodeActorChannelEntityType)
		if err != nil {
			return nil
		}
		return actor(node, "channel")
	default:
		node, err := reader.Actor(id, constants.NodeActorPersonEntityType)
		if err != nil {
			return nil
		}
		return actor(node, "person")
	}
}

// IsPublic says whether something may be described to anybody at all.
//
// The reads are already made as somebody who is not signed in. This is
// asked as well, of what came back, because a tag is copied by every site
// the link is pasted into and cannot be taken back: only what says of
// itself that it is public, on a profile that says the same, is described.
func IsPublic(node *entities.AnahitaNode) bool {
	if node == nil || node.ID == 0 || node.Restricted {
		return false
	}
	if node.DeletedAt != nil || node.ArchivedAt != nil {
		return false
	}
	if node.Access != constants.AnahitaAccessPublic {
		return false
	}
	if node.Owner != nil && node.Owner.ID != 0 && node.Owner.ID != node.ID && node.Owner.Access != constants.AnahitaAccessPublic {
		return false
	}
	return true
}

func actor(node *entities.AnahitaNode, kind string) *Subject {
	if !IsPublic(node) || !node.Enabled {
		return nil
	}

	subject := &Subject{
		Tags: Tags{
			Title:       strings.TrimSpace(node.Name),
			Description: Plain(node.Body, maxDescription),
			Type:        "profile",
			ImageAlt:    node.Name,
		},
		ImageName: kind + "-" + strconv.FormatInt(node.ID, 10),
	}
	if node.Alias != "" {
		subject.Path = "/@" + node.Alias
		// A profile from another server has its own server's feed.
		if node.URI == "" {
			subject.FeedPath = subject.Path + feedSuffix
		}
	}
	if subject.Tags.Title == "" {
		subject.Tags.Title = node.Alias
	}
	subject.ImageKey = pathOf(node.Avatar, entities.AvatarSizeLarge)
	subject.Tags.NoIndex = !node.SearchEngines

	// A profile of this server is shown by its card; one from elsewhere is
	// its own server's to show, and keeps its photo.
	if node.URI == "" && node.Alias != "" && addresses.Domain != "" {
		subject.Card = &cards.Profile{
			Handle:   "@" + addresses.Handle(node.Alias),
			Name:     node.Name,
			PhotoKey: subject.ImageKey,
			CoverKey: pathOf(node.Cover, entities.CoverSizeLarge),
			// Each cut around where its subject is (roadmap row 136).
			PhotoFocalPoint: node.AvatarFocalPoint,
			CoverFocalPoint: node.CoverFocalPoint,
		}
		subject.CardFolder = fmt.Sprintf("%sweb-shell/cards/%s/%d", entities.AssetsPrefix, kind, node.ID)
	}

	return subject
}

// indexable says whether search engines may index a post's page (roadmap
// row 174): not when it came from another server, whose own page is the
// one to be found, nor when its author or the profile it is on said no.
// Their settings are read here, as the post carries only their names.
func indexable(reader Reader, node *entities.AnahitaNode) bool {
	if node.URI != "" || node.OriginDomain != "" {
		return false
	}
	for _, profile := range []*entities.AnahitaNode{node.Author, node.Owner} {
		if profile == nil || profile.ID == 0 {
			continue
		}
		if !local[profile.Type] {
			return false
		}
		read, err := reader.Actor(profile.ID, profile.Type)
		if err != nil || read == nil || !read.SearchEngines {
			return false
		}
	}
	return true
}

// The kinds of profile made here.
var local = map[string]bool{
	constants.NodeActorPersonEntityType:  true,
	groupType:                            true,
	constants.NodeActorEventEntityType:   true,
	constants.NodeActorChannelEntityType: true,
}

// feed is a custom feed's page, described when it is open to anybody and so
// is the person whose it is (roadmap row 176): its name, what it is for, and
// its own address, /feeds/12-arts-design, however it was reached. Its
// picture is its card (roadmap row 227).
func feed(reader Reader, id int64) *Subject {
	node, err := reader.Feed(id)
	if err != nil || node == nil || node.ID == 0 || node.Type != feeds.NodeType || !node.Enabled {
		return nil
	}
	if node.DeletedAt != nil || node.Access != constants.AnahitaAccessPublic {
		return nil
	}
	owner, err := reader.Actor(node.OwnerID, constants.NodeActorPersonEntityType)
	if err != nil || !IsPublic(owner) || !owner.Enabled {
		return nil
	}
	return &Subject{
		Tags: Tags{
			Title:       strings.TrimSpace(node.Name),
			Description: Plain(node.Body, maxDescription),
			Type:        "website",
		},
		Path: feeds.Page(node.ID, node.Name),
		// Its feed, but for one of what is near its reader, who sends no
		// point from a reader.
		FeedPath: feedPathOf(node),
		Page: &cards.Page{
			Icon:  "feeds",
			Title: strings.TrimSpace(node.Name),
			Line:  "A feed by " + strings.TrimSpace(owner.Name) + " on " + siteMark,
		},
		ImageName:  "feed-" + strconv.FormatInt(node.ID, 10),
		CardFolder: cardFolder("feeds", strconv.FormatInt(node.ID, 10)),
	}
}

func feedPathOf(node *entities.AnahitaNode) string {
	if stored, err := feeds.ReadStored(node.Meta); err != nil || stored.Definition == nil || stored.Definition.NeedsPoint() {
		return ""
	}
	return feeds.Page(node.ID, node.Name) + feedSuffix
}

// location is a location's page: its name, what is said of it, and its
// feed (roadmap row 186 of anahita-web).
func location(reader Reader, id int64) *Subject {
	place, err := reader.Location(id)
	if err != nil || place == nil || place.ID == 0 || place.Type != constants.NodeBaseLocationEntityType ||
		!place.Enabled || place.DeletedAt != nil {
		return nil
	}
	return &Subject{
		Tags: Tags{
			Title:       strings.TrimSpace(place.Name),
			Description: Plain(place.Body, maxDescription),
			Type:        "website",
		},
		FeedPath: fmt.Sprintf("/locations/%d%s", place.ID, feedSuffix),
		Page: &cards.Page{
			Icon:  "location",
			Title: strings.TrimSpace(place.Name),
			Line:  "Posts from " + strings.TrimSpace(place.Name) + " on " + siteMark,
		},
		ImageName:  "location-" + strconv.FormatInt(place.ID, 10),
		CardFolder: cardFolder("locations", strconv.FormatInt(place.ID, 10)),
	}
}

// A post is described only at the page of its own kind: /notes/12 for a
// note, and not for a photo with that id (anahita-libs/posts).

func post(reader Reader, id int64, kind string) *Subject {
	node, err := reader.Medium(id)
	if err != nil || !IsPublic(node) {
		return nil
	}
	if !strings.HasPrefix(node.Type, constants.NodeMediumPrefixEntityType) {
		return nil
	}
	if at, ok := posts.KindAt(kind); kind != "" && (!ok || at.Type != node.Type) {
		return nil
	}
	// A reply is read by whoever can read the post at the top of its
	// thread, so that is asked of that post too.
	if node.RootID > 0 && node.RootID != node.ID {
		root, err := reader.Medium(node.RootID)
		if err != nil || !IsPublic(root) {
			return nil
		}
	}

	author := ""
	if node.Author != nil {
		author = node.Author.Name
	}

	subject := &Subject{
		Tags: Tags{
			Title:       strings.TrimSpace(node.Name),
			Description: Plain(node.Body, maxDescription),
			Type:        "article",
			LargeImage:  true,
		},
		ImageName: "post-" + strconv.FormatInt(node.ID, 10),
	}
	subject.Tags.NoIndex = !indexable(reader, node)
	if subject.Tags.Title == "" {
		// A note has no title: it is its writer's, and its words are the
		// description.
		subject.Tags.Title = author
	}
	subject.Tags.ImageAlt = subject.Tags.Title

	// A post with a content warning (row 122) shows nothing of itself where
	// its link is pasted, which would show it to whoever sees the link,
	// warned or not: no picture, and the warning in place of its words.
	// Made with AI hides nothing: it says what a post is.
	if entities.WarningHides(node.Warning) {
		subject.Tags.Description = warningDescription(node)
		return subject
	}

	// Its own picture: a photo, an article's cover, a video's poster (its
	// first picture, for a GIF), or the picture of the link a note carries
	// a card for.
	switch {
	case node.Type == videos.NodeType && videos.FromMeta(node.Meta) != nil && videos.FromMeta(node.Meta).Poster != "":
		subject.ImageKey = videos.FromMeta(node.Meta).Poster
	// An audio post's listening card, its cover or its author's photo with
	// a play button and its length, drawn by video-service (roadmap row
	// 184 of anahita-web).
	case node.Type == videos.AudioNodeType && videos.AudioFromMeta(node.Meta) != nil:
		subject.APIImage = fmt.Sprintf("/videos/%d/files/%s", node.ID, videos.CardFile)
	case pathOf(node.Portrait, entities.PortraitSizeLarge) != "":
		subject.ImageKey = pathOf(node.Portrait, entities.PortraitSizeLarge)
	case pathOf(node.Cover, entities.CoverSizeLarge) != "":
		subject.ImageKey = pathOf(node.Cover, entities.CoverSizeLarge)
	default:
		if card := linkpreviews.FromMeta(node.Meta); card != nil && card.ImageKey != "" {
			subject.ImageKey = linkpreviews.StoragePrefix + card.ImageKey
		}
	}
	if subject.ImageKey != "" || subject.APIImage != "" {
		return subject
	}

	// With none of its own, a picture it shows: the first photo or video
	// of this server on a line of its own in an article or a topic, then
	// the first page elsewhere whose card has a picture.
	if key := shownPicture(reader, node); key != "" {
		subject.ImageKey = key
		return subject
	}

	// With nothing to show, its author's profile photo, small and square
	// beside its words, as a profile's own link is; the server's picture
	// only when the author has none either (server.go). Whoever may read
	// the post sees that photo beside it already.
	if author := node.Author; author != nil {
		if key := pathOf(author.Avatar, entities.AvatarSizeLarge); key != "" {
			subject.ImageKey = key
			subject.Tags.LargeImage = false
		}
	}

	return subject
}

// The most posts a text shows that are read to find a picture for its link:
// each is a read, and the first few are what its reader sees first.
const maxShownRead = 3

// Where this server is, as every service reads it.
var addresses = site.FromEnv()

// ours says whether an address is this server's, as text-service says it
// when it writes a text's citations (text-service handlers/embeds.go).
var ours = addresses.IsOurs

// shownPicture is the first picture a post shows within its text, as
// anybody may see it, or nothing.
func shownPicture(reader Reader, node *entities.AnahitaNode) string {
	found := embeds.Find(node.Body, ours)
	for i, shown := range found.Posts {
		if i == maxShownRead {
			break
		}
		if shown.ID == node.ID {
			continue
		}
		post, err := reader.Medium(shown.ID)
		if err != nil || !IsPublic(post) || entities.WarningHides(post.Warning) {
			continue
		}
		switch {
		case post.Type == constants.NodeMediumPhotoEntityType && pathOf(post.Portrait, entities.PortraitSizeLarge) != "":
			return pathOf(post.Portrait, entities.PortraitSizeLarge)
		case post.Type == videos.NodeType && videos.FromMeta(post.Meta) != nil && videos.FromMeta(post.Meta).Poster != "":
			return videos.FromMeta(post.Meta).Poster
		}
	}
	for _, card := range linkpreviews.SnapshotsFromMeta(node.Meta) {
		if card != nil && card.ImageKey != "" {
			return linkpreviews.StoragePrefix + card.ImageKey
		}
	}
	return ""
}

// warningDescriptions say each kind of warning, in place of a post's words.
var warningDescriptions = map[string]string{
	entities.WarningAdult:      "Content warning: adult content",
	entities.WarningSuggestive: "Content warning: sexually suggestive",
	entities.WarningGraphic:    "Content warning: graphic media",
	entities.WarningNudity:     "Content warning: non-sexual nudity",
}

func warningDescription(node *entities.AnahitaNode) string {
	if node.Warning == entities.WarningOther && node.WarningText != "" {
		return "Content warning: " + node.WarningText
	}
	if said, ok := warningDescriptions[node.Warning]; ok {
		return said
	}
	return "Content warning"
}

func pathOf(images map[string]entities.AnahitaNodeImage, size string) string {
	if image, ok := images[size]; ok {
		return image.Url
	}
	return ""
}

var (
	markdownLink = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	// A heading's marks and a quote's, at the start of a line. A # inside a
	// line is a hashtag and stays.
	lineMarks  = regexp.MustCompile(`(?m)^\s*(?:#+|>+)\s+`)
	markup     = regexp.MustCompile("[*_`~]+")
	tagsInText = regexp.MustCompile(`<[^>]*>`)
	spaces     = regexp.MustCompile(`\s+`)
)

// Plain is a post's text as one plain line, cut to a length: Markdown and
// any HTML taken out, since a description is shown as it is written.
func Plain(text string, max int) string {
	text = tagsInText.ReplaceAllString(text, " ")
	text = markdownLink.ReplaceAllString(text, "$1")
	text = lineMarks.ReplaceAllString(text, "")
	text = markup.ReplaceAllString(text, "")
	text = strings.TrimSpace(spaces.ReplaceAllString(text, " "))

	if utf8.RuneCountInString(text) <= max {
		return text
	}
	runes := []rune(text)
	return strings.TrimSpace(string(runes[:max-1])) + "…"
}

// pictureKey is the stored key of a photo post's picture `n`, counted from
// 1, at its large size; "" for none.
func pictureKey(reader Reader, id int64, n int) string {
	if n < 1 {
		return ""
	}
	files, err := reader.PhotoFiles([]int64{id})
	if err != nil || n > len(files) {
		return ""
	}
	node, err := reader.Medium(id)
	if err != nil || node == nil {
		return ""
	}
	sizes, err := node.PortraitsFor(files[n-1].Filename)
	if err != nil {
		return ""
	}
	return pathOf(sizes, entities.PortraitSizeLarge)
}
