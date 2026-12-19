package shell

import (
	"encoding/xml"
	"net/http"
	"strings"
	"testing"
	"time"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/feeds"
	"anahita-libs/policy"
	"anahita-libs/videos"
)

// feedOf reads a feed back, for what is in it.
func feedOf(t *testing.T, body string) rssDocument {
	t.Helper()
	var doc rssDocument
	if err := xml.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("not RSS: %v\n%s", err, body)
	}
	return doc
}

// anasPosts gives Ana, who is public, a few posts of every sort, newest
// first: words with a hashtag, a photo, one for followers, a reply, one
// with a content warning, and a sound.
func anasPosts(s *Server, reader *fakeReader) {
	ana := reader.people["ana"]
	at := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

	words := note(20, constants.AnahitaAccessPublic, ana)
	words.Body = "Beans are **up** at last #garden"
	words.CreatedAt = at

	photo := note(21, constants.AnahitaAccessPublic, ana)
	photo.Type = constants.NodeMediumPhotoEntityType
	photo.Name = "Sunset"
	photo.Portrait = map[string]entities.AnahitaNodeImage{entities.PortraitSizeLarge: {Url: "photos/21_large.jpg"}}
	photo.CreatedAt = at.Add(-time.Hour)

	followers := note(22, "followers", ana)
	reply := note(23, constants.AnahitaAccessPublic, ana)
	reply.RootID = 20

	warned := note(24, constants.AnahitaAccessPublic, ana)
	warned.Body = "Something graphic"
	warned.Warning = entities.WarningGraphic

	sound := note(25, constants.AnahitaAccessPublic, ana)
	sound.Type = videos.AudioNodeType
	sound.Name = "Morning on Ceres"
	sound.Meta, _ = videos.AudioIntoMeta(nil, &videos.Audio{Key: "k/audio.m4a", Bytes: 4096, Duration: 20})

	reader.posts = map[int64][]*entities.AnahitaNode{ana.ID: {words, photo, followers, reply, warned, sound}}
	s.APIURL = "https://api.example.org"
}

// THE RULE THIS GUARDS: a profile's RSS feed holds its public posts and
// nothing else, each with its words as HTML, its link, its date and its
// picture or sound.
func TestAProfilesFeedHoldsItsPublicPosts(t *testing.T) {
	s, reader := newServer(t)
	anasPosts(s, reader)

	rec := get(s, "/@ana.rss")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/rss+xml; charset=utf-8" {
		t.Fatalf("answered %d as %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("Cache-Control") != "public, max-age=900" {
		t.Errorf("kept for %q", rec.Header().Get("Cache-Control"))
	}
	body := rec.Body.String()
	doc := feedOf(t, body)
	channel := doc.Channel
	// Read back, a link and atom's link are one to encoding/xml: their
	// names are looked for in what was written.
	for _, want := range []string{
		`<link>https://www.example.org/@ana</link>`,
		`<atom:link href="https://www.example.org/@ana.rss" rel="self" type="application/rss+xml">`,
		`<dc:creator>Ana &#34;the grower&#34; &lt;b&gt;</dc:creator>`,
		`xmlns:media="http://search.yahoo.com/mrss/"`,
		// Each picture and sound as Media RSS too, as Mastodon's feeds give
		// them.
		`<media:content url="https://www.example.org/_shell/image/post-21" type="image/jpeg" medium="image"></media:content>`,
		`<media:content url="https://api.example.org/videos/25/files/audio.m4a" type="audio/mp4" medium="audio" fileSize="4096"></media:content>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the feed lacks %s", want)
		}
	}
	if channel.Title != `Ana "the grower" <b>` || channel.Image == nil ||
		channel.Image.URL != "https://www.example.org/_shell/image/person-1" {
		t.Errorf("the channel: %+v", channel)
	}

	links := []string{}
	for _, item := range channel.Items {
		links = append(links, item.Link)
	}
	want := []string{
		"https://www.example.org/notes/20", "https://www.example.org/photos/21",
		"https://www.example.org/notes/24", "https://www.example.org/audio/25",
	}
	if strings.Join(links, " ") != strings.Join(want, " ") {
		t.Fatalf("holds %v, want %v", links, want)
	}

	words := channel.Items[0]
	if words.Title != "Beans are up at last #garden" || words.PubDate != "Mon, 30 Nov 2026 12:00:00 +0000" ||
		!strings.Contains(words.Description, "<strong>up</strong>") ||
		!strings.Contains(words.Description, `href="https://www.example.org/hashtags/garden"`) {
		t.Errorf("the words: %+v", words)
	}
	if photo := channel.Items[1]; photo.Title != "Sunset" || photo.Enclosure == nil ||
		photo.Enclosure.URL != "https://www.example.org/_shell/image/post-21" {
		t.Errorf("the photo: %+v", photo)
	}
	// A warned post says its warning, and nothing of itself.
	if warned := channel.Items[2]; warned.Title != "Content warning: graphic media" ||
		strings.Contains(warned.Description, "graphic</") || strings.Contains(warned.Description, "Something") || warned.Enclosure != nil {
		t.Errorf("the warned post: %+v", warned)
	}
	if sound := channel.Items[3]; sound.Enclosure == nil || sound.Enclosure.Type != "audio/mp4" ||
		sound.Enclosure.Length != 4096 || sound.Enclosure.URL != "https://api.example.org/videos/25/files/audio.m4a" {
		t.Errorf("the sound: %+v", sound)
	}
	// Script typed into a post arrives as text, never as script.
	if strings.Contains(rec.Body.String(), "<script") {
		t.Error("a script went into the feed")
	}
}

// A profile that is not public, one from another server, and a site for
// members have no feed; the answer does not tell them from a profile that
// is not there.
func TestAFeedIsOnlyForWhatIsPublic(t *testing.T) {
	s, reader := newServer(t)
	anasPosts(s, reader)
	from := person(3, constants.AnahitaAccessPublic)
	from.Alias, from.URI = "far", "https://mastodon.example/users/far"
	reader.people["far"] = from

	for _, address := range []string{"/@shy.rss", "/@far.rss", "/@nobody.rss", "/@ana@mastodon.example.rss"} {
		if rec := get(s, address); rec.Code != http.StatusNotFound {
			t.Errorf("%s answered %d", address, rec.Code)
		}
	}

	defer policy.SetReadAccessForTest(policy.ReadRegistered)()
	s.keptFeeds = nil
	if rec := get(s, "/@ana.rss"); rec.Code != http.StatusNotFound {
		t.Errorf("a site for members answered %d", rec.Code)
	}
}

// A site that shows visitors the start of things gives a feed the start.
func TestAFeedOnAPreviewSiteHoldsTheStart(t *testing.T) {
	s, reader := newServer(t)
	anasPosts(s, reader)
	defer policy.SetReadAccessForTest(policy.ReadPreview)()

	doc := feedOf(t, get(s, "/@ana.rss").Body.String())
	if got := doc.Channel.Items[0].Description; strings.Contains(got, "<strong>") || !strings.Contains(got, "Beans are up") {
		t.Errorf("the start: %q", got)
	}
}

// A profile's page says where its feed is, as readers and browsers look
// for it; one from another server's does not.
func TestAProfilesPageSaysWhereItsFeedIs(t *testing.T) {
	s, _ := newServer(t)
	page := get(s, "/@ana").Body.String()
	if !strings.Contains(page, `<link rel="alternate" type="application/rss+xml" title="Ana &#34;the grower&#34; &lt;b&gt;" href="https://www.example.org/@ana.rss"/>`) {
		t.Errorf("no feed in the page:\n%s", page)
	}
	if strings.Count(page, `rel="alternate"`) != 1 {
		t.Errorf("said more than once:\n%s", page)
	}
	if page := get(s, "/notes/10").Body.String(); strings.Contains(page, `rel="alternate"`) {
		t.Errorf("a post names a feed:\n%s", page)
	}
}

// A hashtag's feed is the public posts carrying it, read as a custom feed of
// that hashtag alone, of nobody's follows; its page says where it is.
func TestAHashtagsFeed(t *testing.T) {
	s, reader := newServer(t)
	ana := reader.people["ana"]
	reader.custom = []*entities.AnahitaNode{note(40, constants.AnahitaAccessPublic, ana), note(41, "followers", ana)}

	rec := get(s, "/hashtags/Garden.rss")
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d", rec.Code)
	}
	doc := feedOf(t, rec.Body.String())
	if doc.Channel.Title != "#garden" || len(doc.Channel.Items) != 1 || doc.Channel.Items[0].Link != "https://www.example.org/notes/40" {
		t.Errorf("the feed: %+v", doc.Channel)
	}
	if reader.customDef == nil || strings.Join(reader.customDef.Filters.Hashtags, ",") != "garden" || reader.customOwner != 0 {
		t.Errorf("asked for %+v as %d", reader.customDef, reader.customOwner)
	}
	if rec := get(s, "/hashtags/two%20words.rss"); rec.Code != http.StatusNotFound {
		t.Errorf("a hashtag that is not one answered %d", rec.Code)
	}
	if page := get(s, "/hashtags/garden").Body.String(); !strings.Contains(page, `href="https://www.example.org/hashtags/garden.rss"`) {
		t.Errorf("the hashtag's page names no feed:\n%s", page)
	}
}

// A location's feed is the public posts tagged with it; its page says its
// name, and where its feed is.
func TestALocationsFeed(t *testing.T) {
	s, reader := newServer(t)
	place := &entities.AnahitaNode{ID: 12, Type: constants.NodeBaseLocationEntityType, Name: "Tycho Station", Enabled: true}
	reader.locations = map[int64]*entities.AnahitaNode{12: place}
	reader.custom = []*entities.AnahitaNode{note(42, constants.AnahitaAccessPublic, reader.people["ana"])}

	doc := feedOf(t, get(s, "/locations/12.rss").Body.String())
	if doc.Channel.Title != "Tycho Station" || len(doc.Channel.Items) != 1 ||
		len(reader.customDef.Filters.Locations) != 1 || reader.customDef.Filters.Locations[0] != 12 {
		t.Errorf("the feed: %+v, asked %+v", doc.Channel, reader.customDef)
	}
	if rec := get(s, "/locations/13.rss"); rec.Code != http.StatusNotFound {
		t.Errorf("a location not there answered %d", rec.Code)
	}
	page := get(s, "/locations/12").Body.String()
	if !strings.Contains(page, `<meta property="og:title" content="Tycho Station"/>`) ||
		!strings.Contains(page, `href="https://www.example.org/locations/12.rss"`) {
		t.Errorf("the location's page:\n%s", page)
	}
}

// A shared custom feed's feed is what it shows a visitor, read with its
// owner's follows; one not shared with anybody, or of what is near its
// reader, has none.
func TestASharedCustomFeedsFeed(t *testing.T) {
	s, reader := newServer(t)
	shared := func(id int64, access, definition string) *entities.AnahitaNode {
		node := &entities.AnahitaNode{ID: id, Type: feeds.NodeType, Name: "Arts & Design", Access: access, Enabled: true, OwnerID: 1}
		def, err := feeds.Parse([]byte(definition))
		if err != nil {
			t.Fatal(err)
		}
		node.Meta = feeds.NewStored(def, "palette").JSON()
		return node
	}
	reader.feeds = map[int64]*entities.AnahitaNode{
		30: shared(30, constants.AnahitaAccessPublic, `{"sources":{"following":true}}`),
		31: shared(31, "followers", `{"sources":{"following":true}}`),
		32: shared(32, constants.AnahitaAccessPublic, `{"filters":{"near":{"live":true,"radius_km":10}}}`),
	}
	reader.custom = []*entities.AnahitaNode{note(43, constants.AnahitaAccessPublic, reader.people["ana"])}

	doc := feedOf(t, get(s, "/feeds/30-arts-design.rss").Body.String())
	if doc.Channel.Title != "Arts & Design" || len(doc.Channel.Items) != 1 || reader.customOwner != 1 ||
		!reader.customDef.Sources.Following {
		t.Errorf("the feed: %+v, asked %+v as %d", doc.Channel, reader.customDef, reader.customOwner)
	}
	for _, address := range []string{"/feeds/31.rss", "/feeds/32.rss"} {
		s.keptFeeds = nil
		if rec := get(s, address); rec.Code != http.StatusNotFound {
			t.Errorf("%s answered %d", address, rec.Code)
		}
	}
	if page := get(s, "/feeds/30").Body.String(); !strings.Contains(page, `href="https://www.example.org/feeds/30-arts-design.rss"`) {
		t.Errorf("the feed's page names no feed:\n%s", page)
	}
	if page := get(s, "/feeds/32").Body.String(); strings.Contains(page, `rel="alternate"`) {
		t.Errorf("a feed of what is near names a feed:\n%s", page)
	}
}

// THE RULE THIS GUARDS (the user, 2026-12-19, anahita-web row 226): an
// album's item lists every picture or recording as Media RSS, each with
// what it shows or its name, each at an address that asks each time
// whether it may be seen; its enclosure stays the first.
func TestAnAlbumsItemListsEveryPictureAndRecording(t *testing.T) {
	s, reader := newServer(t)
	anasPosts(s, reader)
	posts := reader.posts[reader.people["ana"].ID]
	photo, sound := posts[1], posts[5]
	reader.media = map[int64]*entities.AnahitaNode{photo.ID: photo}
	reader.pictures = map[int64][]*entities.PhotoFile{photo.ID: {
		{NodeID: photo.ID, Position: 1, Filename: "b.jpg", AltText: "The bridge at dusk"},
		{NodeID: photo.ID, Position: 0, Filename: "a.jpg", AltText: "Boats"},
	}}
	sound.Meta, _ = videos.AudioIntoMeta(nil, &videos.Audio{
		Key: "k/1.m4a", Bytes: 4096,
		Album: []videos.Recording{{Name: "Dawn", Key: "k/1.m4a", Bytes: 4096}, {Name: "Dusk", Key: "k/2.m4a", Bytes: 2048}},
	})

	body := get(s, "/@ana.rss").Body.String()
	for _, want := range []string{
		`<media:content url="https://www.example.org/_shell/image/post-21" type="image/jpeg" medium="image">`,
		`<media:description type="plain">Boats</media:description>`,
		`<media:content url="https://www.example.org/_shell/image/post-21-2" type="image/jpeg" medium="image">`,
		`<media:description type="plain">The bridge at dusk</media:description>`,
		`<media:content url="https://api.example.org/videos/25/files/audio-1.m4a" type="audio/mp4" medium="audio" fileSize="4096">`,
		`<media:title type="plain">Dawn</media:title>`,
		`<media:content url="https://api.example.org/videos/25/files/audio-2.m4a" type="audio/mp4" medium="audio" fileSize="2048">`,
		`<media:title type="plain">Dusk</media:title>`,
		`<enclosure url="https://api.example.org/videos/25/files/audio.m4a"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the feed lacks %s", want)
		}
	}
	if strings.Index(body, "post-21-2") < strings.Index(body, `<media:description type="plain">Boats`) {
		t.Error("the pictures are not in their order")
	}
}

// A picture after a post's first is given by its number, by the same rules
// as the post; one it has not is not.
func TestAPhotoPostsPicturesAreGivenByNumber(t *testing.T) {
	_, reader := newServer(t)
	ana := reader.people["ana"]
	photo := note(21, constants.AnahitaAccessPublic, ana)
	photo.Type = constants.NodeMediumPhotoEntityType
	photo.Service = "photo-service"
	reader.media = map[int64]*entities.AnahitaNode{photo.ID: photo}
	reader.pictures = map[int64][]*entities.PhotoFile{photo.ID: {
		{NodeID: photo.ID, Position: 0, Filename: "a.jpg"},
		{NodeID: photo.ID, Position: 1, Filename: "b.jpg"},
	}}

	subject := ResolveImage(reader, "post-21-2")
	if subject == nil || !strings.Contains(subject.ImageKey, "b") {
		t.Fatalf("the second picture: %+v", subject)
	}
	if subject := ResolveImage(reader, "post-21-3"); subject != nil && subject.ImageKey != "" {
		t.Errorf("a third it has not: %q", subject.ImageKey)
	}
	photo.Access = "followers"
	if subject := ResolveImage(reader, "post-21-2"); subject != nil && subject.ImageKey != "" {
		t.Errorf("of a post for followers: %q", subject.ImageKey)
	}
}
