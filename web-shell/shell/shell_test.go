package shell

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/feeds"
	"anahita-libs/policy"
	"anahita-libs/videos"
)

const index = `<!doctype html><html lang="en"><head><meta charset="utf-8"/>
<title>The Allotment</title><meta property="og:title" content="The Allotment"/>
<meta name="description" content="Growers &amp; friends"/><meta property="og:description" content="Growers &amp; friends"/>
<meta property="og:image" content="/statics/media/ogimage.jpg"/>
<script defer="defer" src="/static/js/main.abc.js"></script></head><body><div id="root"></div></body></html>`

type fakeReader struct {
	people map[string]*entities.AnahitaNode
	actors map[int64]*entities.AnahitaNode
	media  map[int64]*entities.AnahitaNode
	feeds  map[int64]*entities.AnahitaNode
	// A profile's newest posts, for its RSS feed.
	posts map[int64][]*entities.AnahitaNode
	// What a custom feed's definition selects, and what it was asked.
	custom      []*entities.AnahitaNode
	customDef   *feeds.Definition
	customOwner int64
	locations   map[int64]*entities.AnahitaNode
	// A photo post's pictures, by post.
	pictures map[int64][]*entities.PhotoFile
	reads    int
}

func (f *fakeReader) Feed(id int64) (*entities.AnahitaNode, error) {
	f.reads++
	if node := f.feeds[id]; node != nil {
		return node, nil
	}
	return nil, errors.New("not found")
}

func (f *fakeReader) Posts(actorID int64, limit uint64) ([]*entities.AnahitaNode, error) {
	f.reads++
	return f.posts[actorID], nil
}

func (f *fakeReader) CustomPosts(def *feeds.Definition, ownerID int64, limit uint64) ([]*entities.AnahitaNode, error) {
	f.reads++
	f.customDef, f.customOwner = def, ownerID
	return f.custom, nil
}

func (f *fakeReader) PhotoFiles(postIDs []int64) ([]*entities.PhotoFile, error) {
	var files []*entities.PhotoFile
	for _, id := range postIDs {
		files = append(files, f.pictures[id]...)
	}
	return files, nil
}

func (f *fakeReader) Location(id int64) (*entities.AnahitaNode, error) {
	f.reads++
	if node := f.locations[id]; node != nil {
		return node, nil
	}
	return nil, errors.New("not found")
}

func (f *fakeReader) Person(alias string) (*entities.AnahitaNode, error) {
	f.reads++
	return f.people[alias], nil
}

func (f *fakeReader) Actor(id int64, nodeType string) (*entities.AnahitaNode, error) {
	f.reads++
	if node := f.actors[id]; node != nil && node.Type == nodeType {
		return node, nil
	}
	return nil, nil
}

func (f *fakeReader) ActorByAlias(alias, nodeType string) (*entities.AnahitaNode, error) {
	if nodeType == constants.NodeActorPersonEntityType {
		return f.Person(alias)
	}
	f.reads++
	for _, node := range f.actors {
		if node.Alias == alias && node.Type == nodeType {
			return node, nil
		}
	}
	return nil, errors.New("not found")
}

func (f *fakeReader) Medium(id int64) (*entities.AnahitaNode, error) {
	f.reads++
	if node := f.media[id]; node != nil {
		return node, nil
	}
	return nil, errors.New("not found")
}

type fakeSigner struct{}

func (fakeSigner) Sign(key string) (string, error) {
	return "https://storage.example/" + key + "?signed", nil
}

func person(id int64, access string) *entities.AnahitaNode {
	node := &entities.AnahitaNode{}
	node.ID = id
	node.Type = constants.NodeActorPersonEntityType
	node.Name = `Ana "the grower" <b>`
	node.Alias = "ana"
	node.Body = "I grow **beans** and [write about it](https://example.org)."
	node.Access = access
	node.Enabled = true
	node.SearchEngines = true
	node.Avatar = map[string]entities.AnahitaNodeImage{entities.AvatarSizeLarge: {Url: "avatars/ana_large.jpg"}}
	return node
}

func note(id int64, access string, owner *entities.AnahitaNode) *entities.AnahitaNode {
	node := &entities.AnahitaNode{}
	node.ID = id
	node.Type = "node.medium.text-service.note.v1"
	node.Body = "The heap is <script>alert(1)</script> warm today"
	node.Access = access
	node.Enabled = true
	node.Owner = owner
	node.Author = owner
	return node
}

func newServer(t *testing.T) (*Server, *fakeReader) {
	t.Helper()

	template, err := NewTemplate(index)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "static", "js"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"index.html":            index,
		"static/js/main.abc.js": "console.log(1)",
		"manifest.json":         "{}",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	secret := filepath.Join(filepath.Dir(dir), "secret.txt")
	_ = os.WriteFile(secret, []byte("not the app's"), 0o644)
	t.Cleanup(func() { _ = os.Remove(secret) })

	ana := person(1, constants.AnahitaAccessPublic)
	shy := person(2, "followers")
	shy.Alias = "shy"

	photo := note(13, constants.AnahitaAccessPublic, ana)
	photo.Type = constants.NodeMediumPhotoEntityType
	photo.Name = "Sunset"
	photo.Portrait = map[string]entities.AnahitaNodeImage{entities.PortraitSizeLarge: {Url: "photos/13_large.jpg"}}

	reply := note(15, constants.AnahitaAccessPublic, ana)
	reply.RootID = 11

	gone := note(16, constants.AnahitaAccessPublic, ana)
	now := time.Now()
	gone.DeletedAt = &now

	reader := &fakeReader{
		people: map[string]*entities.AnahitaNode{"ana": ana, "shy": shy},
		actors: map[int64]*entities.AnahitaNode{1: ana, 2: shy},
		media: map[int64]*entities.AnahitaNode{
			10: note(10, constants.AnahitaAccessPublic, ana),
			11: note(11, "followers", ana),
			12: note(12, constants.AnahitaAccessPublic, shy),
			13: photo,
			15: reply,
			16: gone,
		},
	}

	return &Server{
		Template:  template,
		Reader:    reader,
		Signer:    fakeSigner{},
		Dir:       dir,
		PublicURL: "https://www.example.org",
	}, reader
}

func get(s *Server, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestAPageSaysWhatItIsAbout(t *testing.T) {
	s, _ := newServer(t)

	page := get(s, "/people/ana").Body.String()
	for _, want := range []string{
		`<title>Ana &#34;the grower&#34; &lt;b&gt; - The Allotment</title>`,
		`<meta property="og:title" content="Ana &#34;the grower&#34; &lt;b&gt;"/>`,
		`<meta property="og:description" content="I grow beans and write about it."/>`,
		`<meta property="og:type" content="profile"/>`,
		// At her alias, however her page was reached.
		`<meta property="og:url" content="https://www.example.org/@ana"/>`,
		`<meta property="og:image" content="https://www.example.org/_shell/image/person-1"/>`,
		`<meta property="og:site_name" content="The Allotment"/>`,
		`<meta name="twitter:card" content="summary"/>`,
		`<link rel="canonical" href="https://www.example.org/@ana"/>`,
		`<script defer="defer" src="/static/js/main.abc.js"></script>`,
		`<div id="root"></div>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in\n%s", want, page)
		}
	}
	// The build's own tags are gone: each is said once.
	for _, once := range []string{"<title>", `property="og:title"`, `name="description"`, `property="og:image"`} {
		if strings.Count(page, once) != 1 {
			t.Errorf("%s is there %d times", once, strings.Count(page, once))
		}
	}

	// Her page at her alias says the same.
	if page := get(s, "/@ana").Body.String(); !strings.Contains(page, `content="profile"`) || !strings.Contains(page, `href="https://www.example.org/@ana"`) {
		t.Errorf("her page at /@ana:\n%s", page)
	}
	if page := get(s, "/@ana/photos").Body.String(); !strings.Contains(page, `content="profile"`) {
		t.Errorf("a tab of her page at /@ana is not described as her profile")
	}
	// Nobody at an alias: what the site says of itself.
	if page := get(s, "/@nobody").Body.String(); strings.Contains(page, `content="profile"`) {
		t.Errorf("an alias nobody has was described as a profile")
	}

	// A person's other tabs are about the same person.
	if page := get(s, "/people/ana/followers").Body.String(); !strings.Contains(page, `content="profile"`) {
		t.Errorf("a tab of a profile is not described as the profile")
	}

	photo := get(s, "/photos/13-sunset").Body.String()
	for _, want := range []string{
		`<title>Sunset - The Allotment</title>`,
		`<meta property="og:type" content="article"/>`,
		`<meta property="og:image" content="https://www.example.org/_shell/image/post-13"/>`,
		`<meta name="twitter:card" content="summary_large_image"/>`,
	} {
		if !strings.Contains(photo, want) {
			t.Errorf("missing %s in\n%s", want, photo)
		}
	}

	// Somebody's words are written as text, never as markup.
	note := get(s, "/notes/10").Body.String()
	if strings.Contains(note, "<script>alert") || !strings.Contains(note, `content="The heap is alert(1) warm today"`) {
		t.Errorf("a note's text was written as it came:\n%s", note)
	}
}

func TestSearchEnginesAreAskedNotToIndexWhenAProfileSaysNo(t *testing.T) {
	const noindex = `<meta name="robots" content="noindex"/>`

	s, _ := newServer(t)
	for _, path := range []string{"/@ana", "/notes/10"} {
		rec := get(s, path)
		if strings.Contains(rec.Body.String(), noindex) || rec.Header().Get("X-Robots-Tag") != "" {
			t.Errorf("%s asks not to be indexed, and she did not say so", path)
		}
	}

	// She says no: her profile and her posts ask not to be indexed, and
	// are still described, since who may see them is unchanged.
	s, reader := newServer(t)
	reader.actors[1].SearchEngines = false
	for _, path := range []string{"/@ana", "/people/ana", "/notes/10"} {
		rec := get(s, path)
		if !strings.Contains(rec.Body.String(), noindex) || rec.Header().Get("X-Robots-Tag") != "noindex" {
			t.Errorf("%s does not ask not to be indexed:\n%s", path, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `property="og:description"`) {
			t.Errorf("%s is no longer described", path)
		}
		if strings.Count(rec.Body.String(), `name="robots"`) != 1 {
			t.Errorf("%s says robots more than once", path)
		}
	}
}

func TestCopiesFromOtherServersAreNotIndexed(t *testing.T) {
	s, reader := newServer(t)

	remote := note(20, constants.AnahitaAccessPublic, reader.actors[1])
	remote.URI = "https://mastodon.example/statuses/1"
	reader.media[20] = remote

	// An event from another server, at an event's address here.
	reader.actors[30] = &entities.AnahitaNode{
		ID: 30, Type: constants.NodeActorActivityPubEventEntityType, Name: "Rocinante crew dinner",
		Access: constants.AnahitaAccessPublic, Enabled: true, URI: "https://friendica.example/objects/1",
	}

	for _, path := range []string{"/@ana@mastodon.example", "/notes/20", "/events/30"} {
		rec := get(s, path)
		if rec.Header().Get("X-Robots-Tag") != "noindex" || !strings.Contains(rec.Body.String(), `name="robots"`) {
			t.Errorf("%s, a copy from another server, may be indexed", path)
		}
	}
}

func TestWhatIsNotPublicIsNotDescribed(t *testing.T) {
	s, _ := newServer(t)

	for name, target := range map[string]string{
		"a profile for followers":              "/people/shy",
		"a note for followers":                 "/notes/11",
		"a public note on a private profile":   "/notes/12",
		"a reply under a note for followers":   "/notes/15",
		"a deleted note":                       "/notes/16",
		"a note that is not there":             "/notes/99",
		"a photo read as a note":               "/notes/13",
		"somebody's settings":                  "/people/ana/settings",
		"somebody's notifications":             "/people/ana/notifications",
		"the page that adds a person":          "/people/add",
		"home":                                 "/",
		"a page of the app with nothing in it": "/search?term=beans",
	} {
		page := get(s, target).Body.String()
		for _, want := range []string{
			`<title>The Allotment</title>`,
			`<meta property="og:description" content="Growers &amp; friends"/>`,
			`<meta property="og:image" content="https://www.example.org/statics/media/ogimage.jpg"/>`,
			`<meta property="og:type" content="website"/>`,
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: missing %s in\n%s", name, want, page)
			}
		}
		if strings.Contains(page, "Ana") || strings.Contains(page, "heap") || strings.Contains(page, "_shell/image") {
			t.Errorf("%s is described:\n%s", name, page)
		}
	}

	// Nor is its picture any easier to reach.
	for _, name := range []string{"person-2", "post-11", "post-12", "post-15", "post-16", "post-99", "person-1x", "person-1/x", ""} {
		if rec := get(s, ImagePath+name); rec.Code != http.StatusNotFound {
			t.Errorf("the picture %q answered %d, to %q", name, rec.Code, rec.Header().Get("Location"))
		}
	}
	if rec := get(s, ImagePath+"person-1"); rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://storage.example/avatars/ana_large.jpg?signed" {
		t.Errorf("a public profile's picture answered %d, to %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestASiteForMembersDescribesNothing(t *testing.T) {
	s, reader := newServer(t)
	defer policy.SetReadAccessForTest(policy.ReadRegistered)()

	page := get(s, "/people/ana").Body.String()
	if strings.Contains(page, "Ana") || !strings.Contains(page, `<title>The Allotment</title>`) {
		t.Errorf("a members' site described a profile:\n%s", page)
	}
	if rec := get(s, ImagePath+"person-1"); rec.Code != http.StatusNotFound {
		t.Errorf("a members' site sent a picture: %d", rec.Code)
	}
	if reader.reads != 0 {
		t.Errorf("%d reads were made", reader.reads)
	}
}

func TestAPageIsReadOnceAMinute(t *testing.T) {
	s, reader := newServer(t)
	now := time.Now()
	s.now = func() time.Time { return now }

	get(s, "/people/ana")
	get(s, "/people/ana")
	if reader.reads != 1 {
		t.Fatalf("read %d times for two askings", reader.reads)
	}

	// Made private since: said so within the minute.
	reader.people["ana"].Access = "followers"
	now = now.Add(keptFor + time.Second)
	if page := get(s, "/people/ana").Body.String(); strings.Contains(page, "Ana") {
		t.Errorf("still described after it was made private")
	}
}

func TestTheAppsFilesAreSentAsTheyAre(t *testing.T) {
	s, _ := newServer(t)

	script := get(s, "/static/js/main.abc.js")
	if script.Body.String() != "console.log(1)" || !strings.Contains(script.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("a script answered %q, kept %q", script.Body.String(), script.Header().Get("Cache-Control"))
	}
	if manifest := get(s, "/manifest.json"); manifest.Body.String() != "{}" || strings.Contains(manifest.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("the manifest answered %q, kept %q", manifest.Body.String(), manifest.Header().Get("Cache-Control"))
	}
	// A script that is not there is not the app.
	if missing := get(s, "/static/js/old.js"); missing.Code != http.StatusNotFound {
		t.Errorf("a missing script answered %d", missing.Code)
	}
	// index.html is never sent bare, and nothing outside the build is sent.
	for _, target := range []string{"/index.html", "/../secret.txt", "/static/../../secret.txt", "/%2e%2e/secret.txt"} {
		rec := get(s, target)
		if strings.Contains(rec.Body.String(), "not the app's") {
			t.Errorf("%s sent a file from outside the build", target)
		}
		if target == "/index.html" && !strings.Contains(rec.Body.String(), `property="og:url"`) {
			t.Errorf("index.html was sent without tags")
		}
	}

	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/people/ana", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("a POST answered %d", rec.Code)
	}
}

func TestTextIsMadePlainAndCut(t *testing.T) {
	if got := Plain("# Hello\n\n> **bold** and `code` and ![alt](x.png) [link](https://e.org) #beans", 200); got != "Hello bold and code and alt link #beans" {
		t.Errorf("got %q", got)
	}
	long := Plain(strings.Repeat("é", 300), 200)
	if len([]rune(long)) != 200 || !strings.HasSuffix(long, "…") {
		t.Errorf("cut to %d runes: %q", len([]rune(long)), long[len(long)-6:])
	}
	if _, err := NewTemplate("<html><body></body></html>"); err == nil {
		t.Errorf("a page with no head was taken")
	}
}

// The web app's host is where other servers come looking; what they look
// for is the API's to answer, and its answer is given from here, for not
// every server follows a redirect (roadmap row 73).
func TestWhatOtherServersLookForIsAnsweredByTheAPI(t *testing.T) {
	asked := []string{}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		switch r.URL.Path {
		case "/.well-known/webfinger":
			if r.URL.Query().Get("resource") != "acct:ana@example.org" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/jrd+json")
			_, _ = w.Write([]byte(`{"subject":"acct:ana@example.org"}`))
		case "/.well-known/nodeinfo":
			http.Redirect(w, r, "/nodeinfo/2.1", http.StatusFound)
		default:
			w.Header().Set("Content-Type", "application/xrd+xml")
			_, _ = w.Write([]byte("<XRD/>"))
		}
	}))
	defer api.Close()

	s, _ := newServer(t)
	s.APIURL = api.URL

	found := get(s, "/.well-known/webfinger?resource=acct:ana@example.org")
	if found.Code != http.StatusOK || found.Body.String() != `{"subject":"acct:ana@example.org"}` {
		t.Errorf("webfinger: %d %q", found.Code, found.Body.String())
	}
	if found.Header().Get("Content-Type") != "application/jrd+json" {
		t.Errorf("said to be %q", found.Header().Get("Content-Type"))
	}
	if found.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("a page on another site could not ask")
	}
	if asked[0] != "/.well-known/webfinger?resource=acct:ana@example.org" {
		t.Errorf("the API was asked %q", asked[0])
	}

	// Somebody not there is not there here either.
	if got := get(s, "/.well-known/webfinger?resource=acct:nobody@example.org"); got.Code != http.StatusNotFound {
		t.Errorf("nobody: %d", got.Code)
	}
	if got := get(s, "/.well-known/host-meta"); got.Code != http.StatusOK || got.Body.String() != "<XRD/>" {
		t.Errorf("host-meta: %d %q", got.Code, got.Body.String())
	}
	// A redirect the API answers with is passed on, not followed.
	if got := get(s, "/.well-known/nodeinfo"); got.Code != http.StatusFound || got.Header().Get("Location") != "/nodeinfo/2.1" {
		t.Errorf("nodeinfo: %d to %q", got.Code, got.Header().Get("Location"))
	}

	// Nothing else under that name is asked of the API, and it is not a page.
	before := len(asked)
	get(s, "/.well-known/webfinger/../../people/ana")
	if len(asked) != before {
		t.Errorf("asked %q", asked[before:])
	}

	// An API that does not answer is said to be so.
	api.Close()
	if got := get(s, "/.well-known/host-meta"); got.Code != http.StatusBadGateway {
		t.Errorf("with the API down: %d", got.Code)
	}

	// With no API named, there is nobody to ask.
	s.APIURL = ""
	if got := get(s, "/.well-known/webfinger?resource=acct:ana@example.org"); got.Code != http.StatusNotFound {
		t.Errorf("with no API: %d", got.Code)
	}
}

// A video post, a GIF made into one among them, is shown where it is shared
// by its poster: its first picture.
func TestAVideoPostIsShownByItsPoster(t *testing.T) {
	s, reader := newServer(t)

	clip := note(21, constants.AnahitaAccessPublic, reader.people["ana"])
	clip.Type = videos.NodeType
	clip.Name = "Beans growing"
	clip.Meta, _ = videos.IntoMeta(nil, &videos.Video{
		Loop: true, Width: 320, Height: 240, Poster: "assets/v1/video-service/videos/1/abc/poster.jpg",
		Renditions: []videos.Rendition{{Height: 240, Width: 320, Key: "assets/v1/video-service/videos/1/abc/240.mp4"}},
	})
	reader.media[21] = clip

	page := get(s, "/videos/21").Body.String()
	for _, want := range []string{
		`<meta property="og:title" content="Beans growing"/>`,
		`<meta property="og:image" content="https://www.example.org/_shell/image/post-21"/>`,
		`<meta name="twitter:card" content="summary_large_image"/>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in\n%s", want, page)
		}
	}

	image := get(s, "/_shell/image/post-21")
	if location := image.Header().Get("Location"); !strings.Contains(location, "abc/poster.jpg") {
		t.Errorf("the picture leads to %q (%d)", location, image.Code)
	}
}

// An audio post is shown where it is shared by its listening card, drawn
// by video-service when it is first asked for (roadmap row 184 of
// anahita-web).
func TestAnAudioPostIsShownByItsListeningCard(t *testing.T) {
	s, reader := newServer(t)
	s.APIURL = "https://api.example.org"

	sound := note(22, constants.AnahitaAccessPublic, reader.people["ana"])
	sound.Type = videos.AudioNodeType
	sound.Name = "Morning on Ceres"
	sound.Meta, _ = videos.AudioIntoMeta(nil, &videos.Audio{
		Duration: 20, Key: "assets/v1/video-service/videos/1/abc/audio.m4a",
	})
	reader.media[22] = sound

	page := get(s, "/audio/22").Body.String()
	for _, want := range []string{
		`<meta property="og:image" content="https://api.example.org/videos/22/files/card.jpg"/>`,
		`<meta name="twitter:card" content="summary_large_image"/>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in\n%s", want, page)
		}
	}
}

func TestAPostWithAWarningShowsNothingOfItself(t *testing.T) {
	s, reader := newServer(t)

	photo := reader.media[13]
	photo.Warning = entities.WarningOther
	photo.WarningText = "Spoilers: the last season"
	photo.Body = "Who lives, who dies"

	page := get(s, "/photos/13").Body.String()
	for _, want := range []string{
		`<meta property="og:description" content="Content warning: Spoilers: the last season"/>`,
		`<meta property="og:image" content="https://www.example.org/statics/media/ogimage.jpg"/>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in\n%s", want, page)
		}
	}
	if strings.Contains(page, "Who lives") || strings.Contains(page, "post-13") {
		t.Errorf("the post shows itself in\n%s", page)
	}

	if image := get(s, "/_shell/image/post-13"); image.Header().Get("Location") != "" && strings.Contains(image.Header().Get("Location"), "13_large") {
		t.Errorf("its picture is still served: %q", image.Header().Get("Location"))
	}
}

// An article is shown by its cover, large, where its link is shared
// (roadmap row 180).
func TestAnArticleIsShownByItsCover(t *testing.T) {
	s, reader := newServer(t)

	article := note(22, constants.AnahitaAccessPublic, reader.people["ana"])
	article.Type = constants.NodeMediumArticleEntityType
	article.Name = "Rest in peace, coffee grinder"
	article.CoverFilename = "grinder.jpg"
	_, _ = article.GetCovers()
	reader.media[22] = article

	page := get(s, "/articles/22").Body.String()
	for _, want := range []string{
		`<meta property="og:image" content="https://www.example.org/_shell/image/post-22"/>`,
		`<meta name="twitter:card" content="summary_large_image"/>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in\n%s", want, page)
		}
	}
	if location := get(s, "/_shell/image/post-22").Header().Get("Location"); !strings.Contains(location, "covers/article/22/grinder_large.jpg") {
		t.Errorf("the article's picture leads to %q", location)
	}
}

// An article with no cover is shown by the first photo it shows that
// anybody may see; with none, by its author's profile photo, small; and
// with neither, by the server's picture.
func TestAPostWithNoPictureOfItsOwn(t *testing.T) {
	s, reader := newServer(t)
	ana := reader.people["ana"]

	hidden := note(23, "followers", ana)
	hidden.Type = constants.NodeMediumPhotoEntityType
	hidden.Portrait = map[string]entities.AnahitaNodeImage{entities.PortraitSizeLarge: {Url: "photos/23_large.jpg"}}
	reader.media[23] = hidden

	article := note(24, constants.AnahitaAccessPublic, ana)
	article.Type = constants.NodeMediumArticleEntityType
	article.Name = "The Roci's galley"
	article.Body = "What we cook between burns.\n\nhttp://localhost:3000/photos/23\n\n<http://localhost:3000/photos/13-sunset>\n"
	reader.media[24] = article

	page := get(s, "/articles/24").Body.String()
	for _, want := range []string{
		`<meta property="og:image" content="https://www.example.org/_shell/image/post-24"/>`,
		`<meta name="twitter:card" content="summary_large_image"/>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in\n%s", want, page)
		}
	}
	if location := get(s, "/_shell/image/post-24").Header().Get("Location"); !strings.Contains(location, "photos/13_large.jpg") {
		t.Errorf("the article's picture leads to %q, not the first photo anybody may see", location)
	}

	// A note with nothing to show: its author's profile photo, small.
	page = get(s, "/notes/10").Body.String()
	for _, want := range []string{
		`<meta property="og:image" content="https://www.example.org/_shell/image/post-10"/>`,
		`<meta name="twitter:card" content="summary"/>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in\n%s", want, page)
		}
	}
	if location := get(s, "/_shell/image/post-10").Header().Get("Location"); !strings.Contains(location, "avatars/ana_large.jpg") {
		t.Errorf("the note's picture leads to %q", location)
	}

	// An author with no profile photo: the server's picture. A page is
	// kept a while, so it is asked of a server that has not described it.
	s, reader = newServer(t)
	reader.people["ana"].Avatar = nil
	page = get(s, "/notes/10").Body.String()
	if !strings.Contains(page, `<meta property="og:image" content="https://www.example.org/statics/media/ogimage.jpg"/>`) {
		t.Errorf("a note whose author has no photo is not shown by the server's picture:\n%s", page)
	}
}

// A public feed of a public profile is described at its readable address,
// however it was reached; one shared with fewer is not (roadmap row 176).
func TestAFeedIsDescribedAtItsReadableAddress(t *testing.T) {
	s, reader := newServer(t)

	feed := func(id int64, access string) *entities.AnahitaNode {
		node := &entities.AnahitaNode{}
		node.ID = id
		node.Type = feeds.NodeType
		node.Name = "Arts & Design"
		node.Body = "Graphic design, interiors and architecture."
		node.Access = access
		node.Enabled = true
		node.OwnerID = 1
		return node
	}
	reader.feeds = map[int64]*entities.AnahitaNode{
		30: feed(30, constants.AnahitaAccessPublic),
		31: feed(31, "followers"),
	}

	for _, path := range []string{"/feeds/30", "/feeds/30-arts-design", "/feeds/30-an-old-name"} {
		page := get(s, path).Body.String()
		for _, want := range []string{
			`<meta property="og:title" content="Arts &amp; Design"/>`,
			`<meta property="og:description" content="Graphic design, interiors and architecture."/>`,
			`<link rel="canonical" href="https://www.example.org/feeds/30-arts-design"/>`,
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: missing %s", path, want)
			}
		}
	}
	if page := get(s, "/feeds/31-arts-design").Body.String(); strings.Contains(page, "Arts &amp; Design") {
		t.Errorf("a feed for followers is described to anybody")
	}
	if page := get(s, "/feeds/30/edit").Body.String(); strings.Contains(page, "Arts &amp; Design") {
		t.Errorf("a feed's edit page is described")
	}
}
