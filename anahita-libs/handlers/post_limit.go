package handlers

import (
	"context"
	"net/http"

	"anahita-libs/data/entities"
	"anahita-libs/posts"

	"github.com/labstack/echo/v4"
)

// ErrPostTooLong is the error a post gets whose words are longer than its
// profile's posts may be: 300 where it has a Bluesky account connected
// (posts.Limits; anahita-web roadmap row 224). Nothing is saved.
const ErrPostTooLong = "post_too_long"

// PostTooLongWhy is that refusal in the API reference's words.
const PostTooLongWhy = "`post_too_long`, with `max_length`: words longer than the profile's " +
	"posts may be, 300 where it has a Bluesky account connected, whoever the post is for"

// PostTooLong is that refusal, with the limit gone past.
type PostTooLong struct {
	Error     string `json:"error"`
	MaxLength int    `json:"max_length"`
}

// PostLimits says how long a profile's posts may be: posts.Limits, or a
// stand-in in a test.
type PostLimits interface {
	For(ctx context.Context, profileID int64) int
}

// LimitedBy is the profile whose limit a post's words are held to, or 0
// for none beyond posts.MaxLength. A reply is its writer's, a person or,
// under a channel's post, the channel (OwnReply). A post is its profile's
// where its profile is its writer: a person's own, or a channel's
// (OwnPost). One a person writes on a group or an event is the group's or
// the event's, and no network of the writer's takes it.
func LimitedBy(post *entities.AnahitaNode) int64 {
	if post == nil {
		return 0
	}
	if post.RootID > 0 || post.ParentID > 0 {
		return post.CreatedBy
	}
	if post.CreatedBy > 0 && post.CreatedBy == post.OwnerID {
		return post.OwnerID
	}
	return 0
}

// TooLong is the limit `words`, a post's or a thread's notes, go past, held
// to the limit of the profile LimitedBy names; 0 when they fit. Only words
// longer than posts.ShortestElsewhere are asked about.
func TooLong(ctx context.Context, limits PostLimits, post *entities.AnahitaNode, words ...string) int {
	if limits == nil {
		return 0
	}
	longest := 0
	for _, each := range words {
		if length := posts.Length(each); length > longest {
			longest = length
		}
	}
	if longest <= posts.ShortestElsewhere {
		return 0
	}
	profileID := LimitedBy(post)
	if profileID <= 0 {
		return 0
	}
	if limit := limits.For(ctx, profileID); longest > limit {
		return limit
	}
	return 0
}

// RefuseTooLong answers a post longer than its profile's posts may be.
func RefuseTooLong(c echo.Context, limit int) error {
	return c.JSON(http.StatusUnprocessableEntity, PostTooLong{Error: ErrPostTooLong, MaxLength: limit})
}
