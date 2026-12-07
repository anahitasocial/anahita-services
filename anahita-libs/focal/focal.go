// Package focal is where a picture's subject is, so that whatever cuts the
// picture to a shape of its own keeps it in view (roadmap row 136 of
// anahita-web, docs/photos.md, "Focal points").
//
// A point is two numbers, across and up, each from −1 to 1, the middle
// being 0, 0: Mastodon's focalPoint, which Pixelfed reads and sends too.
// Kept as text, "x,y", beside the picture's name ("" for the middle), and
// sent in the API as [x, y], left out for the middle.
package focal

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Point is where a picture's subject is. The zero Point is the middle.
type Point struct {
	// Across, from −1 (the left edge) to 1 (the right).
	X float64
	// Up, from −1 (the bottom) to 1 (the top).
	Y float64
}

// Middle is whether the point is the middle, as it is when none was set.
func (p Point) Middle() bool {
	return p.X == 0 && p.Y == 0
}

// round keeps two decimals, as Mastodon does: a hundredth of a picture is
// finer than a finger can point.
func round(v float64) float64 {
	return math.Round(v*100) / 100
}

// FromPair is the point of [x, y], as the API and other servers send it.
// ok is false for anything else: not two numbers, or one beyond −1 to 1.
// Nothing sent (nil) is the middle, and ok.
func FromPair(pair []float64) (Point, bool) {
	if len(pair) == 0 {
		return Point{}, true
	}
	if len(pair) != 2 {
		return Point{}, false
	}
	for _, v := range pair {
		if math.IsNaN(v) || v < -1 || v > 1 {
			return Point{}, false
		}
	}
	return Point{X: round(pair[0]), Y: round(pair[1])}, true
}

// Pair is the point as the API sends it: [x, y], nil for the middle.
func (p Point) Pair() []float64 {
	if p.Middle() {
		return nil
	}
	return []float64{p.X, p.Y}
}

// String is the point as it is kept: "x,y", "" for the middle.
func (p Point) String() string {
	if p.Middle() {
		return ""
	}
	return fmt.Sprintf("%s,%s",
		strconv.FormatFloat(p.X, 'f', -1, 64),
		strconv.FormatFloat(p.Y, 'f', -1, 64))
}

// Parse is the point kept as text. Anything that is not a point, "" among
// them, is the middle.
func Parse(kept string) Point {
	across, up, found := strings.Cut(kept, ",")
	if !found {
		return Point{}
	}
	x, errX := strconv.ParseFloat(strings.TrimSpace(across), 64)
	y, errY := strconv.ParseFloat(strings.TrimSpace(up), 64)
	if errX != nil || errY != nil {
		return Point{}
	}
	point, ok := FromPair([]float64{x, y})
	if !ok {
		return Point{}
	}
	return point
}
