package posts

import (
	"context"
	"log"
	"os"
	"time"

	"anahita-libs/servicecalls"
)

// ShortestElsewhere is the fewest characters a network this installation
// posts to takes in one post: Bluesky's 300. Words no longer than that fit
// everywhere, and nobody is asked about them.
const ShortestElsewhere = 300

// How long a question about a profile's limit may take.
const limitTimeout = 3 * time.Second

// Limits says how long a profile's posts may be (anahita-web roadmap row
// 224). A profile with a Bluesky account connected, a person's or a
// channel's, posts there too, as one post, so its notes, replies and the
// words of its photo, video and audio posts are held to Bluesky's 300,
// whoever they are for. It is atproto-service's to know which profiles
// those are: it is asked over the installation's own calls
// (servicecalls), so that the services that take posts keep nothing of
// Bluesky's (docs/federation.md).
type Limits struct {
	calls *servicecalls.Client
	// atproto-service's name on the installation's network
	// (ATPROTO_INTERNAL_HOST, atproto-service unless said).
	host string
}

// NewLimits asks atproto-service. Nil, which limits nothing beyond
// MaxLength, where the calls cannot be made.
func NewLimits() *Limits {
	calls, err := servicecalls.NewClient(limitTimeout)
	if err != nil {
		log.Println("post limits: no calls to other services:", err)
		return nil
	}
	host := os.Getenv("ATPROTO_INTERNAL_HOST")
	if host == "" {
		host = "atproto-service"
	}
	return &Limits{calls: calls, host: host}
}

// For is how many characters a profile's post may have: MaxLength, or less
// where atproto-service says so. Where it cannot be asked (an installation
// without it, or it is down), MaxLength: a post is not refused for that.
func (l *Limits) For(ctx context.Context, profileID int64) int {
	if l == nil || profileID <= 0 {
		return MaxLength
	}
	ctx, cancel := context.WithTimeout(ctx, limitTimeout)
	defer cancel()
	limit, err := l.calls.PostLimit(ctx, l.host, profileID)
	if err != nil {
		log.Printf("post limits: asking of %d: %v", profileID, err)
		return MaxLength
	}
	if limit <= 0 || limit > MaxLength {
		return MaxLength
	}
	return limit
}
