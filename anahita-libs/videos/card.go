package videos

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"path"

	"anahita-libs/data/entities"
)

// An audio post's listening card (roadmap row 184 of anahita-web): one
// picture, 1200 × 630, for wherever a link to the post goes and the sound
// cannot: Bluesky's link card, the picture of the sound sent to the
// fediverse, and the post's preview picture everywhere else. Its picture on
// the left with a round play button over it, on flat dark grey, and how long
// the sound plays in large type.
//
// It is drawn from one picture, and named by it: the same picture gives the
// same card, and a new cover a new one, drawn when it is first asked for.

// CardFile is the name it is asked for by, under a post's files.
const CardFile = "card.jpg"

// CardSource is the stored picture a card is drawn from, as SoundCloud
// chooses one: the cover the post's author gave it, the picture the file
// carried, or the author's profile photo. Empty when there is none, and the
// card is drawn with a plain square.
func CardSource(post, author *entities.AnahitaNode, audio *Audio) string {
	if post != nil && post.CoverFilename != "" {
		if key := post.GetCoverURL(entities.CoverSizeLarge); key != "" {
			return key
		}
	}
	if audio != nil && audio.Cover != "" {
		return audio.Cover
	}
	if author != nil {
		return author.GetAvatarUrl(entities.AvatarSizeLarge)
	}
	return ""
}

// CardKey is where the card drawn from this picture is kept: beside the
// sound, named by the picture. Empty for a post with no sound.
func CardKey(audio *Audio, source string) string {
	if audio == nil || audio.Key == "" {
		return ""
	}
	name := "plain"
	if source != "" {
		sum := sha1.Sum([]byte(source))
		name = hex.EncodeToString(sum[:])[:12]
	}
	return path.Join(path.Dir(audio.Key), "card-"+name+".jpg")
}

// Clock is how long a sound plays as a person reads it: 0:20, 3:42,
// 1:02:07. On its card, and in the title of the card Bluesky shows.
func Clock(seconds float64) string {
	whole := int(seconds + 0.5)
	if whole < 0 {
		whole = 0
	}
	hours, minutes, rest := whole/3600, (whole%3600)/60, whole%60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, rest)
	}
	return fmt.Sprintf("%d:%02d", minutes, rest)
}
