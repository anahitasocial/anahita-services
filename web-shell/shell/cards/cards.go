// Package cards draws a profile's link card (roadmap row 172 of
// anahita-web): 1200 × 630, its cover photo across the top, its profile
// photo in a circle over the cover's lower edge, and its handle under it,
// on the theme's dark page (index.html's anahita-dark-page, #303030 unless
// the theme says otherwise), as the app looks in dark mode. Where there is
// no cover, the card is the dark page alone, the photo and the handle in
// its middle.
//
// Only the handle is written, which is Latin (a username is a–z, 0–9, - and
// _), so that one small font draws every card; the name, in any script, is
// in the preview's title, which the reader's device draws.
//
// A card is drawn once and kept in storage, named by what is on it: a new
// photo, cover, handle or ground is a new name, so a new address, which
// link previews fetch again. The one before is deleted, so that a profile
// keeps one card.
package cards

import (
	"anahita-libs/focal"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// The card's size, the shape link previews show best.
const (
	Width  = 1200
	Height = 630
)

// Where things are on it, in pixels.
const (
	// The top band, the cover's.
	band = 360
	// The profile photo's circle, and the ring of the card's white around
	// it where it overlaps the band.
	photo = 240
	ring  = 8
	// The handle: the most it is written at, the least it may shrink to,
	// and the room it has across.
	handleSize    = 48
	handleMinSize = 24
	handleRoom    = Width - 2*48
	// The gap from the circle to the handle's top.
	handleGap = 32
	// The initials in a circle with no photo.
	initialsSize = 96
)

// version is in every card's name: a change to how cards are drawn makes
// every one new.
const version = "1"

var (
	white = color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
	// Anahita's ink, the app's text.
	ink = color.RGBA{0x1F, 0x23, 0x28, 0xFF}
	// Material UI's Avatar, where it has no picture and draws the initials.
	initialsGround = color.RGBA{0xBD, 0xBD, 0xBD, 0xFF}
)

// textOn is the colour words are written in on a ground: ink on a light
// one, white on a dark one.
func textOn(ground color.Color) color.Color {
	r, g, b, _ := ground.RGBA()
	if (299*r+587*g+114*b)/1000 > 0x7FFF {
		return ink
	}
	return white
}

// Roboto Medium, its Latin letters only, under the SIL Open Font License
// (fonts/OFL.txt): the same file the sign-in pages send, made a TrueType.
//
//go:embed fonts/Roboto-Medium-Latin.ttf
var robotoMedium []byte

var parsed = sync.OnceValues(func() (*opentype.Font, error) {
	return opentype.Parse(robotoMedium)
})

// Profile is what a card shows.
type Profile struct {
	// "@ana@example.org".
	Handle string
	// Its name, for the initials where it has no photo.
	Name string
	// The storage keys of its profile photo and its cover, "" for none.
	PhotoKey string
	CoverKey string
	// Where the subject of each is, as kept (anahita-libs/focal): each is
	// cut around it (roadmap row 136 of anahita-web).
	PhotoFocalPoint string
	CoverFocalPoint string
}

// Files is the storage cards are read from and kept in, file-grpc-service.
type Files interface {
	Read(key string) ([]byte, error)
	Exists(key string) (bool, error)
	Add(key string, content []byte, mimetype string) error
	Delete(key string) error
}

// Maker draws cards and keeps them.
type Maker struct {
	Files Files
	// The card's ground, the theme's dark page, "#303030"; "" is that.
	Ground string

	mu sync.Mutex
}

// ErrNoFiles is a Maker with nowhere to keep a card.
var ErrNoFiles = errors.New("cards: no storage")

// Key is where a profile's card is kept, in its folder: named by what is
// on it.
func (m *Maker) Key(folder string, p Profile) string {
	return folder + "/" + m.name(p) + ".jpg"
}

func (m *Maker) name(p Profile) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		version, p.Handle, p.PhotoKey, p.CoverKey, m.ground(), Initials(p.Name, p.Handle),
		p.PhotoFocalPoint, p.CoverFocalPoint,
	}, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// pointer is the file in a profile's folder that names its card, so that
// the one before can be deleted when a new one is drawn.
func pointer(folder string) string {
	return folder + "/current"
}

// Ensure is the key of a profile's card, drawn and kept first if it is not
// there yet.
func (m *Maker) Ensure(folder string, p Profile) (string, error) {
	if m == nil || m.Files == nil {
		return "", ErrNoFiles
	}
	key := m.Key(folder, p)
	if there, err := m.Files.Exists(key); err == nil && there {
		return key, nil
	}

	// One card at a time: two crawlers asking at once draw it once.
	m.mu.Lock()
	defer m.mu.Unlock()
	if there, err := m.Files.Exists(key); err == nil && there {
		return key, nil
	}

	card := Draw(p, m.picture(p.PhotoKey), m.picture(p.CoverKey), parseColour(m.ground()))
	var out bytes.Buffer
	if err := jpeg.Encode(&out, card, &jpeg.Options{Quality: 88}); err != nil {
		return "", fmt.Errorf("cards: encoding: %w", err)
	}
	if err := m.Files.Add(key, out.Bytes(), "image/jpeg"); err != nil {
		return "", fmt.Errorf("cards: keeping %s: %w", key, err)
	}

	// The card before it goes, and this one is named as the profile's.
	name := m.name(p)
	if before, err := m.Files.Read(pointer(folder)); err == nil {
		if old := strings.TrimSpace(string(before)); old != "" && old != name && isName(old) {
			_ = m.Files.Delete(folder + "/" + old + ".jpg")
		}
	}
	_ = m.Files.Add(pointer(folder), []byte(name), "text/plain")

	return key, nil
}

// DarkPage is the app's own dark page (anahita-web styles/neutrals.js),
// for a build that does not say its theme's.
const DarkPage = "#303030"

func (m *Maker) ground() string {
	if ValidColour(m.Ground) {
		return m.Ground
	}
	return DarkPage
}

// isName says whether a pointer's words are a card's name, so that nothing
// else in the folder is deleted by it.
func isName(s string) bool {
	if len(s) != 16 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// picture is a stored picture, or nil where there is none or it cannot be
// read: the card is drawn without it.
func (m *Maker) picture(key string) image.Image {
	if key == "" {
		return nil
	}
	content, err := m.Files.Read(key)
	if err != nil || len(content) == 0 {
		return nil
	}
	decoded, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil
	}
	return decoded
}

// parseColour is a hex colour, #RGB or #RRGGBB, or nil.
func parseColour(hexColour string) color.Color {
	s := strings.TrimPrefix(strings.TrimSpace(hexColour), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return nil
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return nil
	}
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xFF}
}

// ValidColour says whether a colour is one a card can be drawn with.
func ValidColour(hexColour string) bool {
	return strings.HasPrefix(strings.TrimSpace(hexColour), "#") && parseColour(hexColour) != nil
}

// Draw draws a card on its ground, white where it is nil. photo and cover
// may be nil.
func Draw(p Profile, photoPicture, cover image.Image, ground color.Color) *image.RGBA {
	if ground == nil {
		ground = white
	}
	card := image.NewRGBA(image.Rect(0, 0, Width, Height))
	draw.Draw(card, card.Bounds(), image.NewUniform(ground), image.Point{}, draw.Src)

	hasBand := cover != nil
	// The circle's middle: on the band's lower edge, or, on a white card,
	// a little above the card's middle, with the handle under it.
	centreY := band
	if !hasBand {
		centreY = (Height-(photo+handleGap+handleSize))/2 + photo/2
	}
	centre := image.Point{X: Width / 2, Y: centreY}

	if hasBand {
		fill(card, image.Rect(0, 0, Width, band), cover, focal.Parse(p.CoverFocalPoint))
	}

	// The ring of the ground, then the photo or the initials in it.
	disc(card, centre, photo/2+ring, image.NewUniform(ground))
	face := image.NewRGBA(image.Rect(0, 0, photo, photo))
	if photoPicture != nil {
		fill(face, face.Bounds(), photoPicture, focal.Parse(p.PhotoFocalPoint))
	} else {
		draw.Draw(face, face.Bounds(), image.NewUniform(initialsGround), image.Point{}, draw.Src)
		// Roboto's capitals are 0.71 of its size: their middle on the circle's.
		writeCentred(face, Initials(p.Name, p.Handle), initialsSize, initialsSize, photo, photo/2+initialsSize*71/200, white)
	}
	discOf(card, centre, photo/2, face)

	// The handle, under the circle, shrunk to fit.
	top := centre.Y + photo/2 + handleGap
	writeCentred(card, p.Handle, handleSize, handleMinSize, handleRoom, top+handleSize*3/4, textOn(ground))

	return card
}

// fill draws a picture over a rectangle, scaled to cover it and cut around
// its focal point, as the web app's object-position places it: the point's
// share of the way across the picture is that of the window's way across
// what is left over.
func fill(dst draw.Image, r image.Rectangle, src image.Image, at focal.Point) {
	sb := src.Bounds()
	scale := math.Max(float64(r.Dx())/float64(sb.Dx()), float64(r.Dy())/float64(sb.Dy()))
	w := int(math.Round(float64(r.Dx()) / scale))
	h := int(math.Round(float64(r.Dy()) / scale))
	x := sb.Min.X + int(math.Round(float64(sb.Dx()-w)*(1+at.X)/2))
	y := sb.Min.Y + int(math.Round(float64(sb.Dy()-h)*(1-at.Y)/2))
	xdraw.CatmullRom.Scale(dst, r, src, image.Rect(x, y, x+w, y+h), draw.Src, nil)
}

// disc draws a circle of a colour, its edge smoothed.
func disc(dst draw.Image, centre image.Point, radius int, src image.Image) {
	r := image.Rect(centre.X-radius, centre.Y-radius, centre.X+radius, centre.Y+radius)
	draw.DrawMask(dst, r, src, image.Point{}, circle{radius: radius}, image.Point{}, draw.Over)
}

// discOf draws a square picture as a circle, its edge smoothed.
func discOf(dst draw.Image, centre image.Point, radius int, src image.Image) {
	r := image.Rect(centre.X-radius, centre.Y-radius, centre.X+radius, centre.Y+radius)
	draw.DrawMask(dst, r, src, src.Bounds().Min, circle{radius: radius}, image.Point{}, draw.Over)
}

// circle is a mask: opaque inside a circle filling a square of twice its
// radius, and part-way at its edge, so that the edge is smooth.
type circle struct{ radius int }

func (c circle) ColorModel() color.Model { return color.AlphaModel }
func (c circle) Bounds() image.Rectangle {
	return image.Rect(0, 0, 2*c.radius, 2*c.radius)
}
func (c circle) At(x, y int) color.Color {
	dx := float64(x) + 0.5 - float64(c.radius)
	dy := float64(y) + 0.5 - float64(c.radius)
	inside := float64(c.radius) - math.Sqrt(dx*dx+dy*dy) + 0.5
	switch {
	case inside >= 1:
		return color.Alpha{0xFF}
	case inside <= 0:
		return color.Alpha{0}
	}
	return color.Alpha{uint8(inside * 0xFF)}
}

// writeCentred writes words across the middle of an image, their baseline
// at y: at size, or smaller, down to least, until they fit in room.
func writeCentred(dst draw.Image, words string, size, least, room, y int, colour color.Color) {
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
		width := d.MeasureString(words).Ceil()
		if width > room && s-2 >= least {
			_ = face.Close()
			continue
		}
		d.Dot = fixed.P((dst.Bounds().Dx()-width)/2+dst.Bounds().Min.X, y)
		d.DrawString(words)
		_ = face.Close()
		return
	}
}

// Initials are what a profile with no photo shows in its circle, as the web
// app makes them (src/utils/node.js, getActorInitials): the first letter of
// its name's first two words, or the first two of its one word, in
// capitals; letters and digits only. A name the font cannot write, in a
// script other than Latin, gives way to the handle's.
func Initials(name, handle string) string {
	if made := initialsOf(name); made != "" && writable(made) {
		return made
	}
	alias := strings.TrimPrefix(handle, "@")
	if at := strings.Index(alias, "@"); at >= 0 {
		alias = alias[:at]
	}
	return initialsOf(strings.NewReplacer("-", " ", "_", " ").Replace(alias))
}

func initialsOf(name string) string {
	words := [][]rune{}
	for _, word := range strings.Fields(name) {
		letters := []rune{}
		for _, r := range word {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				letters = append(letters, r)
			}
		}
		if len(letters) > 0 {
			words = append(words, letters)
		}
	}
	switch {
	case len(words) > 1:
		return strings.ToUpper(string([]rune{words[0][0], words[1][0]}))
	case len(words) == 1:
		end := min(2, len(words[0]))
		return strings.ToUpper(string(words[0][:end]))
	}
	return ""
}

// writable says whether the font has every letter of some words.
func writable(words string) bool {
	f, err := parsed()
	if err != nil {
		return false
	}
	var buf sfnt.Buffer
	for _, r := range words {
		index, err := f.GlyphIndex(&buf, r)
		if err != nil || index == 0 {
			return false
		}
	}
	return true
}
