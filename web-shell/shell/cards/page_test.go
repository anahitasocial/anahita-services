package cards

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Path data is read into absolute moves, lines, curves and closes:
// relative ones added to where the pen is, lines after a move, H and V,
// and S mirroring the curve before it.
func TestTracePath(t *testing.T) {
	var got []string
	err := tracePath("M2 2h4v4H2zm8 0l2-2c1 1 2 1 3 0s2-1 3 0", func(op byte, pts ...float64) {
		parts := []string{string(op)}
		for _, p := range pts {
			parts = append(parts, strconv.FormatFloat(p, 'f', -1, 64))
		}
		got = append(got, strings.Join(parts, " "))
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"M 2 2", "L 6 2", "L 6 6", "L 2 6", "Z",
		"M 10 2", "L 12 0", "C 13 1 14 1 15 0", "C 16 -1 17 -1 18 0",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
	if err := tracePath("M2 2A1 1 0 0 0 3 3", func(byte, ...float64) {}); err == nil {
		t.Error("an arc was read, which no icon has")
	}
}

// "-2.5-2" is two numbers, ".4.7" two too.
func TestTokenise(t *testing.T) {
	if got := strings.Join(tokenise("c.4-.7.7-1.5-2.5-2"), " "); got != "c .4 -.7 .7 -1.5 -2.5 -2" {
		t.Fatalf("got %q", got)
	}
}

func near(a, b color.Color) bool {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	d := func(x, y uint32) bool { return (x>>8)-(y>>8) < 6 || (y>>8)-(x>>8) < 6 }
	return d(ar, br) && d(ag, bg) && d(ab, bb)
}

// THE RULE THIS GUARDS (the user, 2026-12-19, anahita-web row 227): a
// page's card is Material UI's greys, its icon white in a darker circle on
// the left, its name white, a grey rule, and its plain line light grey,
// every icon a page asks for drawn.
func TestAPagesCard(t *testing.T) {
	out := os.Getenv("CARDS_OUT")
	pages := []Page{
		{Icon: "hashtag", Title: "#caturday", Line: "Posts tagged #caturday on banu.io"},
		{Icon: "location", Title: "Vancouver", Line: "Posts from Vancouver on banu.io"},
		{Icon: "explore", Title: "Explore", Line: "What is new on banu.io"},
		{Icon: "recommendations", Title: "Recommendations", Line: "Suggestions on banu.io"},
		{Icon: "people", Title: "People", Line: "People on banu.io"},
		{Icon: "groups", Title: "Groups", Line: "Groups on banu.io"},
		{Icon: "events", Title: "Events", Line: "Events on banu.io"},
		{Icon: "channels", Title: "Channels", Line: "Channels on banu.io"},
		{Icon: "feeds", Title: "Arts & Design", Line: "A feed by Rastin Mehr on banu.io"},
	}
	for _, p := range pages {
		card, err := DrawPage(p)
		if err != nil {
			t.Fatalf("%s: %v", p.Icon, err)
		}
		if card.Bounds().Dx() != Width || card.Bounds().Dy() != Height {
			t.Fatalf("%s: %v", p.Icon, card.Bounds())
		}
		if !near(card.At(4, 4), grey800) {
			t.Errorf("%s: ground %v", p.Icon, card.At(4, 4))
		}
		// The circle's edge, inside it, is the darker grey.
		if !near(card.At(pageMargin+6, Height/2), grey900) {
			t.Errorf("%s: circle %v", p.Icon, card.At(pageMargin+6, Height/2))
		}
		// Something of the icon is white inside the circle.
		white := false
		for x := pageMargin + 40; x < pageMargin+pageCircle-40 && !white; x++ {
			for y := Height/2 - 60; y < Height/2+60; y++ {
				if r, g, b, _ := card.At(x, y).RGBA(); r>>8 > 240 && g>>8 > 240 && b>>8 > 240 {
					white = true
					break
				}
			}
		}
		if !white {
			t.Errorf("%s: no icon drawn", p.Icon)
		}
		if out != "" {
			f, err := os.Create(filepath.Join(out, p.Icon+".png"))
			if err == nil {
				_ = png.Encode(f, card)
				_ = f.Close()
			}
		}
	}
	if _, err := DrawPage(Page{Icon: "nothing", Title: "x"}); err == nil {
		t.Error("drew an icon it has not")
	}
}

// A page whose words the font cannot write keeps the server's own card.
func TestAPageNotWritableKeepsTheServersCard(t *testing.T) {
	if CanDraw(Page{Icon: "hashtag", Title: "#گربه", Line: "Posts tagged #گربه on banu.io"}) {
		t.Error("drew words the font has no letters for")
	}
	if !CanDraw(Page{Icon: "location", Title: "Montréal", Line: "Posts from Montréal on banu.io"}) {
		t.Error("refused Latin with accents")
	}
	m := &Maker{Files: &memory{files: map[string][]byte{}}}
	if _, err := m.EnsurePage("f", Page{Icon: "hashtag", Title: "#گربه", Line: "x"}); err != ErrNotWritable {
		t.Errorf("got %v", err)
	}
}
