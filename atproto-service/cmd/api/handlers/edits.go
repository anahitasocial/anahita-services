package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"reflect"
	"strings"
	"time"

	"atproto/bsky"
	"atproto/data/repositories"
)

// A post from Bluesky changed there (roadmap row 219).
//
// Bluesky lets a post be changed in its first five minutes, once, and
// only in its words, their languages, its labels added to and its
// pictures' alt text (bsky/edit.go). The server that holds the account
// writes whatever it is given, so a change heard of is checked here as
// Bluesky checks it, and one Bluesky would not show is not taken: the post
// stays here as it is there.
//
// What is checked against is kept beside the post's words, under its own
// key: a fingerprint of what may not change, the labels it had, and
// whether it was changed already.

const editMetaKey = "bluesky_edit"

type editMark struct {
	Fixed  string   `json:"fixed"`
	Labels []string `json:"labels,omitempty"`
	Edited bool     `json:"edited,omitempty"`
}

// editMarkOf is what was kept of a post to check a change against. Empty
// for a post kept before it was kept.
func editMarkOf(meta []byte) editMark {
	mark := editMark{}
	if len(meta) == 0 {
		return mark
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal(meta, &fields) != nil {
		return mark
	}
	if raw, ok := fields[editMetaKey]; ok {
		_ = json.Unmarshal(raw, &mark)
	}
	return mark
}

// withEditMark is a post's meta with what to check a change against.
func withEditMark(meta []byte, mark editMark) []byte {
	if mark.Fixed == "" {
		return meta
	}
	fields := map[string]json.RawMessage{}
	if len(meta) > 0 {
		_ = json.Unmarshal(meta, &fields)
	}
	raw, err := json.Marshal(mark)
	if err != nil {
		return meta
	}
	fields[editMetaKey] = raw
	out, err := json.Marshal(fields)
	if err != nil {
		return meta
	}
	return out
}

// editTaken says whether a post kept here, `was` as it was first kept and
// posted at `posted`, may become `now` at `at`, as Bluesky allows: the
// first change, in its first five minutes, of what may change.
func editTaken(was editMark, posted time.Time, now *bsky.Post, at time.Time) bool {
	return !was.Edited && bsky.InEditWindow(posted, at) && bsky.EditAllowed(was.Fixed, was.Labels, now)
}

// markOf is what to keep of a post to check its next change against:
// the fingerprint of what was first kept, and its labels as they are now,
// which may only have grown.
func markOf(was editMark, now *bsky.Post, edited bool) editMark {
	fixed := was.Fixed
	if fixed == "" {
		fixed = now.Fixed()
	}
	return editMark{Fixed: fixed, Labels: now.LabelValues(), Edited: was.Edited || edited}
}

// oneLineEnd is words with every line ended as the graph stores them.
func oneLineEnd(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// A post written to Bluesky from here, changed here (roadmap row 219).
//
// Changed in its first five minutes there, for the first time, it is
// written again under its name, as it is now, when only what Bluesky lets
// change has changed. Later, or anything else, and it stays there as it
// was, as before: taking it down to post it again would lose its likes,
// reposts and replies.

// changedHere has a post that went to Bluesky written again there, if it
// still may be.
func (h *Handlers) changedHere(ctx context.Context, account *repositories.Account, localID int64, subject string, nodeID int64) error {
	sent, err := h.Sent.Read(repositories.SentPost, localID, account.PersonID)
	if err != nil || sent == nil || sent.EditedAt != nil || !bsky.InEditWindow(sent.CreatedAt, h.now()) {
		return err
	}
	return h.enqueue(ctx, account.PersonID, &write{
		Op: "edit", Collection: bsky.PostCollection, RKey: sent.RKey, Subject: subject, NodeID: nodeID,
	})
}

// writeEdit writes a post again as it is now, over what is there, when
// Bluesky allows the change; and nothing when nothing changed.
func (h *Handlers) writeEdit(ctx context.Context, account *repositories.Account, token string, w *write) error {
	sent, err := h.Sent.ReadByName(account.DID, repositories.SentPost, w.RKey)
	if err != nil || sent == nil || sent.EditedAt != nil || !bsky.InEditWindow(sent.CreatedAt, h.now()) {
		return err
	}
	there, err := h.Writer.GetRecord(ctx, account.PDS, account.DID, w.Collection, w.RKey)
	if errors.Is(err, bsky.ErrNobody) {
		// Taken away there meanwhile.
		return nil
	}
	if err != nil {
		return err
	}
	record, rest, err := h.record(ctx, w, func(content []byte, mimeType string) (*bsky.OutBlob, error) {
		return h.Writer.UploadBlob(ctx, account.PDS, token, content, mimeType)
	}, func(ctx context.Context, size int64, read bsky.VideoPart) (*bsky.OutBlob, error) {
		return h.Writer.UploadVideo(ctx, account.PDS, token, size, read)
	})
	if err != nil || record == nil {
		return err
	}

	was, now, same, err := comparePosts(there, record)
	if err != nil {
		return err
	}
	if !same {
		if !bsky.EditAllowed(was.Fixed(), was.LabelValues(), now) {
			log.Printf("a post of %d changed here stays as it was on Bluesky: more changed than Bluesky lets change (%s)", account.PersonID, w.RKey)
			return nil
		}
		if err := h.Writer.CreateRecord(ctx, account.PDS, token, account.DID, w.Collection, w.RKey, record); err != nil {
			return err
		}
	}
	// The parts after it, of a note that goes as a thread of its own
	// (roadmap row 224 of anahita-web): changed with it, as many as its
	// words now need, written or taken away.
	parts, err := h.writeParts(ctx, account, token, w, rest, true)
	if err != nil {
		return err
	}
	if same && !parts {
		return nil
	}
	return h.Sent.MarkEdited(sent.ID)
}

// comparePosts reads a post as it is there and as it would be written
// now, and says whether they are the same.
func comparePosts(there map[string]any, record any) (was, now *bsky.Post, same bool, err error) {
	thereJSON, err := json.Marshal(there)
	if err != nil {
		return nil, nil, false, err
	}
	recordJSON, err := json.Marshal(record)
	if err != nil {
		return nil, nil, false, err
	}
	var a, b any
	if err := json.Unmarshal(thereJSON, &a); err != nil {
		return nil, nil, false, err
	}
	if err := json.Unmarshal(recordJSON, &b); err != nil {
		return nil, nil, false, err
	}
	was, now = &bsky.Post{}, &bsky.Post{}
	if err := json.Unmarshal(thereJSON, was); err != nil {
		return nil, nil, false, err
	}
	if err := json.Unmarshal(recordJSON, now); err != nil {
		return nil, nil, false, err
	}
	return was, now, reflect.DeepEqual(a, b), nil
}
