package cards

import (
	"anahita-libs/focal"
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type memory struct {
	files map[string][]byte
	added []string
}

func (m *memory) Read(key string) ([]byte, error) {
	if content, ok := m.files[key]; ok {
		return content, nil
	}
	return nil, errors.New("not found")
}

func (m *memory) Exists(key string) (bool, error) {
	_, ok := m.files[key]
	return ok, nil
}

func (m *memory) Add(key string, content []byte, mimetype string) error {
	m.files[key] = content
	m.added = append(m.added, key)
	return nil
}

func (m *memory) Delete(key string) error {
	delete(m.files, key)
	return nil
}

// A picture of one colour, in a size, kept as a PNG.
func picture(w, h int, c color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, c)
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, img)
	return out.Bytes()
}

const folder = "assets/v1/web-shell/cards/person/1"

func TestACardIsDrawnOnceAndKept(t *testing.T) {
	files := &memory{files: map[string][]byte{
		"avatars/ana_large.jpg": picture(480, 480, color.RGBA{0x2E, 0x7D, 0x32, 0xFF}),
		"covers/ana_large.jpg":  picture(1600, 600, color.RGBA{0x15, 0x65, 0xC0, 0xFF}),
	}}
	m := &Maker{Files: files}
	ana := Profile{Handle: "@naomi@example.org", Name: "Naomi Nagata", PhotoKey: "avatars/ana_large.jpg", CoverKey: "covers/ana_large.jpg"}

	key, err := m.Ensure(folder, ana)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(key, folder+"/") || !strings.HasSuffix(key, ".jpg") {
		t.Fatalf("kept at %q", key)
	}
	card, err := jpeg.Decode(bytes.NewReader(files.files[key]))
	if err != nil {
		t.Fatal(err)
	}
	if card.Bounds().Dx() != Width || card.Bounds().Dy() != Height {
		t.Errorf("drawn %v", card.Bounds())
	}
	if string(files.files[folder+"/current"]) != strings.TrimSuffix(strings.TrimPrefix(key, folder+"/"), ".jpg") {
		t.Errorf("the folder names %q", files.files[folder+"/current"])
	}

	// Asked again, it is only found.
	added := len(files.added)
	if again, _ := m.Ensure(folder, ana); again != key || len(files.added) != added {
		t.Errorf("drawn again: %q, %d added", again, len(files.added)-added)
	}

	// A new photo is a new card, and the one before goes.
	files.files["avatars/ana_new_large.jpg"] = picture(480, 480, color.RGBA{0xC6, 0x28, 0x28, 0xFF})
	ana.PhotoKey = "avatars/ana_new_large.jpg"
	newer, err := m.Ensure(folder, ana)
	if err != nil || newer == key {
		t.Fatalf("a new photo kept the card: %q, %v", newer, err)
	}
	if _, there := files.files[key]; there {
		t.Errorf("the card before is still kept")
	}

	// So is a new handle, a new cover and a new ground.
	for name, change := range map[string]func(*Profile, *Maker){
		"handle": func(p *Profile, _ *Maker) { p.Handle = "@amos@example.org" },
		"cover":  func(p *Profile, _ *Maker) { p.CoverKey = "" },
		"ground": func(_ *Profile, m *Maker) { m.Ground = "#121212" },
	} {
		p, made := ana, &Maker{Files: files, Ground: m.Ground}
		change(&p, made)
		if made.Key(folder, p) == m.Key(folder, ana) {
			t.Errorf("a new %s is the same card", name)
		}
	}
}

func TestACardWithoutItsPicturesIsStillDrawn(t *testing.T) {
	files := &memory{files: map[string][]byte{}}
	m := &Maker{Files: files, Ground: "#2E2E2E"}
	key, err := m.Ensure(folder, Profile{Handle: "@moss@example.org", Name: "Maurice Moss", PhotoKey: "avatars/gone.jpg"})
	if err != nil || files.files[key] == nil {
		t.Fatalf("no card: %q, %v", key, err)
	}
}

func TestInitials(t *testing.T) {
	for _, c := range []struct{ name, handle, want string }{
		{"Naomi Nagata", "@naomi@example.org", "NN"},
		{"Jenkins", "@jen@example.org", "JE"},
		{"Alice (lab)", "@alice@example.org", "AL"},
		{"小林", "@kobayashi@example.org", "KO"},
		{"", "@roy-trenneman@example.org", "RT"},
	} {
		if got := Initials(c.name, c.handle); got != c.want {
			t.Errorf("Initials(%q, %q) = %q, want %q", c.name, c.handle, got, c.want)
		}
	}
}

func TestValidColour(t *testing.T) {
	for colour, want := range map[string]bool{
		"#1E4FA0": true, "#abc": true, "": false, "1E4FA0": false, "#12345": false, "#GGGGGG": false,
	} {
		if ValidColour(colour) != want {
			t.Errorf("ValidColour(%q) is %v", colour, !want)
		}
	}
}

// CARDS_OUT=dir go test ./shell/cards -run TestDrawToLook draws one card of
// each kind into dir, to be looked at.
func TestDrawToLook(t *testing.T) {
	out := os.Getenv("CARDS_OUT")
	if out == "" {
		t.Skip("CARDS_OUT not set")
	}
	decode := func(b []byte) image.Image { img, _, _ := image.Decode(bytes.NewReader(b)); return img }
	face := decode(picture(480, 480, color.RGBA{0x2E, 0x7D, 0x32, 0xFF}))
	cover := decode(picture(1600, 600, color.RGBA{0x15, 0x65, 0xC0, 0xFF}))
	if path := os.Getenv("CARDS_FACE"); path != "" {
		b, _ := os.ReadFile(path)
		face = decode(b)
	}
	ground := parseColour(DarkPage)
	if base := os.Getenv("CARDS_GROUND"); base != "" {
		ground = parseColour(base)
	}
	if path := os.Getenv("CARDS_COVER"); path != "" {
		b, _ := os.ReadFile(path)
		cover = decode(b)
	}
	for name, c := range map[string]struct {
		p           Profile
		face, cover image.Image
	}{
		"cover":    {Profile{Handle: "@naomi@banu.io", Name: "Naomi Nagata"}, face, cover},
		"photo":    {Profile{Handle: "@chrisjen@banu.io", Name: "Chrisjen Avasarala"}, face, nil},
		"initials": {Profile{Handle: "@moss@banu.io", Name: "Maurice Moss"}, nil, nil},
		"long":     {Profile{Handle: "@the-very-long-handle-of-somebody@a-long-server.example.org", Name: "Somebody"}, face, cover},
	} {
		var b bytes.Buffer
		_ = png.Encode(&b, Draw(c.p, c.face, c.cover, ground))
		if err := os.WriteFile(filepath.Join(out, name+".png"), b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A picture is cut around where its subject is (roadmap row 136 of
// anahita-web): a wide one, red on its left and blue on its right, cut to a
// square, shows the side its point is on.
func TestAPictureIsCutAroundItsFocalPoint(t *testing.T) {
	wide := image.NewRGBA(image.Rect(0, 0, 300, 100))
	for x := 0; x < 300; x++ {
		for y := 0; y < 100; y++ {
			c := color.RGBA{R: 255, A: 255}
			if x >= 150 {
				c = color.RGBA{B: 255, A: 255}
			}
			wide.Set(x, y, c)
		}
	}
	for _, tc := range []struct {
		at   focal.Point
		want string
	}{{focal.Point{X: -1}, "red"}, {focal.Point{X: 1}, "blue"}} {
		square := image.NewRGBA(image.Rect(0, 0, 50, 50))
		fill(square, square.Bounds(), wide, tc.at)
		r, _, b, _ := square.At(25, 25).RGBA()
		got := "red"
		if b > r {
			got = "blue"
		}
		if got != tc.want {
			t.Errorf("at %+v: the middle is %s", tc.at, got)
		}
	}
}
