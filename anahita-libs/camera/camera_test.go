package camera

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

// entry is one EXIF tag to write: its number, type and value.
type entry struct {
	tag   uint16
	kind  uint16 // 2 ASCII, 3 SHORT, 4 LONG, 5 RATIONAL
	value any    // string, uint16, uint32, or [2]uint32
}

// tiffOf writes a little-endian TIFF with these tags in its first IFD and
// these in the EXIF IFD it points to, as a camera writes them.
func tiffOf(main, sub []entry) []byte {
	const header = 8
	sizeOfIFD := func(n int) int { return 2 + 12*n + 4 }
	mainAt := header
	subAt := mainAt + sizeOfIFD(len(main)+1)
	dataAt := subAt + sizeOfIFD(len(sub))

	var data bytes.Buffer
	ifd := func(entries []entry, next uint32) []byte {
		var out bytes.Buffer
		binary.Write(&out, binary.LittleEndian, uint16(len(entries)))
		for _, e := range entries {
			binary.Write(&out, binary.LittleEndian, e.tag)
			binary.Write(&out, binary.LittleEndian, e.kind)
			var raw []byte
			switch v := e.value.(type) {
			case string:
				raw = append([]byte(v), 0)
				binary.Write(&out, binary.LittleEndian, uint32(len(raw)))
			case uint16:
				binary.Write(&out, binary.LittleEndian, uint32(1))
				binary.Write(&out, binary.LittleEndian, v)
				binary.Write(&out, binary.LittleEndian, uint16(0))
				continue
			case uint32:
				binary.Write(&out, binary.LittleEndian, uint32(1))
				binary.Write(&out, binary.LittleEndian, v)
				continue
			case [2]uint32:
				raw = make([]byte, 8)
				binary.LittleEndian.PutUint32(raw, v[0])
				binary.LittleEndian.PutUint32(raw[4:], v[1])
				binary.Write(&out, binary.LittleEndian, uint32(1))
			}
			if len(raw) <= 4 {
				padded := make([]byte, 4)
				copy(padded, raw)
				out.Write(padded)
				continue
			}
			binary.Write(&out, binary.LittleEndian, uint32(dataAt+data.Len()))
			data.Write(raw)
		}
		binary.Write(&out, binary.LittleEndian, next)
		return out.Bytes()
	}

	withPointer := append(append([]entry{}, main...), entry{0x8769, 4, uint32(subAt)})
	var out bytes.Buffer
	out.WriteString("II*\x00")
	binary.Write(&out, binary.LittleEndian, uint32(mainAt))
	out.Write(ifd(withPointer, 0))
	out.Write(ifd(sub, 0))
	out.Write(data.Bytes())
	return out.Bytes()
}

// A photo as a Fujifilm writes it, with a serial number and the owner's
// name, which are never read.
func fujifilm() []byte {
	return tiffOf(
		[]entry{
			{0x010F, 2, "FUJIFILM"},
			{0x0110, 2, "X-T5"},
			{0x013B, 2, "Maurice Moss"},                // Artist
			{0x0131, 2, "Digital Camera X-T5 Ver1.10"}, // Software
		},
		[]entry{
			{0x829A, 5, [2]uint32{1, 250}}, // ExposureTime
			{0x829D, 5, [2]uint32{28, 10}}, // FNumber
			{0x8827, 3, uint16(200)},       // ISO
			{0x9003, 2, "2026:11:28 16:42:10"},
			{0x9011, 2, "-08:00"},           // OffsetTimeOriginal
			{0x9209, 3, uint16(16)},         // Flash, did not fire
			{0x920A, 5, [2]uint32{230, 10}}, // FocalLength
			{0xA405, 3, uint16(35)},         // FocalLengthIn35mmFilm
			{0xA431, 2, "5CA12345"},         // BodySerialNumber
			{0xA434, 2, "XF23mmF2 R WR"},    // LensModel
		},
	)
}

var want = CameraDetails{
	Make:          "Fujifilm",
	Model:         "X-T5",
	Lens:          "XF23mmF2 R WR",
	FocalLength:   23,
	FocalLength35: 35,
	Aperture:      2.8,
	Shutter:       "1/250",
	ISO:           200,
	TakenAt:       "2026-11-28T16:42:10-08:00",
}

func check(t *testing.T, name string, got *CameraDetails) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: nothing read", name)
	}
	if got.Flash == nil || *got.Flash {
		t.Errorf("%s: flash %v, want did not fire", name, got.Flash)
	}
	copied := *got
	copied.Flash = nil
	if copied != want {
		t.Errorf("%s:\n got %+v\nwant %+v", name, copied, want)
	}
	kept := got.JSON()
	for _, never := range []string{"Maurice Moss", "5CA12345", "Ver1.10"} {
		if strings.Contains(kept, never) {
			t.Errorf("%s: %q was kept: %s", name, never, kept)
		}
	}
}

// Read from a JPEG, a HEIC, a PNG and a WebP: each keeps the block where
// its own format does.
func TestFromFile(t *testing.T) {
	block := fujifilm()
	app1 := append([]byte("Exif\x00\x00"), block...)
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE1, byte((len(app1) + 2) >> 8), byte(len(app1) + 2)}
	jpeg = append(jpeg, app1...)
	jpeg = append(jpeg, 0xFF, 0xD9)

	heic := append([]byte("\x00\x00\x00\x18ftypheic....meta....iloc....\x00\x00\x00\x06"), app1...)
	png := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x00IHDR....\x00\x00\x01\x00eXIf"), block...)
	webp := append([]byte("RIFF....WEBPVP8X....EXIF\x00\x01\x00\x00"), block...)

	for name, content := range map[string][]byte{"jpeg": jpeg, "heic": heic, "png": png, "webp": webp} {
		check(t, name, FromFile(content))
	}
}

func TestNothingToRead(t *testing.T) {
	for name, content := range map[string][]byte{
		"empty":   nil,
		"no exif": []byte("\x89PNG\r\n\x1a\nIHDR"),
		"jpeg":    {0xFF, 0xD8, 0xFF, 0xD9},
		"broken":  append([]byte("Exif\x00\x00II*\x00"), 0xFF, 0xFF, 0xFF, 0xFF),
	} {
		if got := FromFile(content); got != nil {
			t.Errorf("%s: read %+v", name, got)
		}
	}
}

func TestFromTags(t *testing.T) {
	flash := 1
	got := FromTags(Tags{
		Make:         "NIKON CORPORATION",
		Model:        "NIKON Z 6",
		FocalLength:  50,
		FNumber:      1.8,
		ExposureTime: 2,
		ISO:          6400,
		Flash:        &flash,
		Taken:        "2026:11:28 22:05:00",
		Offset:       "+01:00",
	})
	if got.Name() != "Nikon Z 6" || got.Shutter != "2" || got.Flash == nil || !*got.Flash ||
		got.TakenAt != "2026-11-28T22:05:00+01:00" {
		t.Errorf("got %+v", got)
	}

	cases := map[string]struct {
		make, model, name string
	}{
		"maker repeated":      {"Canon", "Canon EOS R5", "Canon EOS R5"},
		"maker not repeated":  {"Apple", "iPhone 15 Pro", "Apple iPhone 15 Pro"},
		"in capitals":         {"FUJIFILM", "X100VI", "Fujifilm X100VI"},
		"a company's name":    {"OM Digital Solutions", "OM-1", "OM System OM-1"},
		"its first word only": {"Leica Camera AG", "LEICA Q3", "Leica Q3"},
		"model alone":         {"", "X-T5", "X-T5"},
		"maker alone":         {"Sony", "SONY", "Sony"},
	}
	for name, c := range cases {
		if got := FromTags(Tags{Make: c.make, Model: c.model}).Name(); got != c.name {
			t.Errorf("%s: %q, want %q", name, got, c.name)
		}
	}
}

// What no camera could say is left out, and so is all of it when nothing
// is left.
func TestHeldToWhatACameraCouldSay(t *testing.T) {
	never := -1
	if got := FromTags(Tags{
		Make:          strings.Repeat("x", MaxText+1),
		Model:         "bad\x01name",
		FocalLength:   -3,
		FocalLength35: 99999,
		FNumber:       400,
		ExposureTime:  99999,
		ISO:           0,
		Flash:         &never,
		Taken:         "0000:00:00 00:00:00",
	}); got != nil {
		t.Errorf("got %+v", got)
	}
	for taken, at := range map[string]string{
		"1970:01:01 00:00:00": "",
		"2099:01:01 00:00:00": "",
		"2026:02:30 10:00:00": "",
		"2026-11-28 10:00:00": "",
		"2026:11:28 10:00:00": "2026-11-28T10:00:00",
	} {
		if got := takenAt(taken, "+99:00"); got != at {
			t.Errorf("%q: %q, want %q", taken, got, at)
		}
	}
	for seconds, written := range map[float64]string{
		1.0 / 8000: "1/8000", 1.0 / 60: "1/60", 0.25: "1/4", 0.5: "0.5", 1.3: "1.3", 30: "30",
	} {
		if got := shutter(seconds); got != written {
			t.Errorf("%v s: %q, want %q", seconds, got, written)
		}
	}
}

func TestKeptAndSent(t *testing.T) {
	kept := FromJSON(FromTags(Tags{Make: "Fujifilm", Model: "X-T5", FNumber: 2.8}).JSON())
	if kept == nil || kept.Name() != "Fujifilm X-T5" || kept.Aperture != 2.8 {
		t.Errorf("kept %+v", kept)
	}
	if (&CameraDetails{}).JSON() != "" || FromJSON("") != nil || FromJSON("{") != nil {
		t.Error("nothing should be kept as nothing")
	}
	sent := FromSent(`{"make":"SONY","model":"ILCE-7M4","f_number":4,"exposure_time":0.004,"iso":100,"flash":16,"taken":"2026:11:28 09:00:00","offset":"-08:00","latitude":49.2}`)
	if sent == nil || sent.Name() != "Sony ILCE-7M4" || sent.Shutter != "1/250" || sent.TakenAt != "2026-11-28T09:00:00-08:00" {
		t.Errorf("sent %+v", sent)
	}
	if strings.Contains(sent.JSON(), "49.2") {
		t.Error("a position was kept")
	}
	if FromSent(strings.Repeat(" ", 5000)) != nil || FromSent("nonsense") != nil {
		t.Error("what cannot be read is nothing")
	}
}
