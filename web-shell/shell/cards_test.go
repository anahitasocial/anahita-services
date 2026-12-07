package shell

import (
	"errors"
	"net/http"
	"strings"
	"testing"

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
