package cards

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/image/vector"
)

// The icons a page's card holds in its circle (roadmap row 227 of
// anahita-web): the ones the app's menu gives each page, Google's Material
// Icons (Apache License 2.0), as @mui/icons-material draws them, on a 24 ×
// 24 grid. Each is its paths' data, filled, and its circles.
type icon struct {
	paths   []string
	circles [][3]float64
}

// The icons by the name a page asks for.
var icons = map[string]icon{
	// A hashtag: Tag.
	"hashtag": {paths: []string{"M20 10V8h-4V4h-2v4h-4V4H8v4H4v2h4v4H4v2h4v4h2v-4h4v4h2v-4h4v-2h-4v-4zm-6 4h-4v-4h4z"}},
	// A location: LocationOn.
	"location": {paths: []string{"M12 2C8.13 2 5 5.13 5 9c0 5.25 7 13 7 13s7-7.75 7-13c0-3.87-3.13-7-7-7m0 9.5c-1.38 0-2.5-1.12-2.5-2.5s1.12-2.5 2.5-2.5 2.5 1.12 2.5 2.5-1.12 2.5-2.5 2.5"}},
	// Explore: TravelExplore.
	"explore": {paths: []string{"M19.3 16.9c.4-.7.7-1.5.7-2.4 0-2.5-2-4.5-4.5-4.5S11 12 11 14.5s2 4.5 4.5 4.5c.9 0 1.7-.3 2.4-.7l3.2 3.2 1.4-1.4zm-3.8.1c-1.4 0-2.5-1.1-2.5-2.5s1.1-2.5 2.5-2.5 2.5 1.1 2.5 2.5-1.1 2.5-2.5 2.5M12 20v2C6.48 22 2 17.52 2 12S6.48 2 12 2c4.84 0 8.87 3.44 9.8 8h-2.07c-.64-2.46-2.4-4.47-4.73-5.41V5c0 1.1-.9 2-2 2h-2v2c0 .55-.45 1-1 1H8v2h2v3H9l-4.79-4.79C4.08 10.79 4 11.38 4 12c0 4.41 3.59 8 8 8"}},
	// Recommendations: Explore, the compass.
	"recommendations": {paths: []string{"M12 10.9c-.61 0-1.1.49-1.1 1.1s.49 1.1 1.1 1.1 1.1-.49 1.1-1.1-.49-1.1-1.1-1.1M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2m2.19 12.19L6 18l3.81-8.19L18 6z"}},
	// People.
	"people": {paths: []string{"M16 11c1.66 0 2.99-1.34 2.99-3S17.66 5 16 5s-3 1.34-3 3 1.34 3 3 3m-8 0c1.66 0 2.99-1.34 2.99-3S9.66 5 8 5 5 6.34 5 8s1.34 3 3 3m0 2c-2.33 0-7 1.17-7 3.5V19h14v-2.5c0-2.33-4.67-3.5-7-3.5m8 0c-.29 0-.62.02-.97.05 1.16.84 1.97 1.97 1.97 3.45V19h6v-2.5c0-2.33-4.67-3.5-7-3.5"}},
	// Groups: GroupWork.
	"groups": {paths: []string{"M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2M8 17.5c-1.38 0-2.5-1.12-2.5-2.5s1.12-2.5 2.5-2.5 2.5 1.12 2.5 2.5-1.12 2.5-2.5 2.5M9.5 8c0-1.38 1.12-2.5 2.5-2.5s2.5 1.12 2.5 2.5-1.12 2.5-2.5 2.5S9.5 9.38 9.5 8m6.5 9.5c-1.38 0-2.5-1.12-2.5-2.5s1.12-2.5 2.5-2.5 2.5 1.12 2.5 2.5-1.12 2.5-2.5 2.5"}},
	// Events: Event.
	"events": {paths: []string{"M17 12h-5v5h5zM16 1v2H8V1H6v2H5c-1.11 0-1.99.9-1.99 2L3 19c0 1.1.89 2 2 2h14c1.1 0 2-.9 2-2V5c0-1.1-.9-2-2-2h-1V1zm3 18H5V8h14z"}},
	// Channels: RssFeed.
	"channels": {
		paths:   []string{"M4 4.44v2.83c7.03 0 12.73 5.7 12.73 12.73h2.83c0-8.59-6.97-15.56-15.56-15.56m0 5.66v2.83c3.9 0 7.07 3.17 7.07 7.07h2.83c0-5.47-4.43-9.9-9.9-9.9"},
		circles: [][3]float64{{6.18, 17.82, 2.18}},
	},
	// Feeds: TuneOutlined, as the app's custom feeds have it.
	"feeds": {paths: []string{"M3 17v2h6v-2zM3 5v2h10V5zm10 16v-2h8v-2h-8v-2h-2v6zM7 9v2H3v2h4v2h2V9zm14 4v-2H11v2zm-6-4h2V7h4V5h-4V3h-2z"}},
}

// HasIcon says whether a page's card can hold this icon.
func HasIcon(name string) bool {
	_, ok := icons[name]
	return ok
}

// drawIcon traces an icon on a rasterizer: its 24 × 24 grid scaled by
// `scale` and moved to (x, y).
func drawIcon(z *vector.Rasterizer, ic icon, x, y, scale float32) error {
	at := func(px, py float64) (float32, float32) {
		return x + float32(px)*scale, y + float32(py)*scale
	}
	for _, data := range ic.paths {
		if err := tracePath(data, func(op byte, pts ...float64) {
			switch op {
			case 'M':
				z.MoveTo(at(pts[0], pts[1]))
			case 'L':
				z.LineTo(at(pts[0], pts[1]))
			case 'C':
				ax, ay := at(pts[0], pts[1])
				bx, by := at(pts[2], pts[3])
				cx, cy := at(pts[4], pts[5])
				z.CubeTo(ax, ay, bx, by, cx, cy)
			case 'Z':
				z.ClosePath()
			}
		}); err != nil {
			return err
		}
	}
	// A circle as four quarter curves.
	const k = 0.5522847498
	for _, c := range ic.circles {
		cx, cy, r := c[0], c[1], c[2]
		z.MoveTo(at(cx+r, cy))
		quarter := func(x1, y1, x2, y2, ex, ey float64) {
			ax, ay := at(x1, y1)
			bx, by := at(x2, y2)
			ex32, ey32 := at(ex, ey)
			z.CubeTo(ax, ay, bx, by, ex32, ey32)
		}
		quarter(cx+r, cy+k*r, cx+k*r, cy+r, cx, cy+r)
		quarter(cx-k*r, cy+r, cx-r, cy+k*r, cx-r, cy)
		quarter(cx-r, cy-k*r, cx-k*r, cy-r, cx, cy-r)
		quarter(cx+k*r, cy-r, cx+r, cy-k*r, cx+r, cy)
		z.ClosePath()
	}
	return nil
}

// tracePath reads SVG path data, the commands the icons use (M, L, H, V,
// C, S and Z, absolute and relative), and tells `do` each move, line,
// cubic curve and close, in absolute points.
func tracePath(data string, do func(op byte, pts ...float64)) error {
	tokens := tokenise(data)
	var (
		cmd                  byte
		x, y, startX, startY float64
		// The last curve's second control point, for S.
		lastCX, lastCY float64
		lastWasCurve   bool
	)
	i := 0
	number := func() (float64, error) {
		if i >= len(tokens) {
			return 0, fmt.Errorf("path ends early")
		}
		v, err := strconv.ParseFloat(tokens[i], 64)
		if err != nil {
			return 0, fmt.Errorf("not a number: %q", tokens[i])
		}
		i++
		return v, nil
	}
	numbers := func(n int) ([]float64, error) {
		out := make([]float64, n)
		for k := range out {
			v, err := number()
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	}
	for i < len(tokens) {
		if t := tokens[i]; len(t) == 1 && unicode.IsLetter(rune(t[0])) {
			cmd = t[0]
			i++
		} else if cmd == 0 {
			return fmt.Errorf("path starts with a number")
		}
		rel := cmd >= 'a' && cmd <= 'z'
		dx, dy := 0.0, 0.0
		if rel {
			dx, dy = x, y
		}
		curve := false
		switch cmd {
		case 'M', 'm':
			p, err := numbers(2)
			if err != nil {
				return err
			}
			x, y = p[0]+dx, p[1]+dy
			startX, startY = x, y
			do('M', x, y)
			// Pairs after a move are lines.
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L', 'l':
			p, err := numbers(2)
			if err != nil {
				return err
			}
			x, y = p[0]+dx, p[1]+dy
			do('L', x, y)
		case 'H', 'h':
			v, err := number()
			if err != nil {
				return err
			}
			x = v + dx
			do('L', x, y)
		case 'V', 'v':
			v, err := number()
			if err != nil {
				return err
			}
			y = v + dy
			do('L', x, y)
		case 'C', 'c':
			p, err := numbers(6)
			if err != nil {
				return err
			}
			do('C', p[0]+dx, p[1]+dy, p[2]+dx, p[3]+dy, p[4]+dx, p[5]+dy)
			lastCX, lastCY = p[2]+dx, p[3]+dy
			x, y = p[4]+dx, p[5]+dy
			curve = true
		case 'S', 's':
			p, err := numbers(4)
			if err != nil {
				return err
			}
			// The first control point mirrors the last curve's second.
			c1x, c1y := x, y
			if lastWasCurve {
				c1x, c1y = 2*x-lastCX, 2*y-lastCY
			}
			do('C', c1x, c1y, p[0]+dx, p[1]+dy, p[2]+dx, p[3]+dy)
			lastCX, lastCY = p[0]+dx, p[1]+dy
			x, y = p[2]+dx, p[3]+dy
			curve = true
		case 'Z', 'z':
			do('Z')
			x, y = startX, startY
		default:
			return fmt.Errorf("path command %q not read", string(cmd))
		}
		lastWasCurve = curve
	}
	return nil
}

// tokenise splits path data into commands and numbers: "-2.5-2" is two
// numbers, ".4.7" two as well.
func tokenise(data string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	dot := false
	for _, r := range data {
		switch {
		case unicode.IsLetter(r) && r != 'e':
			flush()
			out = append(out, string(r))
			dot = false
		case r == '-':
			flush()
			b.WriteRune(r)
			dot = false
		case r == '.':
			if dot {
				flush()
			}
			b.WriteRune(r)
			dot = true
		case unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			flush()
			dot = false
		}
	}
	flush()
	return out
}
