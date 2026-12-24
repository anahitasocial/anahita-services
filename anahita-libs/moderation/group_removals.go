package moderation

import "anahita-libs/data/entities"

// A group's admins removing what somebody else wrote in it (roadmap row 158
// of anahita-web, item 9), here or as a group of another server. Not the
// server's decision: never in the moderation log, and never appealed here.
// Its author is told, with the reason a group elsewhere gave.

// GroupRemovalType is a removal's type where it stands for a node would:
// the object of the event that announces it, and of the notification.
const GroupRemovalType = "group-removal"

// GroupRemovalSummary is the summary of the Delete a group here sends when
// its admins remove what somebody elsewhere wrote: Lemmy and Pixelfed tell a
// moderator's removal from its author's own by it, and Lemmy shows it to
// the author as the reason.
const GroupRemovalSummary = "Removed by the group's admins"

// GroupRemovalReasonMax is the most of a reason kept, in characters.
const GroupRemovalReasonMax = 1000

// ShortNameOf is NameOf, kept as short as the log keeps it: what a removal
// names its post by.
func ShortNameOf(node *entities.AnahitaNode) string {
	return cut(NameOf(node))
}

// CutReason keeps a reason to GroupRemovalReasonMax characters.
func CutReason(reason string) string {
	runes := []rune(reason)
	if len(runes) > GroupRemovalReasonMax {
		runes = runes[:GroupRemovalReasonMax]
	}
	return string(runes)
}
