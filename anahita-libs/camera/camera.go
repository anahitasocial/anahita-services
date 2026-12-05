// Package camera is what a photo says of how it was taken: the camera and
// lens, the focal length and its 35 mm equivalent, aperture, shutter and
// ISO, whether the flash fired, and when (roadmap row 192 of anahita-web,
// docs/photos.md, "Camera details").
//
// These and nothing more. Where a photo was taken, a camera's
// serial number, its owner's name, the software it was edited with and the
// rest of what a file can carry are never read, from a file, from a
// browser or from another server.
//
// They come from three places, each as Tags, and are made CameraDetails
// by one function, FromTags, so that every one is held to the same rules:
//  1. the file itself, before photo-service writes it out again
//     (FromFile);
//  2. the browser, which reads them from the original before it draws a
//     photo again to send it smaller, which loses them;
//  3. another server, as `exifData` (activitypub-service).
package camera

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// CameraDetails are how a photo was taken, as they are kept, shown and sent.
// Each is left out when it is not known.
type CameraDetails struct {
	// Who made the camera, as people write it: "Fujifilm", not
	// "FUJIFILM".
	Make string `json:"make,omitempty"`
	// The camera, without its maker's name: "X-T5".
	Model string `json:"model,omitempty"`
	// The lens, as the camera names it.
	Lens string `json:"lens,omitempty"`
	// In millimetres, as the lens was set: 23, or 6.8 for a mobile's.
	FocalLength float64 `json:"focal_length,omitempty"`
	// The focal length a full-frame (35 mm film) camera would need for the
	// same view, in whole millimetres, as the camera worked it out: 35 for
	// a Fujifilm's 23. Only cameras write it, not a lens.
	FocalLength35 int `json:"focal_length_35mm,omitempty"`
	// The f-number: 2.8 is ƒ/2.8.
	Aperture float64 `json:"aperture,omitempty"`
	// How long the shutter was open, in seconds: "1/250", or "2" or
	// "0.5" for a second or more, or half of one.
	Shutter string `json:"shutter,omitempty"`
	ISO     int    `json:"iso,omitempty"`
	// Whether the flash fired.
	Flash *bool `json:"flash,omitempty"`
	// When it was taken, as the camera's clock said: "2026-11-28T16:42:10",
	// and its offset from UTC when the camera wrote one,
	// "2026-11-28T16:42:10-08:00".
	TakenAt string `json:"taken_at,omitempty"`
}

// Tags are a photo's EXIF, as read and not yet judged: what FromTags is
// given. The JSON names are what the browser sends (anahita-web,
// utils/photoCamera.js).
type Tags struct {
	Make  string `json:"make"`
	Model string `json:"model"`
	Lens  string `json:"lens"`
	// In millimetres.
	FocalLength float64 `json:"focal_length"`
	// EXIF's FocalLengthIn35mmFilm, in millimetres.
	FocalLength35 float64 `json:"focal_length_35mm"`
	FNumber       float64 `json:"f_number"`
	// In seconds.
	ExposureTime float64 `json:"exposure_time"`
	ISO          float64 `json:"iso"`
	// EXIF's Flash: its lowest bit says whether it fired. nil when not
	// known.
	Flash *int `json:"flash"`
	// EXIF's DateTimeOriginal, "2026:11:28 16:42:10".
	Taken string `json:"taken"`
	// EXIF's OffsetTimeOriginal, "-08:00".
	Offset string `json:"offset"`
}

// The longest a name is kept, in letters: a lens's names are long ("iPhone
// 15 Pro back triple camera 6.765mm f/1.78"), and none is longer than this.
const MaxText = 64

// FromTags is CameraDetails made from what was read, each held to what a real
// camera could say, or nil when nothing is left.
func FromTags(t Tags) *CameraDetails {
	d := &CameraDetails{
		Lens:          text(t.Lens),
		FocalLength:   within(t.FocalLength, 0.1, 5000),
		FocalLength35: int(math.Round(within(t.FocalLength35, 1, 5000))),
		Aperture:      within(t.FNumber, 0.5, 128),
		Shutter:       shutter(t.ExposureTime),
		ISO:           int(math.Round(within(t.ISO, 1, 10_000_000))),
		TakenAt:       takenAt(t.Taken, t.Offset),
	}
	d.Make, d.Model = cameraName(text(t.Make), text(t.Model))
	if t.Flash != nil && *t.Flash >= 0 {
		fired := *t.Flash&1 == 1
		d.Flash = &fired
	}
	if d.Empty() {
		return nil
	}
	return d
}

// Empty says whether it says nothing at all.
func (d *CameraDetails) Empty() bool {
	return d == nil || *d == CameraDetails{}
}

// Name is the camera as it is shown: "Fujifilm X-T5", or as much of it as
// is known.
func (d *CameraDetails) Name() string {
	if d == nil {
		return ""
	}
	return strings.TrimSpace(d.Make + " " + d.Model)
}

// JSON is how they are kept in a row: "" for none, which is kept as NULL.
func (d *CameraDetails) JSON() string {
	if d.Empty() {
		return ""
	}
	out, err := json.Marshal(d)
	if err != nil {
		return ""
	}
	return string(out)
}

// FromJSON is what JSON kept, or nil.
func FromJSON(kept string) *CameraDetails {
	if kept == "" {
		return nil
	}
	d := &CameraDetails{}
	if err := json.Unmarshal([]byte(kept), d); err != nil || d.Empty() {
		return nil
	}
	return d
}

// FromSent is what a client sent with an upload, as Tags in JSON, judged
// as any other; nil when there is nothing or it cannot be read.
func FromSent(sent string) *CameraDetails {
	if sent == "" || len(sent) > 4096 {
		return nil
	}
	var t Tags
	if err := json.Unmarshal([]byte(sent), &t); err != nil {
		return nil
	}
	return FromTags(t)
}

// text is a name trimmed, without what a camera pads its fields with, or ""
// when too long to be one.
func text(value string) string {
	value = strings.TrimSpace(strings.Trim(value, "\x00"))
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > MaxText {
		return ""
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	return value
}

// within is the value to one decimal, or 0 outside these bounds.
func within(value, low, high float64) float64 {
	if math.IsNaN(value) || value < low || value > high {
		return 0
	}
	return math.Round(value*10) / 10
}

// shutter is a time in seconds as photographers write it: "1/250" below a
// second, "2" or "0.5"… "1.3" from a third of one up.
func shutter(seconds float64) string {
	if math.IsNaN(seconds) || seconds <= 0 || seconds > 3600 {
		return ""
	}
	if seconds < 0.3 {
		denominator := math.Round(1 / seconds)
		if denominator < 1 || denominator > 1_000_000 {
			return ""
		}
		return fmt.Sprintf("1/%d", int(denominator))
	}
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.1f", seconds), "0"), ".")
}

var (
	exifTime = regexp.MustCompile(`^(\d{4}):(\d{2}):(\d{2}) (\d{2}):(\d{2}):(\d{2})`)
	offset   = regexp.MustCompile(`^[+-](\d{2}):(\d{2})$`)
)

// takenAt is EXIF's "2026:11:28 16:42:10" and "-08:00" as one time,
// "2026-11-28T16:42:10-08:00", or "" when it is not a real one. A camera
// whose clock was never set says 0000:00:00, or 1970.
func takenAt(taken, zone string) string {
	m := exifTime.FindStringSubmatch(strings.TrimSpace(taken))
	if m == nil {
		return ""
	}
	at := fmt.Sprintf("%s-%s-%sT%s:%s:%s", m[1], m[2], m[3], m[4], m[5], m[6])
	parsed, err := time.Parse("2006-01-02T15:04:05", at)
	if err != nil || parsed.Year() < 1971 || parsed.After(time.Now().AddDate(0, 0, 2)) {
		return ""
	}
	zone = strings.TrimSpace(zone)
	if z := offset.FindStringSubmatch(zone); z != nil && z[1] <= "14" && z[2] < "60" {
		at += zone
	}
	return at
}

// The makers whose names cameras write otherwise than people do, in
// capitals or as a company's whole name.
var makers = map[string]string{
	"FUJIFILM":                    "Fujifilm",
	"FUJI PHOTO FILM CO., LTD.":   "Fujifilm",
	"NIKON":                       "Nikon",
	"NIKON CORPORATION":           "Nikon",
	"CANON":                       "Canon",
	"SONY":                        "Sony",
	"OLYMPUS":                     "Olympus",
	"OLYMPUS IMAGING CORP.":       "Olympus",
	"OLYMPUS CORPORATION":         "Olympus",
	"OM DIGITAL SOLUTIONS":        "OM System",
	"PANASONIC":                   "Panasonic",
	"RICOH":                       "Ricoh",
	"RICOH IMAGING COMPANY, LTD.": "Ricoh",
	"PENTAX":                      "Pentax",
	"PENTAX CORPORATION":          "Pentax",
	"LEICA":                       "Leica",
	"LEICA CAMERA AG":             "Leica",
	"APPLE":                       "Apple",
	"SAMSUNG":                     "Samsung",
	"GOOGLE":                      "Google",
	"HUAWEI":                      "Huawei",
	"XIAOMI":                      "Xiaomi",
	"HASSELBLAD":                  "Hasselblad",
	"SIGMA":                       "Sigma",
	"DJI":                         "DJI",
	"GOPRO":                       "GoPro",
	"ONEPLUS":                     "OnePlus",
	"MOTOROLA":                    "Motorola",
	"KODAK":                       "Kodak",
	"EASTMAN KODAK COMPANY":       "Kodak",
	"KONICA MINOLTA":              "Konica Minolta",
	"MINOLTA CO., LTD.":           "Minolta",
	"PHASE ONE":                   "Phase One",
	"NOTHING":                     "Nothing",
}

// cameraName is the maker as people write it, and the model without the
// maker's name, which many cameras repeat: "Canon" and "Canon EOS R5" are
// Canon, "EOS R5"; "NIKON CORPORATION" and "NIKON Z 6" are Nikon, "Z 6".
func cameraName(make, model string) (string, string) {
	if known, ok := makers[strings.ToUpper(make)]; ok {
		make = known
	}
	prefixes := []string{make}
	if words := strings.Fields(make); len(words) > 1 {
		prefixes = append(prefixes, words[0])
	}
	for _, prefix := range prefixes {
		if prefix == "" {
			continue
		}
		if len(model) > len(prefix) && strings.EqualFold(model[:len(prefix)], prefix) && model[len(prefix)] == ' ' {
			model = strings.TrimSpace(model[len(prefix):])
			break
		}
	}
	if strings.EqualFold(model, make) {
		model = ""
	}
	return make, model
}
