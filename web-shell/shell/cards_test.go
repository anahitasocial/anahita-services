package shell

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"webshell/shell/cards"
)

// Storage as file-grpc-service keeps it, in memory.
type memoryFiles map[string][]byte

func (m memoryFiles) Read(key string) ([]byte, error) {
	if content, ok := m[key]; ok {
		return content, nil
	}
	return nil, errors.New("not found")
}

func (m memoryFiles) Exists(key string) (bool, error) {
	_, ok := m[key]
	return ok, nil
}

func (m memoryFiles) Add(key string, content []byte, mimetype string) error {
	m[key] = content
	return nil
}

func (m memoryFiles) Delete(key string) error {
	delete(m, key)
	return nil
}

// A profile of this server is shown by its link card, wide, said to be its
// handle's; drawn the first time its picture is asked for (roadmap row 172
// of anahita-web).
func TestAProfileIsShownByItsCard(t *testing.T) {
	s, _ := newServer(t)
	files := memoryFiles{}
	s.Cards = &cards.Maker{Files: files}
	handle := "@ana@" + addresses.Domain

	page := get(s, "/@ana").Body.String()
	for _, want := range []string{
		`<meta property="og:image" content="https://www.example.org/_shell/image/person-1"/>`,
		`<meta property="og:image:alt" content="` + handle + `"/>`,
		`<meta name="twitter:card" content="summary_large_image"/>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in\n%s", want, page)
		}
	}

	rec := get(s, ImagePath+"person-1")
	location := rec.Header().Get("Location")
	if rec.Code != http.StatusFound || !strings.Contains(location, "assets/v1/web-shell/cards/person/1/") || !strings.HasSuffix(strings.Split(location, "?")[0], ".jpg") {
		t.Fatalf("the picture answered %d, to %q", rec.Code, location)
	}
	kept := 0
	for key := range files {
		if strings.HasSuffix(key, ".jpg") {
			kept++
		}
	}
	if kept != 1 {
		t.Errorf("%d cards kept", kept)
	}

	// A profile nobody may see has no card either.
	if rec := get(s, ImagePath+"person-2"); rec.Code != http.StatusNotFound {
		t.Errorf("a profile for followers answered %d", rec.Code)
	}
}

// A profile from another server is its own server's to show: its photo.
func TestAProfileFromElsewhereKeepsItsPhoto(t *testing.T) {
	s, reader := newServer(t)
	s.Cards = &cards.Maker{Files: memoryFiles{}}
	reader.people["ana"].URI = "https://mastodon.example/users/ana"

	page := get(s, "/@ana").Body.String()
	if !strings.Contains(page, `<meta name="twitter:card" content="summary"/>`) {
		t.Errorf("a profile from elsewhere is not shown small:\n%s", page)
	}
	if location := get(s, ImagePath+"person-1").Header().Get("Location"); !strings.Contains(location, "avatars/ana_large.jpg") {
		t.Errorf("its picture leads to %q", location)
	}
}

// The card's ground is the theme's dark page, as the build says it.
func TestTheTemplateSaysTheDarkPage(t *testing.T) {
	page, err := NewTemplate(strings.Replace(index, "<title>", `<meta name="anahita-dark-page" content="#2E2E2E" /><title>`, 1))
	if err != nil {
		t.Fatal(err)
	}
	if page.DarkPage != "#2E2E2E" {
		t.Errorf("the dark page is %q", page.DarkPage)
	}
	if without, _ := NewTemplate(index); without.DarkPage != "" {
		t.Errorf("a build that does not say it has %q", without.DarkPage)
	}
}

// THE RULE THIS GUARDS (the user, 2026-12-19, anahita-web row 227): a page
// that is not a profile or a post, a hashtag's, a location's, a shared
// feed's or a directory page, is shown by a card of its own, wide, its
// line naming the server; drawn the first time its picture is asked for.
// One whose words the card cannot write keeps the server's own card.
func TestAPageIsShownByItsCard(t *testing.T) {
	s, reader := newServer(t)
	files := memoryFiles{}
	s.Cards = &cards.Maker{Files: files}
	reader.locations = map[int64]*entities.AnahitaNode{12: {
		ID: 12, Type: constants.NodeBaseLocationEntityType, Enabled: true, Name: "Ceres Station",
	}}

	for path, want := range map[string][]string{
		"/hashtags/caturday": {
			`<meta property="og:image" content="https://www.example.org/_shell/image/hashtag-caturday"/>`,
			`<meta property="og:image:alt" content="#caturday"/>`,
			`<meta name="twitter:card" content="summary_large_image"/>`,
		},
		"/locations/12": {
			`<meta property="og:image" content="https://www.example.org/_shell/image/location-12"/>`,
		},
		"/people": {
			`<title>People - The Allotment</title>`,
			`<meta property="og:description" content="People on The Allotment"/>`,
			`<meta property="og:image" content="https://www.example.org/_shell/image/page-people"/>`,
		},
		"/explore": {
			`<meta property="og:image" content="https://www.example.org/_shell/image/page-explore"/>`,
		},
	} {
		page := get(s, path).Body.String()
		for _, each := range want {
			if !strings.Contains(page, each) {
				t.Errorf("%s: missing %s", path, each)
			}
		}
	}

	for name, folder := range map[string]string{
		"hashtag-caturday": "assets/v1/web-shell/cards/hashtags/",
		"location-12":      "assets/v1/web-shell/cards/locations/12/",
		"page-people":      "assets/v1/web-shell/cards/pages/people/",
	} {
		rec := get(s, ImagePath+name)
		location := rec.Header().Get("Location")
		if rec.Code != http.StatusFound || !strings.Contains(location, folder) {
			t.Errorf("%s answered %d, to %q", name, rec.Code, location)
		}
	}

	// In letters the card cannot write: the server's own card.
	page := get(s, "/hashtags/%DA%AF%D8%B1%D8%A8%D9%87").Body.String()
	if !strings.Contains(page, `content="https://www.example.org/statics/media/ogimage.jpg"`) {
		t.Errorf("a Persian hashtag's page:\n%s", page)
	}
	// A directory there is not, or a location nobody may see, nothing.
	if rec := get(s, ImagePath+"page-nothing"); rec.Code != http.StatusNotFound {
		t.Errorf("a directory there is not answered %d", rec.Code)
	}
	if rec := get(s, ImagePath+"location-99"); rec.Code != http.StatusNotFound {
		t.Errorf("a location there is not answered %d", rec.Code)
	}
}
