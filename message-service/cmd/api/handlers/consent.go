package handlers

import (
	"anahita-libs/data/entities"
	"message/constants"
)

// Between is what is known of a recipient and whoever writes to them.
type Between struct {
	// The recipient follows the writer.
	TheyFollow bool
	// The writer follows the recipient: one of their followers.
	FollowsThem bool
	// Either blocks the other, or the server the other is on.
	Blocked bool
}

// BetweenOf reads it from the graph's relation of the recipient (A) to the
// writer (B), and of the writer to the recipient.
func BetweenOf(recipientToWriter, writerToRecipient *entities.ActorRelation) Between {
	var b Between
	if recipientToWriter != nil {
		b.TheyFollow = recipientToWriter.IsFollowing
		b.FollowsThem = recipientToWriter.IsLeading
		b.Blocked = recipientToWriter.IsBlocking || recipientToWriter.IsServerBlocked
	}
	if writerToRecipient != nil && (writerToRecipient.IsBlocking || writerToRecipient.IsServerBlocked) {
		b.Blocked = true
	}
	return b
}

// Admit is where a recipient stands in a conversation somebody begins with
// them, by their choice of who may message them (plans/direct-messages.md,
// Part 3): in it, asked as a request, or not at all. Following somebody
// never lets one message them; their following one may.
func Admit(allow string, between Between) (state string, ok bool) {
	if between.Blocked {
		return "", false
	}
	switch allow {
	case constants.AllowNobody:
		return "", false
	case constants.AllowAnyone:
		return constants.StateAccepted, true
	case constants.AllowFollowingFollowers:
		if between.TheyFollow || between.FollowsThem {
			return constants.StateAccepted, true
		}
	default: // constants.AllowFollowing, and anything unknown
		if between.TheyFollow {
			return constants.StateAccepted, true
		}
	}
	return constants.StateRequest, true
}
