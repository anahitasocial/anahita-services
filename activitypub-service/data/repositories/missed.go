package repositories

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"anahita-libs/constants"
	"anahita-libs/posts"
)

// What the bus may have lost.
//
// This service is told of what happens here on a bus that can drop a
// message: a follow, a post, a post taken away. What it was not told of,
// other servers were not told of either. So now and then it looks for
// itself: at what is in the graph and at what it has on record, and where
// the two differ, at which of them is behind.
//
// It only looks. Each thing found is handed to what would have handled the
// event, which decides again from the thing as it is now, and does once
// what it would have done then.

// Pair is a follow: who here, and who elsewhere.
type Pair struct {
	LocalID  int64
	RemoteID int64
}

// MissedInterface finds where the graph and this service's records differ.
type MissedInterface interface {
	// Follows of somebody elsewhere that are in the graph and that the
	// other server was never asked about.
	FollowsNotAsked(olderThan time.Time, limit int) ([]Pair, error)
	// Requests to follow somebody elsewhere who approves their followers,
	// in the graph, that their server was never sent (roadmap row 130).
	RequestsNotAsked(olderThan time.Time, limit int) ([]Pair, error)
	// Follows the other server was asked about that are no longer in the
	// graph, as a follow or as a request still waiting.
	FollowsGone(limit int) ([]Pair, error)
	// Follows kept between two people one of whom blocks the other: a
	// block ends them, and these were left from before that was so, or
	// from a block whose news was lost.
	FollowsBlocked(limit int) ([]Pair, error)
	// Notes of people on the fediverse that are open to everybody, or are
	// replies in a thread that is, written since they joined it and since
	// `since`, that other servers were never sent. Whether each is one
	// that goes out is for whoever is handed it to say.
	NotesNotSent(since, olderThan time.Time, limit int) ([]int64, error)
	// Notes other servers were sent that are gone, or are no longer open
	// to everybody.
	NotesGone(limit int) ([]int64, error)
	// Notes other servers have that were changed here since they were last
	// sent.
	NotesEdited(olderThan time.Time, limit int) ([]int64, error)
	// People on the fediverse whose profile was changed since their
	// followers' servers were last sent it.
	PeopleEdited(olderThan time.Time, limit int) ([]int64, error)
	// Everybody who is on the fediverse.
	People(limit int) ([]int64, error)
	// Profiles from elsewhere that moved before `olderThan` and are still
	// followed, or asked to be, from here: what moving them left behind
	// (roadmap row 124, part 2).
	MovedAndFollowed(olderThan time.Time, limit int) ([]int64, error)
}

type Missed struct {
	db *sql.DB
}

func NewMissed(db *sql.DB) *Missed {
	return &Missed{db: db}
}

const followsNotAsked = `
SELECT follow.node_a_id, follow.node_b_id
FROM edges AS follow
LEFT JOIN activitypub_follows AS asked
       ON asked.local_id = follow.node_a_id
      AND asked.remote_id = follow.node_b_id
      AND asked.direction = 'out'
WHERE follow.type = ?
  AND follow.node_b_type IN (?, ?)
  AND follow.node_a_type NOT IN (?, ?)
  AND follow.created_at <= ?
  AND asked.id IS NULL
ORDER BY follow.id
LIMIT ?`

// Who is followed across the fediverse: a person of another server, or a
// group (roadmap row 73). The follower is somebody here, of neither kind.
var followedElsewhere = []any{
	constants.NodeActorActivityPubPersonEntityType,
	constants.NodeActorActivityPubGroupEntityType,
}

func (repo *Missed) FollowsNotAsked(olderThan time.Time, limit int) ([]Pair, error) {
	args := append([]any{constants.EdgeFollowEntityType}, followedElsewhere...)
	args = append(args, followedElsewhere...)
	return repo.pairs(followsNotAsked, append(args, olderThan, limit)...)
}

// RequestsNotAsked is FollowsNotAsked for a request: the same pairs, of
// the request's edge.
func (repo *Missed) RequestsNotAsked(olderThan time.Time, limit int) ([]Pair, error) {
	args := append([]any{constants.EdgeFollowRequestEntityType}, followedElsewhere...)
	args = append(args, followedElsewhere...)
	return repo.pairs(followsNotAsked, append(args, olderThan, limit)...)
}

// A request still waiting is not gone: it has a record and no follow, until
// the other server's Accept makes one (roadmap row 130).
const followsGone = `
SELECT asked.local_id, asked.remote_id
FROM activitypub_follows AS asked
LEFT JOIN edges AS follow
       ON follow.type IN (?, ?)
      AND follow.node_a_id = asked.local_id
      AND follow.node_b_id = asked.remote_id
WHERE asked.direction = 'out'
  AND follow.id IS NULL
ORDER BY asked.id
LIMIT ?`

func (repo *Missed) FollowsGone(limit int) ([]Pair, error) {
	return repo.pairs(followsGone, constants.EdgeFollowEntityType, constants.EdgeFollowRequestEntityType, limit)
}

const followsBlocked = `
SELECT DISTINCT kept.local_id, kept.remote_id
FROM activitypub_follows AS kept
JOIN edges AS block
  ON block.type = ?
 AND (
      (block.node_a_id = kept.local_id AND block.node_b_id = kept.remote_id)
   OR (block.node_a_id = kept.remote_id AND block.node_b_id = kept.local_id)
     )
ORDER BY kept.local_id, kept.remote_id
LIMIT ?`

func (repo *Missed) FollowsBlocked(limit int) ([]Pair, error) {
	return repo.pairs(followsBlocked, constants.EdgeBlockEntityType, limit)
}

const movedAndFollowed = `
SELECT DISTINCT moved.node_a_id
FROM edges AS moved
JOIN edges AS follow
  ON follow.node_b_id = moved.node_a_id
 AND follow.type IN (?, ?)
WHERE moved.type = ?
  AND moved.created_at < ?
ORDER BY moved.node_a_id
LIMIT ?`

func (repo *Missed) MovedAndFollowed(olderThan time.Time, limit int) ([]int64, error) {
	return repo.ids(movedAndFollowed,
		constants.EdgeFollowEntityType, constants.EdgeFollowRequestEntityType,
		constants.EdgeMovedEntityType, olderThan.UTC(), limit)
}

// notesNotSent takes the kinds of post that go out, as many as there are
// (anahita-libs/posts), where `%s` is.
const notesNotSent = `
SELECT note.id
FROM nodes AS note
JOIN activitypub_accounts AS account
  ON account.person_id = note.created_by
 AND account.enabled = 1
LEFT JOIN nodes AS root
       ON root.id = note.root_id
LEFT JOIN activitypub_objects AS sent
       ON sent.node_id = note.id
WHERE note.type IN (%s)
  AND note.library_only = 0
  AND note.draft = 0
  AND note.enabled = 1
  AND note.deleted_at IS NULL
  AND COALESCE(root.access, note.access) = ?
  AND (note.owner_id = note.created_by
       OR note.owner_type = ?
       OR (note.owner_type = ?
           AND EXISTS (SELECT 1
                       FROM activitypub_accounts AS group_account
                       WHERE group_account.person_id = note.owner_id
                         AND group_account.enabled = 1)))
  AND note.uri IS NULL
  AND note.created_at >= account.enabled_at
  AND note.created_at >= ?
  AND note.created_at <= ?
  AND sent.node_id IS NULL
ORDER BY note.id
LIMIT ?`

// A channel's notes, the items of its feed and its replies, that should have
// gone out and did not, once its administrators have put it on the
// fediverse. Its items are made by the channel itself, and dated as on its
// site, so they are taken by when they were made here. What its admins
// post as it, of every kind, notesNotSent finds as a person's own.
const channelNotesNotSent = `
SELECT note.id
FROM nodes AS note
JOIN activitypub_accounts AS account
  ON account.person_id = note.owner_id
 AND account.enabled = 1
LEFT JOIN nodes AS root
       ON root.id = note.root_id
LEFT JOIN activitypub_objects AS sent
       ON sent.node_id = note.id
WHERE note.owner_type = ?
  AND note.type = ?
  AND note.library_only = 0
  AND note.draft = 0
  AND note.enabled = 1
  AND note.deleted_at IS NULL
  AND COALESCE(root.access, note.access) = ?
  AND note.uri IS NULL
  AND note.updated_at >= account.enabled_at
  AND note.updated_at >= ?
  AND note.updated_at <= ?
  AND sent.node_id IS NULL
ORDER BY note.id
LIMIT ?`

// NotesNotSent is people's posts and channels' that should have gone out and
// did not, the oldest first.
func (repo *Missed) NotesNotSent(since, olderThan time.Time, limit int) ([]int64, error) {
	kinds := posts.FederatingTypes()
	args := make([]any, 0, len(kinds)+4)
	for _, kind := range kinds {
		args = append(args, kind)
	}
	// Their own, or in a group (roadmap row 73), which is the group's and
	// written by them: one of another server, or one here that is on the
	// fediverse.
	args = append(args, constants.AnahitaAccessPublic,
		constants.NodeActorActivityPubGroupEntityType, constants.NodeActorGroupEntityType,
		since, olderThan, limit)
	query := fmt.Sprintf(notesNotSent, strings.TrimSuffix(strings.Repeat("?, ", len(kinds)), ", "))
	people, err := repo.ids(query, args...)
	if err != nil {
		return nil, err
	}
	channels, err := repo.ids(channelNotesNotSent,
		constants.NodeActorChannelEntityType, constants.NodeMediumNoteEntityType,
		constants.AnahitaAccessPublic, since, olderThan, limit)
	if err != nil {
		return nil, err
	}
	// A channel's own posts, made by its admins as it (roadmap row 147),
	// are the channel's own as a person's are theirs: both find them.
	both := append(people, channels...)
	slices.Sort(both)
	both = slices.Compact(both)
	if len(both) > limit {
		both = both[:limit]
	}
	return both, nil
}

const notesGone = `
SELECT sent.node_id
FROM activitypub_objects AS sent
LEFT JOIN nodes AS note
       ON note.id = sent.node_id
LEFT JOIN nodes AS root
       ON root.id = note.root_id
WHERE note.id IS NULL
   OR note.enabled = 0
   OR note.deleted_at IS NOT NULL
   OR (note.root_id IS NOT NULL AND root.id IS NULL)
   OR COALESCE(root.access, note.access) <> ?
ORDER BY sent.node_id
LIMIT ?`

func (repo *Missed) NotesGone(limit int) ([]int64, error) {
	return repo.ids(notesGone, constants.AnahitaAccessPublic, limit)
}

// A second's grace: a post is written and then touched again within the
// same moment by what gives it its hashtags, and that is not a change.
const notesEdited = `
SELECT sent.node_id
FROM activitypub_objects AS sent
JOIN nodes AS note
  ON note.id = sent.node_id
LEFT JOIN nodes AS root
       ON root.id = note.root_id
WHERE sent.kind = 'note'
  AND note.enabled = 1
  AND note.deleted_at IS NULL
  AND COALESCE(root.access, note.access) = ?
  AND note.updated_at > COALESCE(sent.told_updated_at, note.created_at) + INTERVAL 1 SECOND
  AND note.updated_at <= ?
ORDER BY sent.node_id
LIMIT ?`

func (repo *Missed) NotesEdited(olderThan time.Time, limit int) ([]int64, error) {
	return repo.ids(notesEdited, constants.AnahitaAccessPublic, olderThan, limit)
}

const peopleEdited = `
SELECT account.person_id
FROM activitypub_accounts AS account
JOIN nodes AS person
  ON person.id = account.person_id
WHERE account.enabled = 1
  AND person.updated_at > COALESCE(account.told_updated_at, account.enabled_at) + INTERVAL 1 SECOND
  AND person.updated_at <= ?
ORDER BY account.person_id
LIMIT ?`

func (repo *Missed) PeopleEdited(olderThan time.Time, limit int) ([]int64, error) {
	return repo.ids(peopleEdited, olderThan, limit)
}

const peopleOnTheFediverse = `
SELECT person_id
FROM activitypub_accounts
WHERE enabled = 1
ORDER BY person_id
LIMIT ?`

func (repo *Missed) People(limit int) ([]int64, error) {
	return repo.ids(peopleOnTheFediverse, limit)
}

func (repo *Missed) pairs(query string, args ...any) ([]Pair, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	rows, err := repo.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var found []Pair
	for rows.Next() {
		var pair Pair
		if err := rows.Scan(&pair.LocalID, &pair.RemoteID); err != nil {
			return nil, err
		}
		found = append(found, pair)
	}
	return found, rows.Err()
}

func (repo *Missed) ids(query string, args ...any) ([]int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	rows, err := repo.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var found []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		found = append(found, id)
	}
	return found, rows.Err()
}
