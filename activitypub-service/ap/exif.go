package ap

import (
	"anahita-libs/camera"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// How a picture was taken, between servers (roadmap row 192 of
// anahita-web): `exifData` on each picture of a post, a list of
// PropertyValues named after EXIF's own tags, as Pixelfed sends them
// (FEP-ee3a). Mastodon reads none of it, and passes over it.
//
//	"exifData": [
//	  {"@type": "PropertyValue", "name": "Make", "value": "Fujifilm"},
//	  {"@type": "PropertyValue", "name": "FNumber", "value": "f/2.8"},
//	  …
//	]
//
// Only the details anahita-libs/camera keeps go, and only they are read;
// the rest of what a server sends is passed over.

// PropertyValue is one of them: an EXIF tag and its value, as text.
type PropertyValue struct {
	Type  string `json:"@type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// What a post's `@context` says the three words mean, as Pixelfed has it.
var exifContext = map[string]any{
	"exifData":      "http://schema.org/exifData",
	"PropertyValue": "http://schema.org/PropertyValue",
	"value":         "http://schema.org/value",
}

// ExifDataOf is how a picture was taken, as it is sent; nil for nothing.
func ExifDataOf(d *camera.CameraDetails) []PropertyValue {
	if d.Empty() {
		return nil
	}
	var out []PropertyValue
	add := func(name, value string) {
		if value != "" {
			out = append(out, PropertyValue{Type: "PropertyValue", Name: name, Value: value})
		}
	}
	add("Make", d.Make)
	add("Model", d.Model)
	add("LensModel", d.Lens)
	if d.FocalLength > 0 {
		add("FocalLength", decimal(d.FocalLength)+" mm")
	}
	// As EXIF writes it, and Vernissage: whole millimetres, no unit.
	// Pixelfed writes "35 mm"; both are read.
	if d.FocalLength35 > 0 {
		add("FocalLengthIn35mmFilm", strconv.Itoa(d.FocalLength35))
	}
	if d.Aperture > 0 {
		add("FNumber", "f/"+decimal(d.Aperture))
	}
	add("ExposureTime", d.Shutter)
	if d.ISO > 0 {
		add("PhotographicSensitivity", strconv.Itoa(d.ISO))
	}
	if d.Flash != nil {
		add("Flash", map[bool]string{true: "Flash fired", false: "Flash did not fire"}[*d.Flash])
	}
	// EXIF's own form: "2026:11:28 16:42:10", and its offset apart.
	if at := takenParts.FindStringSubmatch(d.TakenAt); at != nil {
		add("DateTime", fmt.Sprintf("%s:%s:%s %s", at[1], at[2], at[3], at[4]))
		add("OffsetTime", at[5])
	}
	return out
}

var takenParts = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})T(\d{2}:\d{2}:\d{2})([+-]\d{2}:\d{2})?$`)

// decimal is a number as it is written: 23, 2.8.
func decimal(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// The most of a server's list read, and the longest value, as Pixelfed
// reads them.
const (
	exifItemsMax = 64
	exifValueMax = 128
)

// CameraOf is how a picture from another server was taken, read from its
// `exifData`, or nil. Held to what anahita-libs/camera keeps of any photo.
func CameraOf(raw json.RawMessage) *camera.CameraDetails {
	if len(raw) == 0 {
		return nil
	}
	var items []struct {
		Name  string `json:"name"`
		Value any    `json:"value"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}
	if len(items) > exifItemsMax {
		items = items[:exifItemsMax]
	}
	tags := map[string]string{}
	for _, item := range items {
		var value string
		switch v := item.Value.(type) {
		case string:
			value = strings.TrimSpace(v)
		case float64:
			value = strconv.FormatFloat(v, 'f', -1, 64)
		default:
			continue
		}
		if value == "" || utf8.RuneCountInString(value) > exifValueMax {
			continue
		}
		if _, seen := tags[item.Name]; !seen {
			tags[item.Name] = value
		}
	}
	first := func(names ...string) string {
		for _, name := range names {
			if value := tags[name]; value != "" {
				return value
			}
		}
		return ""
	}
	return camera.FromTags(camera.Tags{
		Make:          tags["Make"],
		Model:         tags["Model"],
		Lens:          tags["LensModel"],
		FocalLength:   leadingNumber(tags["FocalLength"]),
		FocalLength35: leadingNumber(tags["FocalLengthIn35mmFilm"]),
		FNumber:       leadingNumber(tags["FNumber"]),
		ExposureTime:  leadingNumber(tags["ExposureTime"]),
		ISO:           leadingNumber(first("PhotographicSensitivity", "ISOSpeedRatings")),
		Flash:         flashOf(tags["Flash"]),
		Taken:         first("DateTimeOriginal", "DateTime"),
		Offset:        first("OffsetTimeOriginal", "OffsetTime"),
	})
}

var number = regexp.MustCompile(`\d+(?:\.\d+)?(?:/\d+(?:\.\d+)?)?`)

// leadingNumber is the first number in a value as servers write it: "23
// mm" is 23, "f/2.8" 2.8, "1/250" 0.004.
func leadingNumber(value string) float64 {
	found := number.FindString(value)
	if found == "" {
		return 0
	}
	if over, under, ok := strings.Cut(found, "/"); ok {
		n, err1 := strconv.ParseFloat(over, 64)
		d, err2 := strconv.ParseFloat(under, 64)
		if err1 != nil || err2 != nil || d == 0 {
			return 0
		}
		return n / d
	}
	n, err := strconv.ParseFloat(found, 64)
	if err != nil {
		return 0
	}
	return n
}

// flashOf is EXIF's Flash, from its number or from the words servers write
// for it, or nil.
func flashOf(value string) *int {
	if value == "" {
		return nil
	}
	if n, err := strconv.Atoi(value); err == nil {
		return &n
	}
	text := strings.ToLower(value)
	fired, did := 1, 0
	switch {
	case strings.Contains(text, "did not fire"), strings.Contains(text, "not fired"),
		strings.Contains(text, "no flash"), text == "off", text == "false", text == "no":
		return &did
	case strings.Contains(text, "fired"), text == "on", text == "true", text == "yes":
		return &fired
	}
	return nil
}
