package ap

import (
	"encoding/json"

	"anahita-libs/moderation"
)

// Activity is something done, as it arrives from another server: somebody
// followed, somebody took a follow back. Only what is acted on is read;
// the rest of what a server sends is left where it is.
type Activity struct {
	ID     string          `json:"id"`
	Type   string          `json:"type"`
	Actor  json.RawMessage `json:"actor"`
	Object json.RawMessage `json:"object"`
	// Where it went: in a Move, the account moved to.
	Target json.RawMessage `json:"target,omitempty"`
	// What came of it: in an Accept of a QuoteRequest, the stamp.
	Result json.RawMessage `json:"result,omitempty"`
	// When it was done, when said: a repost read from an outbox is dated by
	// it (roadmap row 218).
	Published string `json:"published,omitempty"`
	// Why, in a group moderator's Delete: Lemmy's reason for a removal
	// (roadmap row 158 of anahita-web, item 9). Sent as text, perhaps empty.
	Summary json.RawMessage `json:"summary,omitempty"`
	// The whole of it, as it was sent: what a group here repeats of it
	// (roadmap row 73, phase 4). Never read from the JSON itself.
	Raw json.RawMessage `json:"-"`
}

// ResultID is the address of what came of it.
func (a *Activity) ResultID() string { return idOf(a.Result) }

// ActorID is who did it. Sent as an address, or as a description with one.
func (a *Activity) ActorID() string { return idOf(a.Actor) }

// ObjectID is the address of what it was done to.
func (a *Activity) ObjectID() string { return idOf(a.Object) }

// TargetID is where it went, in a Move the account moved to.
func (a *Activity) TargetID() string { return idOf(a.Target) }

// SummaryText is its summary when sent as text, or empty.
func (a *Activity) SummaryText() string {
	var text string
	if len(a.Summary) == 0 || json.Unmarshal(a.Summary, &text) != nil {
		return ""
	}
	return text
}

// Inner is what it was done to, when that is itself something done: the
// Follow inside an Undo or an Accept. Nil when it is only an address.
func (a *Activity) Inner() *Activity {
	var inner Activity
	if len(a.Object) == 0 || a.Object[0] != '{' || json.Unmarshal(a.Object, &inner) != nil {
		return nil
	}
	return &inner
}

// idOf reads an address sent as itself or as the id of an object.
func idOf(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var address string
	if json.Unmarshal(raw, &address) == nil {
		return address
	}
	var object struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &object) == nil {
		return object.ID
	}
	return ""
}

// Sent is something done, as it is sent to another server.
type Sent struct {
	Context any    `json:"@context"`
	ID      string `json:"id"`
	Type    string `json:"type"`
	Actor   string `json:"actor"`
	Object  any    `json:"object"`
	// Who it is for, when it says: an answer to an event elsewhere names
	// the organiser, as Friendica's do.
	To []string `json:"to,omitempty"`
}

// Moved is a Move: `actor` here moved to `target`.
type Moved struct {
	Context any    `json:"@context"`
	ID      string `json:"id"`
	Type    string `json:"type"`
	Actor   string `json:"actor"`
	Object  string `json:"object"`
	Target  string `json:"target"`
}

// NewMove says somebody here moved their account to another.
func NewMove(id, actor, target string) *Moved {
	return &Moved{Context: contextActivityStreams, ID: id, Type: "Move", Actor: actor, Object: actor, Target: target}
}

// FollowRef is a follow as it is quoted back to whoever asked for it.
type FollowRef struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Actor  string `json:"actor"`
	Object string `json:"object"`
}

// NewAccept says yes to a follow: `actor` here accepts the Follow that
// `follower`, elsewhere, sent. The follow is quoted whole, because servers
// match the answer to the question by what is in it.
func NewAccept(id, actor, follower, followID string) *Sent {
	return &Sent{
		Context: contextActivityStreams,
		ID:      id,
		Type:    "Accept",
		Actor:   actor,
		Object:  FollowRef{ID: followID, Type: "Follow", Actor: follower, Object: actor},
	}
}

// NewFollow asks to follow: `actor` here, of `object` elsewhere.
func NewFollow(id, actor, object string) *Sent {
	return &Sent{Context: contextActivityStreams, ID: id, Type: "Follow", Actor: actor, Object: object}
}

// NewUndoFollow takes a follow back, quoting the Follow that asked for it.
func NewUndoFollow(id, actor, object, followID string) *Sent {
	return &Sent{
		Context: contextActivityStreams,
		ID:      id,
		Type:    "Undo",
		Actor:   actor,
		Object:  FollowRef{ID: followID, Type: "Follow", Actor: actor, Object: object},
	}
}

// NewBlock says somebody here blocks somebody elsewhere. Mastodon and what
// speaks to it stop showing them the blocker's posts and stop them
// answering, and end any follow between the two.
func NewBlock(id, actor, object string) *Sent {
	return &Sent{Context: contextActivityStreams, ID: id, Type: "Block", Actor: actor, Object: object}
}

// NewUndoBlock takes a block back, quoting the Block.
func NewUndoBlock(id, actor, object, blockID string) *Sent {
	return &Sent{
		Context: contextActivityStreams,
		ID:      id,
		Type:    "Undo",
		Actor:   actor,
		Object:  FollowRef{ID: blockID, Type: "Block", Actor: actor, Object: object},
	}
}

// NewLike says somebody here likes something elsewhere.
func NewLike(id, actor, object string) *Sent {
	return &Sent{Context: contextActivityStreams, ID: id, Type: "Like", Actor: actor, Object: object}
}

// NewUndoLike takes a like back, quoting the Like that made it.
func NewUndoLike(id, actor, object, likeID string) *Sent {
	return &Sent{
		Context: contextActivityStreams,
		ID:      id,
		Type:    "Undo",
		Actor:   actor,
		Object:  FollowRef{ID: likeID, Type: "Like", Actor: actor, Object: object},
	}
}

// Announced is a repost, as it is sent: what Mastodon calls a boost.
type Announced struct {
	Context   any      `json:"@context,omitempty"`
	ID        string   `json:"id"`
	Type      string   `json:"type"`
	Actor     string   `json:"actor"`
	Published string   `json:"published,omitempty"`
	To        []string `json:"to,omitempty"`
	Cc        []string `json:"cc,omitempty"`
	Object    string   `json:"object,omitempty"`
}

// NewAnnounce says somebody here reposted something: to everybody, with
// their followers, and whoever wrote it when they are elsewhere, named as
// who it is for.
func NewAnnounce(id, actor, object, published string, cc ...string) *Announced {
	return &Announced{
		Context: contextActivityStreams, ID: id, Type: "Announce", Actor: actor,
		Published: published, To: []string{Public}, Cc: cc, Object: object,
	}
}

// NewGroupAnnounce is a group here repeating to its followers something
// done in it: the Create, Update or Delete of a post, whole inside it, as
// FEP-1b12 has a group do (roadmap row 73, phase 3).
func NewGroupAnnounce(id, group, followers string, activity any) *Posted {
	return &Posted{
		Context: contextActivityStreams, ID: id, Type: "Announce", Actor: group,
		To: []string{Public}, Cc: []string{followers}, Object: activity,
	}
}

// Moderated is something a group's admin did in it, as FEP-1b12 groups say
// it (roadmap row 73, phase 4): a post removed from it, or somebody banned
// from it, with the group as the audience; and the group repeats it.
type Moderated struct {
	Context  any      `json:"@context,omitempty"`
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Actor    string   `json:"actor"`
	To       []string `json:"to"`
	Cc       []string `json:"cc,omitempty"`
	Audience string   `json:"audience,omitempty"`
	Object   any      `json:"object"`
	Target   string   `json:"target,omitempty"`
	// Said, even empty, of a removal: Lemmy and Pixelfed take a Delete
	// with a summary for a moderator's, not its author's.
	Summary *string `json:"summary,omitempty"`
}

func moderated(id, kind, actor, group string, object any) *Moderated {
	return &Moderated{
		Context: contextActivityStreams, ID: id, Type: kind, Actor: actor,
		To: []string{Public}, Cc: []string{group}, Audience: group, Object: object,
	}
}

// NewGroupRemoval is a group's admin removing a post or a reply from it.
func NewGroupRemoval(id, actor, group, object string) *Moderated {
	removal := moderated(id, "Delete", actor, group, object)
	summary := moderation.GroupRemovalSummary
	removal.Summary = &summary
	return removal
}

// NewGroupBlock is a group's admin banning somebody from it: a Block with
// the group as its target, as Lemmy and Pixelfed send.
func NewGroupBlock(id, actor, group, person string) *Moderated {
	block := moderated(id, "Block", actor, group, person)
	block.Target = group
	return block
}

// NewGroupUnblock takes a ban back, quoting the Block.
func NewGroupUnblock(id, actor, group string, block *Moderated) *Moderated {
	quoted := *block
	quoted.Context = nil
	return moderated(id, "Undo", actor, group, &quoted)
}

// NewUndoAnnounce takes a repost back, quoting the Announce by its name and
// what it reposted, which Pixelfed asks for before it lets a repost go.
func NewUndoAnnounce(id, actor, announceID, reposted string) *Sent {
	return &Sent{
		Context: contextActivityStreams,
		ID:      id,
		Type:    "Undo",
		Actor:   actor,
		Object:  Announced{ID: announceID, Type: "Announce", Actor: actor, Object: reposted},
	}
}

// NewReject says no to one, the same way.
func NewReject(id, actor, follower, followID string) *Sent {
	sent := NewAccept(id, actor, follower, followID)
	sent.Type = "Reject"
	return sent
}

// Flagged is a Flag: a report, from this server, of a profile there and
// some of its posts (roadmap row 177). Mastodon, Vernissage and Pixelfed
// read it as this: `object` the profile, then the posts; `content` the
// words. Whoever reported it here is never named.
type Flagged struct {
	Context any      `json:"@context"`
	ID      string   `json:"id"`
	Type    string   `json:"type"`
	Actor   string   `json:"actor"`
	Object  []string `json:"object"`
	Content string   `json:"content,omitempty"`
}

// NewFlag reports `objects`, the profile first, as `actor`, the server.
func NewFlag(id, actor string, objects []string, content string) *Flagged {
	return &Flagged{
		Context: contextActivityStreams, ID: id, Type: "Flag",
		Actor: actor, Object: objects, Content: content,
	}
}
