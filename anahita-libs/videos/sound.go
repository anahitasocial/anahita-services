package videos

import "bytes"

// Sounds read by ffmpeg, shared by video-service's audio posts and
// message-service's voice notes (anahita-web rows 137 and 256).

// AudioContainer says which kind of sound file a file is, from its first
// bytes, in ffmpeg's own names; "" for none it takes. M4A and WebM sound
// are the containers videos come in.
func AudioContainer(head []byte) string {
	switch {
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WAVE":
		return "wav"
	case len(head) >= 4 && string(head[:4]) == "fLaC":
		return "flac"
	case len(head) >= 4 && string(head[:4]) == "OggS":
		return "ogg"
	case len(head) >= 3 && string(head[:3]) == "ID3":
		return "mp3"
	// An MPEG audio frame's sync: eleven bits set. Layer III is MP3; the
	// layer bits zero, ADTS, is a bare AAC stream.
	case len(head) >= 2 && head[0] == 0xFF && head[1]&0xE0 == 0xE0:
		if head[1]&0x06 == 0 {
			return "aac"
		}
		return "mp3"
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		return "mov"
	case len(head) >= 4 && bytes.Equal(head[:4], []byte{0x1A, 0x45, 0xDF, 0xA3}):
		return "matroska"
	}
	return ""
}

// PeaksOf is Peaks over samples already read: signed 16-bit, little-endian,
// one channel. Silence, or nothing, is bars of 0.
func PeaksOf(samples []byte, bars int) []int {
	if bars <= 0 {
		return nil
	}
	peaks := make([]int, bars)
	count := len(samples) / 2
	if count == 0 {
		return peaks
	}
	loudest := 0
	raw := make([]int, bars)
	for i := 0; i < count; i++ {
		v := int(int16(uint16(samples[2*i]) | uint16(samples[2*i+1])<<8))
		if v < 0 {
			v = -v
		}
		bar := i * bars / count
		if v > raw[bar] {
			raw[bar] = v
		}
		if v > loudest {
			loudest = v
		}
	}
	if loudest == 0 {
		return peaks
	}
	for i, v := range raw {
		peaks[i] = v * 255 / loudest
	}
	return peaks
}
