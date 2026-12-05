package images

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"io"
	"sort"
)

// A picture's colour profile, carried from what was uploaded to every size
// written of it (anahita-web, 2026-11-29).
//
// Go's own JPEG and PNG encoders write the picture and nothing else, so a
// photo taken in Display P3, as an iPhone takes them, lost the profile that
// says so, and was shown as sRGB: duller, its reds and greens a little off.
// The profile alone is carried, as the file had it, and browsers show the
// colours as the camera meant; nothing else a file carries is: not where
// it was taken, nor anything else of its EXIF. Nothing is converted.

const (
	// What a JPEG's APP2 segment that holds a profile begins with.
	iccMarker = "ICC_PROFILE\x00"
	// The most of a profile one APP2 segment holds: 65535, less its length
	// (2), the marker (12) and its number and count (2).
	iccChunk = 65535 - 2 - len(iccMarker) - 2
	// The largest profile carried; real ones are a few kilobytes.
	iccMax = 4 << 20
)

// ProfileOf is the colour profile a JPEG or a PNG carries, or nil.
func ProfileOf(data []byte) []byte {
	switch {
	case isJPEG(data):
		return jpegProfile(data)
	case isPNG(data):
		return pngProfile(data)
	}
	return nil
}

// WithProfile is a JPEG or a PNG with this colour profile written into it.
// One that has a profile already, or is neither, comes back as it was.
func WithProfile(data, profile []byte) []byte {
	if len(profile) == 0 || len(profile) > iccMax || ProfileOf(data) != nil {
		return data
	}
	switch {
	case isJPEG(data):
		return jpegWithProfile(data, profile)
	case isPNG(data):
		return pngWithProfile(data, profile)
	}
	return data
}

// keepProfile carries the profile of what was read to what was written.
func keepProfile(written, read []byte) []byte {
	if profile := ProfileOf(read); profile != nil {
		return WithProfile(written, profile)
	}
	return written
}

func isJPEG(data []byte) bool {
	return len(data) > 3 && data[0] == 0xFF && data[1] == 0xD8
}

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

func isPNG(data []byte) bool {
	return bytes.HasPrefix(data, pngSignature)
}

// jpegProfile reads the APP2 segments before the picture's data, in the
// order they are numbered, and only when every one of them is there.
func jpegProfile(data []byte) []byte {
	chunks := map[int][]byte{}
	count := 0
	for at := 2; at+4 <= len(data); {
		if data[at] != 0xFF {
			break
		}
		marker := data[at+1]
		if marker == 0xD9 || marker == 0xDA {
			break
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			at += 2
			continue
		}
		length := int(binary.BigEndian.Uint16(data[at+2:]))
		end := at + 2 + length
		if length < 2 || end > len(data) {
			break
		}
		segment := data[at+4 : end]
		if marker == 0xE2 && len(segment) > len(iccMarker)+2 && string(segment[:len(iccMarker)]) == iccMarker {
			number, total := int(segment[len(iccMarker)]), int(segment[len(iccMarker)+1])
			chunks[number] = segment[len(iccMarker)+2:]
			count = total
		}
		at = end
	}
	// A profile is in at most 255 segments, as one byte counts them; said
	// here too, so that what is made below is bounded where it is made.
	if count == 0 || count > 255 || len(chunks) != count {
		return nil
	}
	numbers := make([]int, 0, count)
	for number := range chunks {
		numbers = append(numbers, number)
	}
	sort.Ints(numbers)
	var profile []byte
	for i, number := range numbers {
		if number != i+1 {
			return nil
		}
		profile = append(profile, chunks[number]...)
	}
	return profile
}

// jpegWithProfile puts the profile, in as many APP2 segments as it needs,
// straight after the start of the image.
func jpegWithProfile(data, profile []byte) []byte {
	count := (len(profile) + iccChunk - 1) / iccChunk
	if count > 255 {
		return data
	}
	var out bytes.Buffer
	out.Write(data[:2])
	for i := 0; i < count; i++ {
		part := profile[i*iccChunk : min((i+1)*iccChunk, len(profile))]
		out.Write([]byte{0xFF, 0xE2})
		_ = binary.Write(&out, binary.BigEndian, uint16(2+len(iccMarker)+2+len(part)))
		out.WriteString(iccMarker)
		out.Write([]byte{byte(i + 1), byte(count)})
		out.Write(part)
	}
	out.Write(data[2:])
	return out.Bytes()
}

// pngChunks walks a PNG's chunks: where each begins, its type and its data.
func pngChunks(data []byte, each func(at int, kind string, body []byte) bool) {
	for at := len(pngSignature); at+8 <= len(data); {
		length := int(binary.BigEndian.Uint32(data[at:]))
		end := at + 12 + length
		if length < 0 || end > len(data) {
			return
		}
		if !each(at, string(data[at+4:at+8]), data[at+8:at+8+length]) {
			return
		}
		at = end
	}
}

// pngProfile reads an iCCP chunk: a name, a nought for zlib, the profile.
func pngProfile(data []byte) []byte {
	var profile []byte
	pngChunks(data, func(at int, kind string, body []byte) bool {
		if kind == "IDAT" {
			return false
		}
		if kind != "iCCP" {
			return true
		}
		name := bytes.IndexByte(body, 0)
		if name < 0 || name+2 > len(body) || body[name+1] != 0 {
			return false
		}
		reader, err := zlib.NewReader(bytes.NewReader(body[name+2:]))
		if err != nil {
			return false
		}
		defer reader.Close()
		read, err := io.ReadAll(io.LimitReader(reader, iccMax+1))
		if err == nil && len(read) <= iccMax {
			profile = read
		}
		return false
	})
	return profile
}

// pngWithProfile puts an iCCP chunk straight after IHDR, where it must be,
// before the palette and the picture.
func pngWithProfile(data, profile []byte) []byte {
	after := -1
	pngChunks(data, func(at int, kind string, body []byte) bool {
		if kind == "IHDR" {
			after = at + 12 + len(body)
		}
		return false
	})
	if after < 0 {
		return data
	}

	var packed bytes.Buffer
	writer := zlib.NewWriter(&packed)
	if _, err := writer.Write(profile); err != nil {
		return data
	}
	if err := writer.Close(); err != nil {
		return data
	}
	body := append([]byte("icc\x00\x00"), packed.Bytes()...)

	var chunk bytes.Buffer
	_ = binary.Write(&chunk, binary.BigEndian, uint32(len(body)))
	chunk.WriteString("iCCP")
	chunk.Write(body)
	_ = binary.Write(&chunk, binary.BigEndian, crc32.ChecksumIEEE(append([]byte("iCCP"), body...)))

	out := make([]byte, 0, len(data)+chunk.Len())
	out = append(out, data[:after]...)
	out = append(out, chunk.Bytes()...)
	out = append(out, data[after:]...)
	return out
}
