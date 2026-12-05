package camera

import (
	"bytes"
	"io"

	"github.com/rwcarlsen/goexif/exif"
	"github.com/rwcarlsen/goexif/tiff"
)

// How much of a file is looked through for its EXIF, which a camera writes
// at its start: a HEIC's comes after its index, a few kilobytes in.
const searched = 512 * 1024

// FromFile is what an uploaded photo says of how it was taken, read before
// it is written out again, or nil. A JPEG's EXIF is where JPEG keeps it; a
// HEIC's, a PNG's or a WebP's is found by what starts it. Nothing but these
// details is read from it.
func FromFile(content []byte) *CameraDetails {
	block := exifBlock(content)
	if block == nil {
		return nil
	}
	x, err := exif.Decode(bytes.NewReader(block))
	if err != nil || x == nil {
		return nil
	}
	return FromTags(Tags{
		Make:        stringOf(x, exif.Make),
		Model:       stringOf(x, exif.Model),
		Lens:        stringOf(x, exif.LensModel),
		FocalLength: ratOf(x, exif.FocalLength),
		// A SHORT, in whole millimetres; 0 is a camera that did not know.
		FocalLength35: float64(intOf(x, exif.FocalLengthIn35mmFilm, 0)),
		FNumber:       ratOf(x, exif.FNumber),
		ExposureTime:  ratOf(x, exif.ExposureTime),
		ISO:           float64(intOf(x, exif.ISOSpeedRatings, -1)),
		Flash:         flashOf(x),
		Taken:         stringOf(x, exif.DateTimeOriginal),
		Offset:        offsetOf(x),
	})
}

// offsetOf is OffsetTimeOriginal, the camera clock's offset from UTC when
// the photo was taken: newer than goexif, which passes over a tag it does
// not know, so read from the EXIF directory here.
func offsetOf(x *exif.Exif) string {
	if x.Tiff == nil || len(x.Raw) == 0 {
		return ""
	}
	at := intOf(x, exif.ExifIFDPointer, -1)
	if at <= 0 || at >= len(x.Raw) {
		return ""
	}
	reader := bytes.NewReader(x.Raw)
	if _, err := reader.Seek(int64(at), io.SeekStart); err != nil {
		return ""
	}
	dir, _, err := tiff.DecodeDir(reader, x.Tiff.Order)
	if err != nil {
		return ""
	}
	for _, tag := range dir.Tags {
		if tag.Id == 0x9011 && tag.Format() == tiff.StringVal {
			value, err := tag.StringVal()
			if err == nil {
				return value
			}
		}
	}
	return ""
}

// exifBlock is where the EXIF starts, in a form goexif reads: a JPEG whole,
// or the block itself, from "Exif\0\0" or from its TIFF header.
func exifBlock(content []byte) []byte {
	if len(content) > 2 && content[0] == 0xFF && content[1] == 0xD8 {
		return content
	}
	head := content
	if len(head) > searched {
		head = head[:searched]
	}
	// A HEIC's and most WebPs': the block with its name.
	if at := bytes.Index(head, []byte("Exif\x00\x00")); at >= 0 && isTIFF(head[at+6:]) {
		return content[at:]
	}
	// A PNG's eXIf chunk, after its type, and a WebP's EXIF chunk, after
	// its type and size: the TIFF header straight away.
	for _, chunk := range []struct {
		name string
		skip int
	}{{"eXIf", 4}, {"EXIF", 8}} {
		if at := bytes.Index(head, []byte(chunk.name)); at >= 0 && isTIFF(head[min(at+chunk.skip, len(head)):]) {
			return content[at+chunk.skip:]
		}
	}
	return nil
}

func isTIFF(b []byte) bool {
	return bytes.HasPrefix(b, []byte("II*\x00")) || bytes.HasPrefix(b, []byte("MM\x00*"))
}

func tagOf(x *exif.Exif, name exif.FieldName) *tiff.Tag {
	tag, err := x.Get(name)
	if err != nil {
		return nil
	}
	return tag
}

func stringOf(x *exif.Exif, name exif.FieldName) string {
	tag := tagOf(x, name)
	if tag == nil || tag.Format() != tiff.StringVal {
		return ""
	}
	value, err := tag.StringVal()
	if err != nil {
		return ""
	}
	return value
}

func ratOf(x *exif.Exif, name exif.FieldName) float64 {
	tag := tagOf(x, name)
	if tag == nil || tag.Format() != tiff.RatVal {
		return 0
	}
	num, den, err := tag.Rat2(0)
	if err != nil || den == 0 {
		return 0
	}
	return float64(num) / float64(den)
}

func intOf(x *exif.Exif, name exif.FieldName, otherwise int) int {
	tag := tagOf(x, name)
	if tag == nil || tag.Format() != tiff.IntVal {
		return otherwise
	}
	value, err := tag.Int(0)
	if err != nil {
		return otherwise
	}
	return value
}

func flashOf(x *exif.Exif) *int {
	value := intOf(x, exif.Flash, -1)
	if value < 0 {
		return nil
	}
	return &value
}
