package encode

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// CardFont is the type the length is drawn in: DejaVu Sans Bold, free to
// use, from Alpine's font-dejavu, in the images that draw cards. The card
// carries only digits and a colon, so one font draws every card.
const CardFont = "/usr/share/fonts/dejavu/DejaVuSans-Bold.ttf"

// The card's measures, in pixels, on 1200 × 630, the shape link cards are
// shown in: the picture square on the left, the play button over it.
const (
	cardPicture  = 470
	cardMargin   = 80
	cardButton   = 200
	cardTextLeft = 640
)

// Picture makes a picture an author chose for an audio post into its
// cover: a JPEG no wider than 1600 pixels, and nothing else of the file.
func Picture(ctx context.Context, in, out string) error {
	_, err := run(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-i", in, "-vf", "scale='min(1600,iw)':-2", "-frames:v", "1",
		"-map_metadata", "-1", "-q:v", "3", "-f", "image2", out)
	return err
}

// Card draws an audio post's listening card (roadmap row 184 of
// anahita-web) into `out`, a JPEG: flat dark grey, `picture` square on the
// left, centred and cut to fit (a plain square when there is none), a round
// white play button over it, and `length` in large white type beside it.
func Card(ctx context.Context, picture, out, length string) error {
	// The length is read from a file, so that nothing in it is read as
	// part of the filter.
	words := filepath.Join(filepath.Dir(out), "card-length.txt")
	if err := os.WriteFile(words, []byte(length), 0o600); err != nil {
		return err
	}
	defer os.Remove(words)

	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}
	if picture != "" {
		args = append(args, "-i", picture)
	} else {
		args = append(args, "-f", "lavfi", "-i", "color=c=0x4A4A4A:s=470x470")
	}

	button := cardMargin + (cardPicture-cardButton)/2
	filter := strings.Join([]string{
		"color=c=0x2E2E2E:s=1200x630[bg]",
		"[0]scale=470:470:force_original_aspect_ratio=increase,crop=470:470,setsar=1[sq]",
		// A white circle, a little see-through, and a dark triangle in it.
		"color=c=white@0:s=200x200,format=rgba,geq=r=255:g=255:b=255:a=if(lte(hypot(X-100\\,Y-100)\\,96)\\,235\\,0)[circle]",
		"color=c=black@0:s=200x200,format=rgba,geq=r=30:g=30:b=30:a=if(gte(X\\,78)*lte(X\\,138)*lte(abs(Y-100)\\,(138-X)*0.58)\\,255\\,0)[play]",
		"[bg][sq]overlay=80:80[a]",
		"[a][circle]overlay=" + strconv.Itoa(button) + ":" + strconv.Itoa(button) + "[b]",
		"[b][play]overlay=" + strconv.Itoa(button) + ":" + strconv.Itoa(button) + "[c]",
		"[c]drawtext=fontfile=" + CardFont + ":textfile=" + words +
			":fontcolor=white:fontsize=120:x=" + strconv.Itoa(cardTextLeft) + ":y=(h-text_h)/2",
	}, ";")

	args = append(args, "-filter_complex", filter, "-frames:v", "1", "-q:v", "3", "-f", "image2", out)
	_, err := run(ctx, "ffmpeg", args...)
	return err
}
