package encode

import (
	"context"
	"fmt"
	"strconv"
)

// Still makes a sound into a video for Bluesky, which takes no sound
// (roadmap row 188 of anahita-web): `picture` still for the whole of
// `sound`, square, `size` on a side, fitted inside and set on the listening
// card's dark grey, H.264 at a few frames a second, and the sound copied as
// it is, AAC already. Made to start playing before it has all arrived.
func Still(ctx context.Context, picture, sound, out string, size int, seconds float64) error {
	fit := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,"+
		"pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=0x2E2E2E,setsar=1,format=yuv420p", size, size, size, size)
	_, err := run(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-loop", "1", "-framerate", "2", "-i", picture,
		"-i", sound,
		"-map", "0:v:0", "-map", "1:a:0",
		"-vf", fit,
		"-c:v", "libx264", "-preset", "veryfast", "-tune", "stillimage", "-crf", "28", "-r", "2",
		"-c:a", "copy",
		"-t", strconv.FormatFloat(seconds, 'f', 2, 64),
		"-map_metadata", "-1", "-movflags", "+faststart", "-f", "mp4", out)
	return err
}
