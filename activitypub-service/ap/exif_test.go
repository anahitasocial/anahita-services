package ap

import (
	"anahita-libs/camera"
	"anahita-libs/data/entities"
	"encoding/json"
	"strings"
	"testing"
)

// A picture as Pixelfed sends it (its ExifData::toActivityPub, 2026-12-04),
// with what is passed over: exposure bias, the software, a position, and
// a value too long to be one.
const fromPixelfed = `[
  {"@type": "PropertyValue", "name": "Make", "value": "Fujifilm"},
  {"@type": "PropertyValue", "name": "Model", "value": "X-T5"},
  {"@type": "PropertyValue", "name": "LensModel", "value": "XF23mmF2 R WR"},
  {"@type": "PropertyValue", "name": "FocalLength", "value": "23 mm"},
  {"@type": "PropertyValue", "name": "FocalLengthIn35mmFilm", "value": "35 mm"},
  {"@type": "PropertyValue", "name": "FNumber", "value": "f/2.8"},
  {"@type": "PropertyValue", "name": "ExposureTime", "value": "1/250"},
  {"@type": "PropertyValue", "name": "PhotographicSensitivity", "value": "200"},
  {"@type": "PropertyValue", "name": "ExposureBiasValue", "value": "+0.7 EV"},
  {"@type": "PropertyValue", "name": "Flash", "value": "Flash did not fire"},
  {"@type": "PropertyValue", "name": "DateTime", "value": "2026:11:28 16:42:10"},
  {"@type": "PropertyValue", "name": "OffsetTime", "value": "-08:00"},
  {"@type": "PropertyValue", "name": "Software", "value": "Lightroom"},
  {"@type": "PropertyValue", "name": "GPSLatitude", "value": "49.2827"},
  {"@type": "PropertyValue", "name": "Artist", "value": "` + "Maurice Moss, a name far too long to be a camera's or anybody's for that matter, padded out past a hundred and twenty-eight letters" + `"}
]`

func TestCameraFromPixelfed(t *testing.T) {
	got := CameraOf(json.RawMessage(fromPixelfed))
	if got == nil {
		t.Fatal("nothing read")
	}
	if got.Name() != "Fujifilm X-T5" || got.Lens != "XF23mmF2 R WR" || got.FocalLength != 23 ||
		got.FocalLength35 != 35 || got.Aperture != 2.8 || got.Shutter != "1/250" || got.ISO != 200 ||
		got.Flash == nil || *got.Flash || got.TakenAt != "2026-11-28T16:42:10-08:00" {
		t.Errorf("got %+v", got)
	}
	kept := got.JSON()
	for _, never := range []string{"Lightroom", "49.28", "0.7", "Maurice Moss"} {
		if strings.Contains(kept, never) {
			t.Errorf("%q was kept: %s", never, kept)
		}
	}
}

// What other servers may write: numbers as numbers, the older names, the
// flash by number. And what is not a list is nothing.
func TestCameraAsOthersWriteIt(t *testing.T) {
	got := CameraOf(json.RawMessage(`[
	  {"name": "Model", "value": "iPhone 15 Pro"},
	  {"name": "Make", "value": "Apple"},
	  {"name": "FNumber", "value": 1.78},
	  {"name": "ISOSpeedRatings", "value": 64},
	  {"name": "ExposureTime", "value": "0.008"},
	  {"name": "Flash", "value": "16"},
	  {"name": "DateTimeOriginal", "value": "2026:11:28 09:00:00"},
	  {"name": "Make", "value": "Not this one"}
	]`))
	if got == nil || got.Name() != "Apple iPhone 15 Pro" || got.Aperture != 1.8 || got.ISO != 64 ||
		got.Shutter != "1/125" || got.Flash == nil || *got.Flash || got.TakenAt != "2026-11-28T09:00:00" {
		t.Errorf("got %+v", got)
	}
	for _, raw := range []string{``, `{}`, `"Fujifilm"`, `[]`, `[{"name": "Make", "value": {"x": 1}}]`} {
		if got := CameraOf(json.RawMessage(raw)); got != nil {
			t.Errorf("%s: read %+v", raw, got)
		}
	}
}

// Sent as Pixelfed sends it, and read back the same, here or there.
func TestCameraSentAsPixelfedReadsIt(t *testing.T) {
	fired := true
	sent := &camera.CameraDetails{
		Make: "Nikon", Model: "Z 6", Lens: "NIKKOR Z 50mm f/1.8 S", FocalLength: 50,
		FocalLength35: 50, Aperture: 1.8, Shutter: "2", ISO: 6400, Flash: &fired, TakenAt: "2026-11-28T22:05:00+01:00",
	}
	items := ExifDataOf(sent)
	byName := map[string]string{}
	for _, item := range items {
		if item.Type != "PropertyValue" {
			t.Errorf("%s is a %q", item.Name, item.Type)
		}
		byName[item.Name] = item.Value
	}
	for name, value := range map[string]string{
		"Make": "Nikon", "Model": "Z 6", "FocalLength": "50 mm", "FocalLengthIn35mmFilm": "50", "FNumber": "f/1.8", "ExposureTime": "2",
		"PhotographicSensitivity": "6400", "Flash": "Flash fired", "DateTime": "2026:11:28 22:05:00", "OffsetTime": "+01:00",
	} {
		if byName[name] != value {
			t.Errorf("%s: %q, want %q", name, byName[name], value)
		}
	}
	raw, _ := json.Marshal(items)
	if back := CameraOf(raw); back == nil || *back.Flash != true || back.JSON() != sent.JSON() {
		t.Errorf("read back %+v", back)
	}
	if ExifDataOf(nil) != nil || ExifDataOf(&camera.CameraDetails{}) != nil {
		t.Error("nothing should be sent as nothing")
	}
}

// A picture as Vernissage sends it (its docs, ActivityPub.md, and
// MediaExifDataDto.swift): the 35 mm focal length with no unit, the flash
// in more words, and a position, which is passed over.
func TestCameraFromVernissage(t *testing.T) {
	got := CameraOf(json.RawMessage(`[
	  {"@type": "PropertyValue", "name": "Make", "value": "SONY"},
	  {"@type": "PropertyValue", "name": "Model", "value": "ILCE-7M4"},
	  {"@type": "PropertyValue", "name": "LensModel", "value": "FE 85mm F1.8"},
	  {"@type": "PropertyValue", "name": "DateTime", "value": "2025:02:27 17:38:49"},
	  {"@type": "PropertyValue", "name": "FocalLength", "value": "85 mm"},
	  {"@type": "PropertyValue", "name": "FocalLengthIn35mmFilm", "value": "85"},
	  {"@type": "PropertyValue", "name": "FNumber", "value": "f/2.2"},
	  {"@type": "PropertyValue", "name": "ExposureTime", "value": "1/200"},
	  {"@type": "PropertyValue", "name": "PhotographicSensitivity", "value": "3200"},
	  {"@type": "PropertyValue", "name": "Flash", "value": "Flash did not fire, compulsory flash mode"},
	  {"@type": "PropertyValue", "name": "GPSLatitude", "value": "51.1079"},
	  {"@type": "PropertyValue", "name": "Software"}
	]`))
	if got == nil || got.Name() != "Sony ILCE-7M4" || got.FocalLength != 85 || got.FocalLength35 != 85 ||
		got.Aperture != 2.2 || got.Shutter != "1/200" || got.ISO != 3200 ||
		got.Flash == nil || *got.Flash || got.TakenAt != "2025-02-27T17:38:49" {
		t.Errorf("got %+v", got)
	}
	if strings.Contains(got.JSON(), "51.10") {
		t.Errorf("a position was kept: %s", got.JSON())
	}
}

// A picture goes with how it was taken only while its author shares it,
// and the post says what exifData means.
func TestPicturesSendCameraOnlyWhenShared(t *testing.T) {
	details := &camera.CameraDetails{Make: "Fujifilm", Model: "X-T5"}
	post := entities.NewAnahitaNode()
	post.UUID = "a"
	note := (&Note{}).WithPictures(Addresses{}, post, []*entities.PhotoFile{
		{Mimetype: "image/jpeg", Camera: details, CameraShown: true},
		{Mimetype: "image/jpeg", Camera: details, CameraShown: false},
	})
	if len(note.Attachment[0].ExifData) == 0 {
		t.Error("shared, and not sent")
	}
	if note.Attachment[1].ExifData != nil {
		t.Error("not shared, and sent")
	}
	out, _ := json.Marshal(note.Attachment[1])
	if strings.Contains(string(out), "exifData") {
		t.Errorf("not shared, and named: %s", out)
	}
	words, _ := json.Marshal(noteContext)
	if !strings.Contains(string(words), `"exifData":"http://schema.org/exifData"`) {
		t.Errorf("the context does not say what exifData is: %s", words)
	}
}
