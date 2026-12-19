package cards

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// A page's card (roadmap row 227 of anahita-web): for a link to a page that
// is not a profile or a post, a hashtag's, a location's, a shared feed's or
// a directory page, in the layout of a server's own card: the page's icon
// in a circle on the left, its name large, a short rule, and one plain line
// saying what it is. In Material UI's neutrals, its `grey` palette, the same
// on every server.

// Page is what a page's card shows.
type Page struct {
	// The icon in its circle: a name icons knows, "hashtag", "people".
	Icon string
	// Its name, "#caturday", and the plain line under it, "Posts tagged
	// #caturday on banu.io".
	Title string
	Line  string
}

// Material UI's greys (@mui/material/colors, grey).
var (
	grey300 = color.RGBA{0xE0, 0xE0, 0xE0, 0xFF}
	grey500 = color.RGBA{0x9E, 0x9E, 0x9E, 0xFF}
	grey800 = color.RGBA{0x42, 0x42, 0x42, 0xFF}
	grey900 = color.RGBA{0x21, 0x21, 0x21, 0xFF}
)

// Where things are on a page's card, in pixels.
const (
	pageMargin = 80
	// The circle, and the icon in it, on the icons' 24-unit grid.
	pageCircle = 224
	pageIcon   = 120
	pageGap    = 56
	// The name: the most it is written at and the least it shrinks to.
	pageTitleSize    = 112
	pageTitleMinSize = 56
	// The rule under it, and the space round it.
	ruleWidth  = 72
	ruleHeight = 4
	ruleAbove  = 40
	ruleBelow  = 32
	// The plain line.
	pageLineSize    = 32
	pageLineMinSize = 22
)

// pageVersion is in every page card's name: a change to how they are drawn
// makes every one new.
const pageVersion = "1"

// ErrNotWritable is a page whose words the card's font has no letters for:
// it keeps the server's own card.
var ErrNotWritable = errors.New("cards: words the font cannot write")

// CanDraw says whether a page's card can be drawn: an icon it knows, and
// words in letters its font has.
func CanDraw(p Page) bool {
	return HasIcon(p.Icon) && strings.TrimSpace(p.Title) != "" && writable(p.Title) && writable(p.Line)
}

// PageKey is where a page's card is kept, in its folder: named by what is
// on it.
func (m *Maker) PageKey(folder string, p Page) string {
	return folder + "/" + pageName(p) + ".jpg"
}

func pageName(p Page) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{pageVersion, p.Icon, p.Title, p.Line}, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// EnsurePage is the key of a page's card, drawn and kept first if it is not
// there yet; the card before it in its folder goes.
func (m *Maker) EnsurePage(folder string, p Page) (string, error) {
	if m == nil || m.Files == nil {
		return "", ErrNoFiles
	}
	if !CanDraw(p) {
		return "", ErrNotWritable
	}
	key := m.PageKey(folder, p)
	if there, err := m.Files.Exists(key); err == nil && there {
		return key, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if there, err := m.Files.Exists(key); err == nil && there {
		return key, nil
	}

	card, err := DrawPage(p)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, card, &jpeg.Options{Quality: 88}); err != nil {
		return "", fmt.Errorf("cards: encoding: %w", err)
	}
	if err := m.Files.Add(key, out.Bytes(), "image/jpeg"); err != nil {
		return "", fmt.Errorf("cards: keeping %s: %w", key, err)
	}

	name := pageName(p)
	if before, err := m.Files.Read(pointer(folder)); err == nil {
		if old := strings.TrimSpace(string(before)); old != "" && old != name && isName(old) {
			_ = m.Files.Delete(folder + "/" + old + ".jpg")
		}
	}
	_ = m.Files.Add(pointer(folder), []byte(name), "text/plain")

	return key, nil
}

// DrawPage draws a page's card.
func DrawPage(p Page) (*image.RGBA, error) {
	ic, ok := icons[p.Icon]
	if !ok {
		return nil, fmt.Errorf("cards: no icon %q", p.Icon)
	}
	card := image.NewRGBA(image.Rect(0, 0, Width, Height))
	draw.Draw(card, card.Bounds(), image.NewUniform(grey800), image.Point{}, draw.Src)

	// The circle, and the icon white in it.
	centre := image.Point{X: pageMargin + pageCircle/2, Y: Height / 2}
	disc(card, centre, pageCircle/2, image.NewUniform(grey900))
	z := vector.NewRasterizer(Width, Height)
	scale := float32(pageIcon) / 24
	if err := drawIcon(z, ic, float32(centre.X-pageIcon/2), float32(centre.Y-pageIcon/2), scale); err != nil {
		return nil, fmt.Errorf("cards: icon %q: %w", p.Icon, err)
	}
	z.Draw(card, card.Bounds(), image.NewUniform(white), image.Point{})

	// The words, as one block in the card's middle: the name, the rule,
	// the plain line.
	left := pageMargin + pageCircle + pageGap
	room := Width - left - pageMargin
	block := pageTitleSize + ruleAbove + ruleHeight + ruleBelow + pageLineSize*13/10
	top := (Height - block) / 2
	// Roboto's capitals and ascenders reach about 0.75 of its size above the
	// line it sits on; the rest of its line is room under it.
	writeLeft(card, p.Title, pageTitleSize, pageTitleMinSize, room, left, top+pageTitleSize*80/100, white)
	ruleTop := top + pageTitleSize + ruleAbove
	draw.Draw(card, image.Rect(left, ruleTop, left+ruleWidth, ruleTop+ruleHeight), image.NewUniform(grey500), image.Point{}, draw.Src)
	lineTop := ruleTop + ruleHeight + ruleBelow
	writeLeft(card, p.Line, pageLineSize, pageLineMinSize, room, left, lineTop+pageLineSize*95/100, grey300)

	return card, nil
}

// writeLeft writes words from x, their baseline at y: at size, or smaller,
// down to least, until they fit in room.
func writeLeft(dst draw.Image, words string, size, least, room, x, y int, colour color.Color) {
	f, err := parsed()
	if err != nil || words == "" {
		return
	}
	for s := size; s >= least; s -= 2 {
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(s), DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			return
		}
		d := &font.Drawer{Dst: dst, Src: image.NewUniform(colour), Face: face}
		if d.MeasureString(words).Ceil() > room && s-2 >= least {
			_ = face.Close()
			continue
		}
		d.Dot = fixed.P(x, y)
		d.DrawString(words)
		_ = face.Close()
		return
	}
}
