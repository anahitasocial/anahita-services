package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/site"

	sq "github.com/Masterminds/squirrel"
)

// What comes from another server: a person followed on Mastodon or Bluesky,
// and what they post.
//
// They are kept as nodes like any other, so that a feed, a follow and a
// block need to know nothing new. What makes one of them not ours is its
// URI, what it is called where it lives, and that is all this file is
// about: a node with a URI is only ever written here, and nothing here ever
// writes a node without one.
//
// THE SERVICES THAT CALL THIS READ THE INTERNET. A fault in one of them, or
// something sent to one by somebody who means harm, must not be able to
// reach what was made here. So what may be kept is narrow, and it is
// narrowed here and not left to the caller:
//
//   - only a person of another server, or a post of theirs: a note, or a
//     photo post, which is a note that came with pictures;
//   - a note only on the profile of a person of another server, and by
//     them: nothing arrives as written by somebody here, or on a profile
//     here;
//   - a note may answer another: a post that is here, enabled and not
//     removed, whoever wrote it. It is then a reply like any other, in that
//     post's thread and seen by whoever may see the thread's root, never by
//     more. What it answers is settled when it is first kept and does not
//     change;
//   - only under an address that is not one of this installation's own;
//   - a node that is known is brought up to date in its words and nothing
//     else. What kind of thing it is, whose it is and what it is called
//     there never change.

const (
	// The longest URI kept. The column's width.
	remoteURIMax = 512
	// What a remote person or post is open to: everybody who may read the
	// site. Only what is public elsewhere is ever fetched.
	remoteAccess = "public"
)

var (
	ErrRemoteURI      = errors.New("what comes from another server needs the address it has there: https or at, and not one of ours")
	ErrRemoteDomain   = errors.New("what comes from another server needs the name of that server")
	ErrRemoteType     = errors.New("only a person of another server, or a post or a collection of posts, is kept from one")
	ErrRemoteAlias    = errors.New("a person of another server is called by their name and their server's")
	ErrRemoteOwner    = errors.New("a note from another server is kept on the profile of a person or a group of another server, or in a group here")
	ErrRemoteAuthor   = errors.New("a note in a group of another server is written by a person of another server")
	ErrRemoteMismatch = errors.New("what is known by that address is something else")
	ErrRemoteParent   = errors.New("a note from another server answers only a post that is here")
	ErrRemoteEvent    = errors.New("an event from another server has a start, and an end that is not before it")
)

// remoteActorTypes is the kinds of person another server has, and the
// groups it has (roadmap row 73).
var remoteActorTypes = []string{
	constants.NodeActorActivityPubPersonEntityType,
	constants.NodeActorActivityPubGroupEntityType,
	constants.NodeActorATProtoPersonEntityType,
	// An event of another server (roadmap row 200), hosted by its
	// organiser: a profile, with no handle of its own.
	constants.NodeActorActivityPubEventEntityType,
}

// remotePostTypes is the kinds of post kept from another server: a note,
// a photo post, which is what a note with pictures is here, and a
// collection or a timeline of posts (roadmap row 66, decision 48).
var remotePostTypes = []string{
	constants.NodeMediumNoteEntityType,
	constants.NodeMediumPhotoEntityType,
	constants.NodeMediumCollectionEntityType,
	constants.NodeMediumTimelineEntityType,
}

// IsRemotePostType says whether a type is one a post from another server
// is kept as.
func IsRemotePostType(nodeType string) bool {
	for _, post := range remotePostTypes {
		if nodeType == post {
			return true
		}
	}
	return false
}

// IsRemoteActorType says whether a type is a person of another server.
func IsRemoteActorType(nodeType string) bool {
	for _, remote := range remoteActorTypes {
		if nodeType == remote {
			return true
		}
	}
	return false
}

// ReadByURI retrieves a single node by what it is called on the server it
// came from. Nothing made here is found by it.
//
// No access rule, as with Read. The caller decides who is asking.
func (r *nodesRepo) ReadByURI(uri string) (*entities.AnahitaNode, error) {
	if uri == "" {
		return nil, nil
	}
	query := GetBaseSelectQuery().Where(sq.Eq{"node.uri": uri})
	return FetchNode(r.db, query)
}

const readRemoteByURI = `
SELECT id, type, COALESCE(owner_id, 0)
FROM nodes
WHERE uri = ?`

// What a reply would be under: a post that is there to be answered, and
// the thread it is in. A post that begins a thread has no root of its own.
const readRemoteParent = `
SELECT COALESCE(root_id, 0)
FROM nodes
WHERE id = ?
  AND type LIKE 'node.medium.%'
  AND enabled = 1
  AND deleted_at IS NULL`

const readRemoteOwner = `
SELECT type, uri IS NOT NULL
FROM nodes
WHERE id = ?`

// UpsertRemote keeps a person or a note from another server: added if its
// URI is new, brought up to date if it is known. It answers with the node
// and whether it was new.
func (r *nodesRepo) UpsertRemote(node *entities.AnahitaNode) (*entities.AnahitaNode, bool, error) {
	if err := r.validateRemote(node); err != nil {
		return nil, false, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	id, known, err := r.knownRemote(ctx, node)
	if err != nil {
		return nil, false, err
	}

	if !known {
		// What it answers, if anything. Asked only of a note that is new:
		// one that is known stays where it was put.
		if err := r.placeRemoteReply(ctx, node); err != nil {
			return nil, false, err
		}
		id, err = r.addRemote(ctx, node)
		// Two messages about one thing can arrive together. Whichever was
		// second finds the first one's row and brings it up to date.
		if isDuplicateOf(err, "uq_uri") {
			if id, known, err = r.knownRemote(ctx, node); err == nil && !known {
				err = ErrRemoteMismatch
			}
		}
		if err != nil {
			return nil, false, err
		}
	}

	if known {
		if err := r.editRemote(ctx, id, node); err != nil {
			return nil, false, err
		}
	}

	saved, err := r.Read(id)
	if err != nil {
		return nil, false, err
	}

	// One more note quoting the post it quotes (roadmap row 156).
	if node.QuoteID > 0 {
		if err := NewQuotesRepo(r.db).Recount(node.QuoteID); err != nil {
			return nil, false, err
		}
	}

	// A new reply is one more thing said in its thread, and under what it
	// answers.
	if !known && saved != nil && saved.RootID > 0 {
		if err := NewRepliesRepo(r.db).Recount(saved.RootID, saved.ParentID); err != nil {
			return nil, false, err
		}
	}
	return saved, !known, nil
}

// placeRemoteReply puts a note that answers something into that thing's
// thread, or refuses it. A note that answers nothing is left as it is.
func (r *nodesRepo) placeRemoteReply(ctx context.Context, node *entities.AnahitaNode) error {
	node.RootID = 0
	if IsRemoteActorType(node.Type) || node.ParentID <= 0 {
		node.ParentID = 0
		return nil
	}

	var root int64
	err := r.db.QueryRowContext(ctx, readRemoteParent, node.ParentID).Scan(&root)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrRemoteParent
	}
	if err != nil {
		return err
	}

	// Under a reply, it is in that reply's thread; under a post that begins
	// one, that post is its root.
	node.RootID = root
	if root == 0 {
		node.RootID = node.ParentID
	}
	return nil
}

const (
	readRemoteNote = `
SELECT id, COALESCE(root_id, 0), COALESCE(parent_id, 0)
FROM nodes
WHERE uri = ?
  AND owner_id = ?
  AND type IN (?, ?, ?, ?)`

	deleteRemoteNoteEdges = `
DELETE FROM edges
WHERE node_a_id = ?
   OR node_b_id = ?`

	// What hangs from it: answers to it, and, where it began a thread,
	// everything said in that thread.
	countUnderRemoteNote = `
SELECT COUNT(*)
FROM nodes
WHERE parent_id = ?
   OR root_id = ?`

	// What it said goes; that it was there, whose it was and where in the
	// thread it stood stay, as for a reply here that was removed after it
	// was answered.
	emptyRemoteNote = `
UPDATE nodes
SET body = '',
    name = '',
    meta = '',
    deleted_at = UTC_TIMESTAMP(),
    updated_at = UTC_TIMESTAMP()
WHERE id = ?
  AND uri IS NOT NULL`

	deleteRemoteNoteFiles = `
DELETE FROM photo_files
WHERE node_id = ?`

	// "uri IS NOT NULL" again, here where the row goes: never something
	// that was made here, whatever the lines above found.
	deleteRemoteNote = `
DELETE FROM nodes
WHERE id = ?
  AND uri IS NOT NULL`
)

// DeleteRemote takes away a note that came from another server, because
// its author took it away there. It says whether there was one.
//
// Only a note, only one that came from elsewhere, and only when it is asked
// for in the name of whoever it belongs to: the service that asks is passing
// on what it was sent, and what it was sent may be a lie about whose a note
// is. Whatever points at the note (a like, a save) goes with it.
//
// One that has been answered is emptied and kept, not removed: what people
// here said under it is theirs, and is not taken away because somebody on
// another server took away what they were answering. It is the same for a
// note that began a thread: nothing sent from outside removes what was
// made here.
func (r *nodesRepo) DeleteRemote(uri string, ownerID int64) (bool, error) {
	if uri == "" || ownerID <= 0 {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	var id, rootID, parentID int64
	err := r.db.QueryRowContext(ctx, readRemoteNote, uri, ownerID,
		constants.NodeMediumNoteEntityType, constants.NodeMediumPhotoEntityType,
		constants.NodeMediumCollectionEntityType, constants.NodeMediumTimelineEntityType).Scan(&id, &rootID, &parentID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	var under int
	if err := r.db.QueryRowContext(ctx, countUnderRemoteNote, id, id).Scan(&under); err != nil {
		return false, err
	}
	if under > 0 {
		if _, err := r.db.ExecContext(ctx, emptyRemoteNote, id); err != nil {
			return false, err
		}
		if rootID > 0 {
			if err := NewRepliesRepo(r.db).Recount(rootID, parentID); err != nil {
				return true, err
			}
		}
		return true, nil
	}

	if _, err := r.db.ExecContext(ctx, deleteRemoteNoteEdges, id, id); err != nil {
		return false, err
	}
	// The list of its pictures, where it had any. The pictures themselves
	// are in storage, and are removed by whoever asked for this.
	if _, err := r.db.ExecContext(ctx, deleteRemoteNoteFiles, id); err != nil {
		return false, err
	}
	result, err := r.db.ExecContext(ctx, deleteRemoteNote, id)
	if err != nil {
		return false, err
	}
	gone, err := result.RowsAffected()
	if err != nil || gone != 1 {
		return false, err
	}

	// A reply that is gone is one fewer said in its thread.
	if rootID > 0 {
		if err := NewRepliesRepo(r.db).Recount(rootID, parentID); err != nil {
			return true, err
		}
	}
	return true, nil
}

const (
	readRemoteActor = `
SELECT id, type
FROM nodes
WHERE uri = ?`

	// Everybody here who followed them or was followed by them: whose
	// counts of followers and of people followed are about to be wrong.
	readRemoteActorNeighbours = `
SELECT DISTINCT IF(node_a_id = ?, node_b_id, node_a_id)
FROM edges
WHERE node_a_id = ?
   OR node_b_id = ?`

	// What came from them: on their own profile, or on a group they posted
	// in, here or on another server, which owns it while they wrote it
	// (roadmap row 73). Only what has its address elsewhere: nothing made
	// here.
	deleteRemoteActorPostEdges = `
DELETE edge
FROM edges AS edge
JOIN nodes AS post
  ON post.id IN (edge.node_a_id, edge.node_b_id)
WHERE (post.owner_id = ? OR post.created_by = ?)
  AND post.uri IS NOT NULL`

	// Theirs that somebody else answered, in its thread or under it: what
	// they said there goes and the post stays, as when one post of theirs
	// is taken away (emptyRemoteNote), so that the answers keep their place.
	// DISTINCT has MySQL make the list before it changes the table.
	answeredRemoteActorPosts = `
SELECT DISTINCT post.id
FROM nodes AS post
JOIN nodes AS under
  ON under.parent_id = post.id
  OR under.root_id = post.id
WHERE (post.owner_id = ? OR post.created_by = ?)
  AND post.uri IS NOT NULL
  AND NOT (under.owner_id <=> ? OR under.created_by <=> ?)`

	emptyRemoteActorPosts = `
UPDATE nodes AS post
JOIN (` + answeredRemoteActorPosts + `) AS answered
  ON answered.id = post.id
SET post.body = '',
    post.name = '',
    post.meta = '',
    post.deleted_at = COALESCE(post.deleted_at, UTC_TIMESTAMP()),
    post.updated_at = UTC_TIMESTAMP()`

	// The rest of theirs goes.
	deleteRemoteActorPosts = `
DELETE post
FROM nodes AS post
LEFT JOIN (` + answeredRemoteActorPosts + `) AS answered
  ON answered.id = post.id
WHERE (post.owner_id = ? OR post.created_by = ?)
  AND post.uri IS NOT NULL
  AND answered.id IS NULL`

	// The events of another server they organise (roadmap row 200), which
	// go with them: nobody else here hosts one.
	readRemoteActorEvents = `
SELECT event.uri
FROM edges AS host
JOIN nodes AS event
  ON event.id = host.node_b_id
WHERE host.type = ?
  AND host.node_a_id = ?
  AND event.type = ?
  AND event.uri IS NOT NULL`

	// What keeps them here once they are removed: a post of theirs that
	// was answered, or one made here in their group.
	countRemoteActorKept = `
SELECT COUNT(*)
FROM nodes
WHERE owner_id = ?
   OR created_by = ?`
)

// DeleteRemoteActor takes away somebody from another server, with what
// they posted and every follow, like and save that touches either. It says
// whether there was such a person, and who here was connected to them, for
// their counts to be put right.
//
// A post of theirs that somebody else answered is emptied and kept, as one
// they took away themselves is (DeleteRemote), and so is a group of another
// server that posts were made in here: they keep their node, with nothing
// else, until nothing hangs from it, when the service that kept them asks
// again (federation.LeftBehind).
//
// The events of another server they organise go first, each as its own
// Delete takes it, with the answers to it.
//
// Only ever somebody who came from elsewhere: a person of another server,
// found by the address they have there. Nothing made here has one.
func (r *nodesRepo) DeleteRemoteActor(uri string) (bool, []int64, error) {
	if uri == "" {
		return false, nil, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	var (
		id       int64
		nodeType string
	)
	err := r.db.QueryRowContext(ctx, readRemoteActor, uri).Scan(&id, &nodeType)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !IsRemoteActorType(nodeType)) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}

	rows, err := r.db.QueryContext(ctx, readRemoteActorNeighbours, id, id, id)
	if err != nil {
		return false, nil, err
	}
	var neighbours []int64
	for rows.Next() {
		var neighbour int64
		if err := rows.Scan(&neighbour); err != nil {
			rows.Close()
			return false, nil, err
		}
		neighbours = append(neighbours, neighbour)
	}
	if err := rows.Close(); err != nil {
		return false, nil, err
	}

	organised, err := r.remoteActorEvents(ctx, id)
	if err != nil {
		return false, nil, err
	}
	for _, eventURI := range organised {
		_, answered, err := r.DeleteRemoteActor(eventURI)
		if err != nil {
			return false, nil, err
		}
		neighbours = append(neighbours, answered...)
	}

	for _, statement := range []struct {
		query string
		args  []any
	}{
		{deleteRemoteActorPostEdges, []any{id, id}},
		{emptyRemoteActorPosts, []any{id, id, id, id}},
		{deleteRemoteActorPosts, []any{id, id, id, id, id, id}},
		{deleteRemoteNoteEdges, []any{id, id}},
	} {
		if _, err := r.db.ExecContext(ctx, statement.query, statement.args...); err != nil {
			return false, nil, err
		}
	}

	// Kept while anything hangs from them (roadmap row 73): what made here
	// in their group stays with its authors, who may take it away
	// themselves, and an answer keeps what it answers.
	var kept int64
	if err := r.db.QueryRowContext(ctx, countRemoteActorKept, id, id).Scan(&kept); err != nil {
		return false, nil, err
	}
	if kept == 0 {
		if _, err := r.db.ExecContext(ctx, deleteRemoteNote, id); err != nil {
			return false, nil, err
		}
	}

	return true, neighbours, nil
}

// remoteActorEvents is the addresses of the events of another server that
// somebody from elsewhere organises.
func (r *nodesRepo) remoteActorEvents(ctx context.Context, id int64) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, readRemoteActorEvents,
		constants.EdgeActorHostEntityType, id, constants.NodeActorActivityPubEventEntityType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var uris []string
	for rows.Next() {
		var uri string
		if err := rows.Scan(&uri); err != nil {
			return nil, err
		}
		uris = append(uris, uri)
	}
	return uris, rows.Err()
}

// knownRemote finds the node already kept under a URI, and refuses when it
// is not the thing now being sent.
func (r *nodesRepo) knownRemote(ctx context.Context, node *entities.AnahitaNode) (int64, bool, error) {
	var (
		id      int64
		was     string
		ownerID int64
	)
	err := r.db.QueryRowContext(ctx, readRemoteByURI, node.URI).Scan(&id, &was, &ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}

	// A person does not become a note, nor one protocol's person another's,
	// nor a note somebody else's.
	if was != node.Type || (!IsRemoteActorType(node.Type) && ownerID != node.OwnerID) {
		return 0, false, ErrRemoteMismatch
	}
	return id, true, nil
}

func (r *nodesRepo) addRemote(ctx context.Context, node *entities.AnahitaNode) (int64, error) {
	now := time.Now().UTC()
	created := node.CreatedAt
	// When it says it was written, unless it says nothing (a time that was
	// never set arrives as 1970) or says the future.
	if created.Unix() <= 0 || created.After(now) {
		created = now
	}

	columns := map[string]any{
		"type":          node.Type,
		"service":       serviceOf(node.Type),
		"uri":           node.URI,
		"origin_domain": node.OriginDomain,
		"name":          node.Name,
		"alias":         node.Alias,
		"body":          newlines(node.Body),
		"meta":          text(node.Meta),
		"language":      node.Language,
		"website_url":   node.WebsiteURL,
		"access":        remoteAccess,
		"enabled":       true,
		"created_at":    created,
		"updated_at":    now,
	}
	if node.AvatarFilename != "" {
		columns["avatar_filename"] = node.AvatarFilename
	}
	if node.CoverFilename != "" {
		columns["cover_filename"] = node.CoverFilename
	}
	// A profile elsewhere that approves its followers is asked, not
	// followed (roadmap row 130).
	if IsRemoteActorType(node.Type) {
		columns["allow_follow_request"] = node.AllowFollowRequest
		// Whether they chose to be discovered, as their server says now
		// (roadmap row 185 of anahita-web).
		columns["discoverable"] = node.Discoverable
	}
	// When an event is, as its organiser's server says (roadmap row 200).
	if node.Type == constants.NodeActorActivityPubEventEntityType {
		columns["starts_at"] = node.StartsAt.UTC()
		columns["ends_at"] = node.EndsAt.UTC()
	}
	if !IsRemoteActorType(node.Type) {
		columns["owner_id"] = nullableID(node.OwnerID)
		columns["owner_type"] = node.OwnerType
		// Written by its owner, or, in a group, by the person who wrote it
		// (validateRemote says which).
		columns["created_by"] = nullableID(node.CreatedBy)
		columns["modified_by"] = nullableID(node.CreatedBy)
		// Its content warning, as its author's server says it (roadmap
		// row 122): read for each network by the service that keeps it.
		columns["warning"] = node.Warning
		columns["warning_text"] = node.WarningText
		// Addressed to everybody only in `cc`, unlisted (roadmap row 229 of
		// anahita-web).
		columns["unlisted"] = node.Unlisted
		// The post it quotes, when its author let it (roadmap row 156).
		columns["quote_id"] = nullableID(node.QuoteID)
		// Who may quote it, by its author's say where it was written
		// (roadmap row 162). Empty for not said.
		if node.QuotePolicy != "" {
			columns["quote_policy"] = node.QuotePolicy
		}
	}
	// A reply is seen by whoever may see the root of its thread, and says
	// nothing of its own about who may: as a reply written here.
	if node.RootID > 0 {
		columns["parent_id"] = nullableID(node.ParentID)
		columns["root_id"] = node.RootID
		columns["access"] = ""
	}

	query, args, err := sq.Insert("nodes").SetMap(columns).ToSql()
	if err != nil {
		return 0, err
	}

	result, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		if isDuplicateOf(err, "uq_unique_alias") {
			return 0, fmt.Errorf("%w: %s is somebody already known", ErrRemoteAlias, node.Alias)
		}
		return 0, err
	}
	return result.LastInsertId()
}

// editRemote brings a known node's words up to date, and nothing else.
func (r *nodesRepo) editRemote(ctx context.Context, id int64, node *entities.AnahitaNode) error {
	columns := map[string]any{
		"name":        node.Name,
		"body":        newlines(node.Body),
		"meta":        text(node.Meta),
		"language":    node.Language,
		"website_url": node.WebsiteURL,
		"updated_at":  time.Now().UTC(),
	}
	// A person may come to be called something else where they are.
	if IsRemoteActorType(node.Type) {
		columns["alias"] = node.Alias
	}
	// The name their picture is stored under here, when a new one was
	// copied. Left as it is when nothing is said: bringing somebody's words
	// up to date does not take their picture away.
	if node.AvatarFilename != "" {
		columns["avatar_filename"] = node.AvatarFilename
	}
	if node.CoverFilename != "" {
		columns["cover_filename"] = node.CoverFilename
	}
	// Whether they approve their followers, as their server says now: it
	// can be changed there at any time (roadmap row 130).
	if IsRemoteActorType(node.Type) {
		columns["allow_follow_request"] = node.AllowFollowRequest
		// Whether they chose to be discovered, as their server says now
		// (roadmap row 185 of anahita-web).
		columns["discoverable"] = node.Discoverable
	}
	// When an event is, which its organiser may change (roadmap row 200).
	if node.Type == constants.NodeActorActivityPubEventEntityType {
		columns["starts_at"] = node.StartsAt.UTC()
		columns["ends_at"] = node.EndsAt.UTC()
	}
	// A warning added or taken off there is followed here; one a moderator
	// here gave it stays, whatever its author's server says.
	if !IsRemoteActorType(node.Type) {
		columns["warning"] = sq.Expr("IF(warning_by_moderator, warning, ?)", node.Warning)
		columns["warning_text"] = sq.Expr("IF(warning_by_moderator, warning_text, ?)", node.WarningText)
		// Unlisted, as its author's server addresses it now (roadmap row
		// 229 of anahita-web).
		columns["unlisted"] = node.Unlisted
		// What it quotes, as its author's server says it now (roadmap row
		// 156).
		columns["quote_id"] = nullableID(node.QuoteID)
		// Who may quote it, when its network said: a post read again
		// without it keeps what it had (roadmap row 162).
		if node.QuotePolicy != "" {
			columns["quote_policy"] = node.QuotePolicy
		}
	}

	query, args, err := sq.Update("nodes").SetMap(columns).
		Where(sq.Eq{"id": id}).
		// Belt and braces: never a node that was made here.
		Where(sq.NotEq{"uri": nil}).
		ToSql()
	if err != nil {
		return err
	}

	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		if isDuplicateOf(err, "uq_unique_alias") {
			return fmt.Errorf("%w: %s is somebody already known", ErrRemoteAlias, node.Alias)
		}
		return err
	}
	return nil
}

// validateRemote refuses what may not be kept from another server, and
// tidies what may.
func (r *nodesRepo) validateRemote(node *entities.AnahitaNode) error {
	if node == nil {
		return ErrRemoteType
	}

	node.URI = strings.TrimSpace(node.URI)
	if !validRemoteURI(node.URI) {
		return ErrRemoteURI
	}

	node.OriginDomain = strings.ToLower(strings.TrimSpace(node.OriginDomain))
	if node.OriginDomain == "" || len(node.OriginDomain) > 255 || strings.ContainsAny(node.OriginDomain, "/ @") {
		return ErrRemoteDomain
	}

	switch {
	case node.Type == constants.NodeActorActivityPubEventEntityType:
		// Known by its address alone, as an event here is by its id: two
		// may well be called the same.
		node.Alias = ""
		node.OwnerID, node.OwnerType = 0, ""
		if node.StartsAt.IsZero() || node.EndsAt.IsZero() || node.EndsAt.Before(node.StartsAt) {
			return ErrRemoteEvent
		}

	case IsRemoteActorType(node.Type):
		// alice@mastodon.social, alice.bsky.social: a name no username here
		// can be, since those are letters, digits, hyphens and underscores.
		node.Alias = strings.ToLower(strings.TrimSpace(node.Alias))
		if node.Alias == "" || len(node.Alias) > 255 || !strings.ContainsAny(node.Alias, "@.") || strings.ContainsAny(node.Alias, " /") {
			return ErrRemoteAlias
		}
		node.OwnerID, node.OwnerType = 0, ""

	case IsRemotePostType(node.Type):
		if node.OwnerID <= 0 {
			return ErrRemoteOwner
		}
		ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
		defer cancel()

		var (
			ownerType string
			remote    bool
		)
		err := r.db.QueryRowContext(ctx, readRemoteOwner, node.OwnerID).Scan(&ownerType, &remote)
		// A group here, posted in from elsewhere (roadmap row 73, phase 4).
		groupHere := err == nil && !remote && ownerType == constants.NodeActorGroupEntityType
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !groupHere && (!remote || !IsRemoteActorType(ownerType))) {
			return ErrRemoteOwner
		}
		if err != nil {
			return err
		}
		node.OwnerType = ownerType
		node.Alias = ""
		// A post is written by its owner, unless its owner is a group, of
		// another server or here: then it is written by somebody of another
		// server, who is named by created_by, and the group repeats it.
		if ownerType == constants.NodeActorActivityPubGroupEntityType || groupHere {
			if err := r.checkRemoteAuthor(ctx, node.CreatedBy); err != nil {
				return err
			}
		} else {
			node.CreatedBy = node.OwnerID
		}

	default:
		return ErrRemoteType
	}

	return nil
}

const readRemoteAuthor = `
SELECT type, uri IS NOT NULL
FROM nodes
WHERE id = ?`

// checkRemoteAuthor says whether somebody is one who may write in a group of
// another server: a person of another server, and not a group.
func (r *nodesRepo) checkRemoteAuthor(ctx context.Context, authorID int64) error {
	if authorID <= 0 {
		return ErrRemoteAuthor
	}
	var (
		authorType string
		remote     bool
	)
	err := r.db.QueryRowContext(ctx, readRemoteAuthor, authorID).Scan(&authorType, &remote)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrRemoteAuthor
	}
	if err != nil {
		return err
	}
	if !remote || !IsRemoteActorType(authorType) || authorType == constants.NodeActorActivityPubGroupEntityType {
		return ErrRemoteAuthor
	}
	return nil
}

// validRemoteURI says whether a URI is one that something elsewhere could
// have: an https address on a host that is not ours, or an at:// URI.
func validRemoteURI(uri string) bool {
	if uri == "" || len(uri) > remoteURIMax {
		return false
	}
	for _, c := range uri {
		if c <= ' ' || c > '~' {
			return false
		}
	}

	// An at:// URI names its owner by a DID, did:plc:…, whose colons are no
	// part of an address as the web has them. It is not read as one.
	if rest, ok := strings.CutPrefix(uri, "at://"); ok {
		return rest != ""
	}

	parsed, err := url.Parse(uri)
	if err != nil || parsed.Host == "" || parsed.Scheme != "https" {
		return false
	}
	return !site.FromEnv().IsOurs(uri)
}

// serviceOf is the service named in a type: node.<family>.<service>.<kind>.
func serviceOf(nodeType string) string {
	parts := strings.Split(nodeType, ".")
	if len(parts) < 3 {
		return ""
	}
	return parts[2]
}

// IsAliasTaken says whether an error is a profile's alias, its handle,
// being somebody else's already: uq_unique_alias, which every profile but
// an event shares.
func IsAliasTaken(err error) bool {
	return isDuplicateOf(err, "uq_unique_alias")
}

// isDuplicateOf says whether an error is MySQL refusing a second row with
// the same value under the named unique key.
func isDuplicateOf(err error, key string) bool {
	return err != nil && strings.Contains(err.Error(), "Error 1062") && strings.Contains(err.Error(), key)
}
