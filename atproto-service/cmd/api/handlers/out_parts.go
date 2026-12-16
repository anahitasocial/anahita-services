package handlers

import (
	"context"
	"errors"

	"atproto/bsky"
	"atproto/data/repositories"
)

// A note too long for one post on Bluesky (roadmap row 224 of
// anahita-web).
//
// It goes there as a thread of its own: the post itself, with its
// pictures, its video, its quote or the card of its link, and the rest of
// its words in the parts after it, each answering the one before. It is
// never cut with a link back to the rest here. Each part is remembered as
// the post is, by its name there, with its number: so that writing it
// again writes the same parts, deleting the note here deletes them all
// there, and Bluesky telling of them knows them for this installation's
// own.
//
// The web app splits a note going to Bluesky before it is posted, and
// whoever reads it there reads one thread either way; this is for a note
// that comes some other way, by the API or from an older page.

// writeParts writes the parts after a post that was just written, `rest`,
// each answering the one before, the first answering the post; and takes
// away any written before that are no longer needed, when the note was
// changed. With `edit`, a part that is there already as it would be
// written is left as it is. Says whether anything was written or taken
// away.
func (h *Handlers) writeParts(ctx context.Context, account *repositories.Account, token string, w *write, rest []*bsky.OutPost, edit bool) (bool, error) {
	written, err := h.Sent.Parts(w.NodeID, account.PersonID)
	if err != nil {
		return false, err
	}
	changed := false

	if len(rest) > 0 {
		parent, root, err := h.Writer.RecordRefOf(ctx, account.PDS, bsky.PostURI(account.DID, w.RKey))
		if err != nil {
			return false, err
		}
		for i, part := range rest {
			number := i + 1
			sent, err := h.partSent(account, w.NodeID, number, written)
			if err != nil {
				return changed, err
			}
			part.Reply = &bsky.OutReply{Root: *root, Parent: *parent}
			if !edit || !h.partIsThere(ctx, account, sent.RKey, part) {
				if err := h.Writer.CreateRecord(ctx, account.PDS, token, account.DID, bsky.PostCollection, sent.RKey, part); err != nil {
					return changed, err
				}
				changed = true
			}
			if parent, _, err = h.Writer.RecordRefOf(ctx, account.PDS, bsky.PostURI(account.DID, sent.RKey)); err != nil {
				return changed, err
			}
		}
	}

	// Parts no longer needed: the note was changed and is shorter.
	for _, sent := range written {
		if sent.Part <= len(rest) {
			continue
		}
		if err := h.Writer.DeleteRecord(ctx, account.PDS, token, account.DID, bsky.PostCollection, sent.RKey); err != nil {
			return changed, err
		}
		if err := h.Sent.Delete(sent.ID); err != nil {
			return changed, err
		}
		changed = true
	}
	return changed, nil
}

// partSent is what is remembered of a part, remembered now, under a name
// of its own, when it was not before: so that writing it again, after a
// try that failed, writes it under the same name.
func (h *Handlers) partSent(account *repositories.Account, localID int64, number int, written []*repositories.Sent) (*repositories.Sent, error) {
	for _, sent := range written {
		if sent.Part == number {
			return sent, nil
		}
	}
	sent := &repositories.Sent{
		Kind: repositories.SentPost, PersonID: account.PersonID, LocalID: localID, Part: number,
		DID: account.DID, RKey: bsky.NewTID(),
	}
	begun, err := h.Sent.Begin(sent)
	if err != nil || begun {
		return sent, err
	}
	// Remembered meanwhile by another copy of this service.
	parts, err := h.Sent.Parts(localID, account.PersonID)
	if err != nil {
		return nil, err
	}
	for _, each := range parts {
		if each.Part == number {
			return each, nil
		}
	}
	return nil, errors.New("a part of a post was neither remembered nor found")
}

// partIsThere says whether a part is on Bluesky as it would be written.
func (h *Handlers) partIsThere(ctx context.Context, account *repositories.Account, rkey string, part *bsky.OutPost) bool {
	there, err := h.Writer.GetRecord(ctx, account.PDS, account.DID, bsky.PostCollection, rkey)
	if err != nil {
		return false
	}
	_, _, same, err := comparePosts(there, part)
	return err == nil && same
}

// lastPartOf is the last part of a post written from here as a thread of
// its own, where an answer to it goes, so that the thread goes on in one
// line; the post itself when it has no parts, or when they cannot be read.
func (h *Handlers) lastPartOf(ctx context.Context, post *bsky.Ref) *bsky.Ref {
	did, rkey, ok := bsky.ParsePostURI(post.URI)
	if !ok {
		return post
	}
	sent, err := h.Sent.ReadByName(did, repositories.SentPost, rkey)
	if err != nil || sent == nil || sent.Part > 0 {
		return post
	}
	parts, err := h.Sent.Parts(sent.LocalID, sent.PersonID)
	if err != nil || len(parts) == 0 {
		return post
	}
	account, err := h.Accounts.Read(sent.PersonID)
	if err != nil || account == nil || account.PDS == "" {
		return post
	}
	last := parts[len(parts)-1]
	ref, _, err := h.Writer.RecordRefOf(ctx, account.PDS, bsky.PostURI(last.DID, last.RKey))
	if err != nil {
		return post
	}
	return ref
}

// takeBackParts forgets the parts written after a post and has them
// removed.
func (h *Handlers) takeBackParts(ctx context.Context, localID int64) error {
	parts, err := h.Sent.Parts(localID, 0)
	if err != nil {
		return err
	}
	for _, sent := range parts {
		if err := h.Sent.Delete(sent.ID); err != nil {
			return err
		}
		if err := h.enqueue(ctx, sent.PersonID, &write{Op: "delete", Collection: bsky.PostCollection, RKey: sent.RKey}); err != nil {
			return err
		}
	}
	return nil
}
