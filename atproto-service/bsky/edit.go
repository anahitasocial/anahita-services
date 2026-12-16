package bsky

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"
)

// Changing a post on Bluesky (roadmap row 219).
//
// A post may be changed in its first five minutes, once: its words, their
// languages, where in them its links, mentions and hashtags are, and its
// pictures' alt text. Content labels may be added, not taken away.
// Anything else stays as it was posted. The rule is Bluesky's AppView's
// (atproto, packages/bsky, post-edit.ts); the server that holds the
// account writes any change it is given, so whoever reads the change
// checks it again, as this installation does.

// EditWindow is how long after it is posted a post may be changed.
const EditWindow = 5 * time.Minute

// postRecord is a Post without its own way of being read, for reading it.
type postRecord Post

// UnmarshalJSON reads a post and keeps the record as it came, for what
// may not change in it to be told apart from what may.
func (p *Post) UnmarshalJSON(data []byte) error {
	var read postRecord
	if err := json.Unmarshal(data, &read); err != nil {
		return err
	}
	*p = Post(read)
	p.raw = append(json.RawMessage(nil), data...)
	return nil
}

// Fixed is a fingerprint of what of a post may not be changed: the record
// without its words, their languages, its labels, where in its words its
// links, mentions and hashtags are, and its pictures' alt text. Two
// versions of a post with the same fingerprint differ only in what may be
// changed. "" when the record cannot be read.
func (p *Post) Fixed() string {
	raw := p.raw
	if len(raw) == 0 {
		var err error
		if raw, err = json.Marshal(postRecord(*p)); err != nil {
			return ""
		}
	}
	var tree map[string]any
	if json.Unmarshal(raw, &tree) != nil || tree == nil {
		return ""
	}
	for _, key := range []string{"$type", "text", "langs", "labels"} {
		delete(tree, key)
	}
	if facets, ok := tree["facets"].([]any); ok {
		for _, facet := range facets {
			if each, ok := facet.(map[string]any); ok {
				delete(each, "index")
			}
		}
	}
	withoutKey(tree, "alt")
	// The keys of a map are written in order, so the same record is
	// always written the same.
	canonical, err := json.Marshal(pruned(tree))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

// LabelValues are the content labels a post's author gave it.
func (p *Post) LabelValues() []string {
	if p.Labels == nil {
		return nil
	}
	var values []string
	for _, each := range p.Labels.Values {
		if each.Val != "" {
			values = append(values, each.Val)
		}
	}
	return values
}

// EditAllowed says whether a post that was `was` may now be `now`, as
// Bluesky allows: nothing changed that may not change, and no label taken
// away. When it was posted, and whether it was changed already, are the
// caller's to know.
func EditAllowed(wasFixed string, wasLabels []string, now *Post) bool {
	if wasFixed == "" || now == nil || now.Fixed() != wasFixed {
		return false
	}
	have := map[string]bool{}
	for _, label := range now.LabelValues() {
		have[label] = true
	}
	for _, label := range wasLabels {
		if !have[label] {
			return false
		}
	}
	return true
}

// InEditWindow says whether a post posted at `posted` may still be changed
// at `at`.
func InEditWindow(posted, at time.Time) bool {
	return !at.Before(posted) && !at.After(posted.Add(EditWindow))
}

func withoutKey(value any, key string) {
	switch each := value.(type) {
	case []any:
		for _, child := range each {
			withoutKey(child, key)
		}
	case map[string]any:
		delete(each, key)
		for _, child := range each {
			withoutKey(child, key)
		}
	}
}

// pruned is a value with what is empty in it left out, as Bluesky leaves
// it out before comparing: an empty list or object is the same as none.
func pruned(value any) any {
	switch each := value.(type) {
	case []any:
		if len(each) == 0 {
			return nil
		}
		for i, child := range each {
			each[i] = pruned(child)
		}
		return each
	case map[string]any:
		for key, child := range each {
			if p := pruned(child); p == nil {
				delete(each, key)
			} else {
				each[key] = p
			}
		}
		if len(each) == 0 {
			return nil
		}
		return each
	}
	return value
}
