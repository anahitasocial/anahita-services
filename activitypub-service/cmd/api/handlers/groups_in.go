package handlers

import (
	"context"
	"encoding/json"
	"html"
	"log"
	"regexp"
	"strings"

	"activitypub/ap"
	"activitypub/data/repositories"
	"activitypub/remote"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/federation"
	"anahita-libs/moderation"
)

// Groups of other servers (roadmap row 73), as FEP-1b12 has them: a `Group`
// that its members' posts are written in, and that repeats them to its
// followers as an `Announce`. Followed here like a person; what it repeats
// is kept on it, written by whoever wrote it, and never made to look like
// something the group wrote itself.

// groupRepeats is what a group elsewhere repeated (its `Announce`): the post
// is read from its own server and kept on the group, if it is one this
// installation keeps, or the post is taken down when the group repeats its
// deletion. What else it says is not done.
func (h *Handlers) groupRepeats(ctx context.Context, group *entities.AnahitaNode, kept *repositories.RemoteActor, activity *ap.Activity) error {
	inner := activity.Inner()
	if inner == nil {
		// Only the address of what it repeats.
		return h.keepGroupPost(ctx, group, activity.ObjectID())
	}
	switch inner.Type {
	case "Create", "Update":
		return h.keepGroupPost(ctx, group, inner.ObjectID())
	case "Note", "Page", "Article":
		return h.keepGroupPost(ctx, group, inner.ID)
	case "Delete":
		if h.Site.IsOurs(inner.ObjectID()) {
			return h.removedByGroupThere(group, inner.ObjectID(), inner.SummaryText())
		}
		return h.takeDown(kept, inner.ObjectID())
	}
	return nil
}

// Removals is what deletes a post made here, as its deletion here is made:
// its thread with it, and said to have gone (graph-grpc's medium Delete).
type Removals interface {
	Delete(id int64, viewer *entities.Viewer) error
}

// removedByGroupThere is a post made here in a group of another server, or
// a reply here in one of its threads, that the group removed, as its
// moderators do: it goes here too, in the group's name, so that the group
// reads the same on both servers (roadmap row 73; the user, 2026-12-11).
// Nothing else sent from elsewhere removes what was made here.
//
// Its author is told, naming the group, with the reason its moderator gave
// (the Delete's summary), as Lemmy tells its own (roadmap row 158 of
// anahita-web, item 9): the graph does, seeing the group as the remover.
func (h *Handlers) removedByGroupThere(group *entities.AnahitaNode, address, reason string) error {
	if h.Removals == nil {
		return nil
	}
	post := h.answeredHere(address)
	if post == nil || post.IsRemote() {
		return nil
	}
	inGroup := post.OwnerID == group.ID && post.OwnerType == constants.NodeActorActivityPubGroupEntityType
	if !inGroup && post.RootID > 0 {
		inGroup = h.groupOwnsThread(group.ID, post.RootID)
	}
	if !inGroup {
		return nil
	}
	remover := entities.NewViewer()
	remover.ID = group.ID
	remover.Moderation.Reason = plainReason(reason)
	return h.Removals.Delete(post.ID, remover)
}

// inlineTags are those inside a line of text, taken out with nothing in
// their place: "<b>Off topic</b>:" is "Off topic:".
var inlineTags = regexp.MustCompile(`(?i)</?(a|abbr|b|code|del|em|i|ins|mark|s|small|span|strong|sub|sup|u)\b[^>]*>`)

// plainReason is a moderator's reason as text: tags taken out, a line's
// own with nothing and the rest with a space, entities read, spaces made
// one, and kept short.
func plainReason(reason string) string {
	reason = inlineTags.ReplaceAllString(reason, "")
	words := strings.Fields(html.UnescapeString(tags.ReplaceAllString(reason, " ")))
	return moderation.CutReason(strings.Join(words, " "))
}

// groupAnnounced is a group repeating something, here where it is followed.
func (h *Handlers) groupAnnounced(ctx context.Context, group *entities.AnahitaNode, kept *repositories.RemoteActor, activity *ap.Activity) error {
	// Only what somebody here follows is kept, as anybody's is.
	followed, err := h.Follows.IsFollowedFromHere(group.ID)
	if err != nil || !followed {
		return err
	}
	return h.groupRepeats(ctx, group, kept, activity)
}

// keepGroupPost keeps a post that a group repeated: read from the server it
// is on, which must be its author's own, and only when it is public and
// names the group as its audience. Its author is kept as a person of another
// server, and the group owns it. A reply, a comment in the group's thread,
// is kept under what it answers, and is its author's own.
func (h *Handlers) keepGroupPost(ctx context.Context, group *entities.AnahitaNode, address string) error {
	if address == "" || len(address) > 512 || h.Site.IsOurs(address) {
		return nil
	}
	note, author, err := h.fetchGroupPost(ctx, group.URI, address)
	if err != nil || note == nil || author == nil {
		return err
	}
	if note.IsReply() {
		parent := h.inGroupThread(group.ID, note.Answers())
		if parent == nil {
			return nil
		}
		return h.store(author.ID, note, parent.ID)
	}
	return h.storeAs(group.ID, author.ID, note, 0)
}

// inGroupThread is what a reply answers, when it is here and in the thread
// of a post that group owns, open to everybody; or nil.
func (h *Handlers) inGroupThread(groupID int64, answers string) *entities.AnahitaNode {
	parent := h.answeredHere(answers)
	if parent == nil {
		return nil
	}
	root := parent
	if parent.RootID > 0 {
		var err error
		if root, err = h.Nodes.Read(parent.RootID); err != nil || root == nil || root.ID == 0 {
			return nil
		}
	}
	if root.OwnerID != groupID || root.OwnerType != constants.NodeActorActivityPubGroupEntityType ||
		!root.Enabled || root.Access != constants.AnahitaAccessPublic {
		return nil
	}
	return parent
}

// fetchGroupPost reads a post a group repeated from the server it is on, and
// says whether it may be kept in that group: its author's own, public, and
// addressed to the group, or a reply, which keepGroupPost finds in the
// group's thread. The author is kept as a person.
func (h *Handlers) fetchGroupPost(ctx context.Context, groupURI, address string) (*ap.ReceivedNote, *entities.AnahitaNode, error) {
	if h.Fetcher == nil || (h.Blocks != nil && h.Blocks.IsBlocked(hostOf(address))) {
		return nil, nil, nil
	}

	var note ap.ReceivedNote
	if _, err := h.Fetcher.Object(ctx, address, &note); err != nil {
		// Gone, private, or a server that is away: nothing to keep.
		log.Printf("a post a group repeated, at %s, could not be read: %v", address, err)
		return nil, nil, nil
	}
	// A post in a group: a Note, or a Page or an Article, which have a
	// title (groupPost).
	if !groupPost(note.Type) || note.ID == "" || !sameHost(note.ID, address) || len(note.ID) > 512 {
		return nil, nil, nil
	}
	if !note.IsPublic() || !sameHost(note.Author(), note.ID) || h.accountRefused(note.Author()) {
		return nil, nil, nil
	}
	// A reply is the group's by its thread, which is checked where it is
	// kept: a comment need not name the group (Pixelfed's do not).
	if note.AnnouncedCollection() != "" || (!note.IsReply() && !note.Addressed(groupURI)) {
		return nil, nil, nil
	}

	writer, err := remote.Fetch(ctx, h.Fetcher, note.Author(), h.Site.IsOurs)
	if err != nil || writer == nil || writer.Group {
		return nil, nil, nil
	}
	author, err := h.known(ctx, writer)
	if err != nil || author == nil {
		return nil, nil, err
	}
	return &note, author, nil
}

// groupPost says whether a post of this type may be one in a group: a Note,
// a post with no title; a Page, which Lemmy and Pixelfed send for one with a
// title; or an Article, which NodeBB sends for a topic, always titled. A
// Page or an Article is kept only as a post in a group (keepNote).
func groupPost(kind string) bool {
	return kind == "Note" || kind == "Page" || kind == "Article"
}

// pageContent is the words of a post as they are kept. The title of a Page
// or an Article is its first line, as Lemmy and the forums have it, unless
// its words begin with it already. Pixelfed's pictures in a group have
// "Photo" or "Photos" for a title, which says nothing, so it is not kept.
func pageContent(note *ap.ReceivedNote) string {
	name := strings.TrimSpace(note.Name)
	if note.Type == "Note" || name == "" || name == "Photo" || name == "Photos" {
		return note.Content
	}
	if strings.HasPrefix(strings.TrimSpace(federation.PostToMarkdown(note.Content)), name) {
		return note.Content
	}
	return "<p>" + html.EscapeString(name) + "</p>" + note.Content
}

// backfillGroup keeps what a group repeated lately, when it is first
// followed: the Announces in its outbox, as backfill reads a person's posts.
func (h *Handlers) backfillGroup(ctx context.Context, kept *repositories.RemoteActor, items []json.RawMessage) {
	group, err := h.Nodes.Read(kept.NodeID)
	if err != nil || group == nil || group.ID == 0 {
		return
	}
	kept2 := 0
	for _, item := range items {
		if kept2 >= backfillNotes {
			break
		}
		var activity ap.Activity
		if len(item) == 0 || item[0] != '{' || json.Unmarshal(item, &activity) != nil || activity.Type != "Announce" {
			continue
		}
		// A deletion is not something to be read back in.
		if inner := activity.Inner(); inner != nil && inner.Type == "Delete" {
			continue
		}
		if err := h.groupRepeats(ctx, group, kept, &activity); err != nil {
			log.Printf("backfill of group %s: %v", kept.URI, err)
			continue
		}
		kept2++
	}
}

// The kind of a node, for what is kept of a group.
func isGroupNode(node *entities.AnahitaNode) bool {
	return node != nil && node.Type == constants.NodeActorActivityPubGroupEntityType
}

// ownerTypeOf is the kind of profile a post from another server is kept on:
// a person, or a group (roadmap row 73).
func ownerTypeOf(post *entities.AnahitaNode) string {
	if post.OwnerType == constants.NodeActorActivityPubGroupEntityType {
		return post.OwnerType
	}
	return constants.NodeActorActivityPubPersonEntityType
}

// groupKeeping is the group of another server that a post is kept on here,
// written by this author, or 0: a post its group repeated, which its author
// may change.
func (h *Handlers) groupKeeping(address string, authorID int64) int64 {
	was, err := h.Nodes.ReadByURI(address)
	if err != nil || was == nil || was.ID == 0 {
		return 0
	}
	if was.OwnerType != constants.NodeActorActivityPubGroupEntityType || was.CreatedBy != authorID {
		return 0
	}
	return was.OwnerID
}

// groupOwnsThread says whether a group of another server owns the post a
// thread began with.
func (h *Handlers) groupOwnsThread(groupID, rootID int64) bool {
	root, err := h.Nodes.Read(rootID)
	return err == nil && root != nil && root.OwnerID == groupID &&
		root.OwnerType == constants.NodeActorActivityPubGroupEntityType
}
