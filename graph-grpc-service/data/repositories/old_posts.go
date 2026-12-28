package repositories

import (
	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/posts"
	"anahita-libs/videos"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Each person's choice to delete their old posts (roadmap row 132 of
// anahita-web, docs/plans/old-posts.md): one row for somebody who has
// chosen, read by the sweeper, which deletes what it takes.
//
// What goes:
//
//  1. a post of theirs on their own profile, a note, a photo, a video, a
//     sound or a topic, and an article unless articles are kept, once it
//     and every note of theirs in its thread are past the age: a thread of
//     their own goes whole, as their Delete of its first note takes it;
//  2. a reply of theirs in somebody else's thread, but not in a group's or
//     an event's, which is part of what that group or event keeps.
//
// What is kept, whatever its age: pinned posts, posts they saved
// themselves and posts with enough likes and reposts, as they chose; for a
// thread of their own, any note of theirs in it kept keeps it all.

type OldPostsRepoInterface interface {
	// Read is a person's choice, the default for somebody who has none.
	Read(personID int64) (entities.OldPosts, error)
	// Edit saves their choice and is what it is now. A choice that takes
	// other posts than before starts a day later; turned off, it has no
	// start.
	Edit(personID int64, choice entities.OldPosts) (entities.OldPosts, error)
	// Count is how many of their posts the choice takes at a time: their
	// posts, the notes of their threads and their replies.
	Count(personID int64, choice entities.OldPosts, at time.Time) (int64, error)
	// Due are the people whose choice may delete now, the one longest
	// waiting first: turned on, its start passed, their profile there.
	Due(now time.Time, limit int) ([]int64, error)
	// Next are the posts of theirs to delete now, the oldest first: posts
	// that open a thread, then replies in other people's.
	Next(personID int64, choice entities.OldPosts, now time.Time, limit int) ([]int64, error)
	// Swept says the sweeper has had a turn at them.
	Swept(personID int64, at time.Time) error
}

func NewOldPostsRepo(db *sql.DB) OldPostsRepoInterface {
	return &oldPostsRepo{db: db, dbTimeout: purgeStatementTimeout}
}

type oldPostsRepo struct {
	db        *sql.DB
	dbTimeout time.Duration
}

const readOldPosts = `
SELECT after_days,
       keep_pinned,
       keep_saved,
       keep_articles,
       min_interactions,
       starts_at
FROM old_posts
WHERE person_id = ?`

const saveOldPosts = `
INSERT INTO old_posts (
    person_id,
    after_days,
    keep_pinned,
    keep_saved,
    keep_articles,
    min_interactions,
    starts_at,
    updated_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
    after_days = VALUES(after_days),
    keep_pinned = VALUES(keep_pinned),
    keep_saved = VALUES(keep_saved),
    keep_articles = VALUES(keep_articles),
    min_interactions = VALUES(min_interactions),
    starts_at = VALUES(starts_at),
    updated_at = VALUES(updated_at)`

const dueOldPosts = `
SELECT choice.person_id
FROM old_posts choice
JOIN nodes person
  ON person.id = choice.person_id
WHERE choice.after_days > 0
  AND choice.starts_at <= ?
  AND person.type = ?
  AND person.enabled = 1
  AND person.deleted_at IS NULL
ORDER BY choice.swept_at IS NOT NULL, choice.swept_at, choice.person_id
LIMIT ?`

const sweptOldPosts = `
UPDATE old_posts
SET swept_at = ?
WHERE person_id = ?`

// keptPost is what keeps a post whatever its age, of the node named %[1]s;
// its arguments are oldPostsKeptArgs'.
const keptPost = `(
      (? = 1 AND %[1]s.pinned = 1)
      OR (? > 0 AND %[1]s.vote_up_count + %[1]s.repost_count >= ?)
      OR (? = 1 AND EXISTS (
          SELECT 1
          FROM edges saved
          WHERE saved.type = ?
            AND saved.node_a_id = ?
            AND saved.node_b_id = %[1]s.id
      ))
  )`

// oldThreads are the posts of a person that open a thread, past the age
// with every note of theirs in it, none of which is kept.
const oldThreads = `
SELECT post.id
FROM nodes post
WHERE post.created_by = ?
  AND post.owner_id = ?
  AND (post.root_id IS NULL OR post.root_id = 0)
  AND post.type IN (%[1]s)
  AND post.enabled = 1
  AND post.draft = 0
  AND post.deleted_at IS NULL
  AND post.created_at < ?
  AND NOT %[2]s
  AND NOT EXISTS (
      SELECT 1
      FROM nodes note
      WHERE note.root_id = post.id
        AND note.created_by = ?
        AND note.deleted_at IS NULL
        AND (note.created_at >= ? OR %[3]s)
  )`

// oldReplies are a person's replies in other people's threads, but not in
// a group's or an event's, past the age and not kept.
const oldReplies = `
SELECT reply.id
FROM nodes reply
JOIN nodes thread
  ON thread.id = reply.root_id
WHERE reply.created_by = ?
  AND reply.root_id > 0
  AND reply.type IN (%[1]s)
  AND reply.enabled = 1
  AND reply.deleted_at IS NULL
  AND reply.created_at < ?
  AND NOT (thread.created_by <=> ?)
  AND thread.owner_type NOT IN (%[2]s)
  AND NOT %[3]s`

// countOld is how many of a person's nodes go: the threads that go, the
// notes of theirs in them, and their replies.
const countOld = `
SELECT COUNT(*)
FROM nodes gone
WHERE gone.created_by = ?
  AND gone.deleted_at IS NULL
  AND (
      gone.id IN (%[1]s)
      OR gone.root_id IN (%[1]s)
      OR gone.id IN (%[2]s)
  )`

// keepsTheirs are the profiles whose threads keep a person's replies in
// them: a group's and an event's, here and elsewhere.
var keepsTheirs = []any{
	constants.NodeActorGroupEntityType,
	constants.NodeActorActivityPubGroupEntityType,
	constants.NodeActorEventEntityType,
	constants.NodeActorActivityPubEventEntityType,
}

// oldPostTypes are the kinds of post the choice deletes. Collections and
// timelines never: they are curated, not said.
func oldPostTypes(choice entities.OldPosts) []any {
	types := []any{
		constants.NodeMediumNoteEntityType,
		constants.NodeMediumPhotoEntityType,
		videos.NodeType,
		videos.AudioNodeType,
		posts.TopicType,
	}
	if !choice.KeepArticles {
		types = append(types, constants.NodeMediumArticleEntityType)
	}
	return types
}

func marks(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func flag(on bool) int {
	if on {
		return 1
	}
	return 0
}

func keptArgs(personID int64, choice entities.OldPosts) []any {
	return []any{
		flag(choice.KeepPinned),
		choice.MinInteractions,
		choice.MinInteractions,
		flag(choice.KeepSaved),
		constants.EdgeBaseBookmarkEntityType,
		personID,
	}
}

// oldThreadsQuery is oldThreads for a choice, with its arguments.
func oldThreadsQuery(personID int64, choice entities.OldPosts, cutoff time.Time) (string, []any) {
	types := oldPostTypes(choice)
	query := fmt.Sprintf(oldThreads,
		marks(len(types)),
		fmt.Sprintf(keptPost, "post"),
		fmt.Sprintf(keptPost, "note"))
	args := []any{personID, personID}
	args = append(args, types...)
	args = append(args, cutoff)
	args = append(args, keptArgs(personID, choice)...)
	args = append(args, personID, cutoff)
	args = append(args, keptArgs(personID, choice)...)
	return query, args
}

// oldRepliesQuery is oldReplies for a choice, with its arguments.
func oldRepliesQuery(personID int64, choice entities.OldPosts, cutoff time.Time) (string, []any) {
	types := oldPostTypes(choice)
	query := fmt.Sprintf(oldReplies,
		marks(len(types)),
		marks(len(keepsTheirs)),
		fmt.Sprintf(keptPost, "reply"))
	args := []any{personID}
	args = append(args, types...)
	args = append(args, cutoff, personID)
	args = append(args, keepsTheirs...)
	args = append(args, keptArgs(personID, choice)...)
	return query, args
}

// cutoff is the moment before which a post is old, at a time.
func cutoff(choice entities.OldPosts, at time.Time) time.Time {
	return at.UTC().AddDate(0, 0, -int(choice.AfterDays))
}

func (repo *oldPostsRepo) Read(personID int64) (entities.OldPosts, error) {
	choice := entities.DefaultOldPosts()
	if personID <= 0 {
		return choice, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	var startsAt sql.NullTime
	err := repo.db.QueryRowContext(ctx, readOldPosts, personID).Scan(
		&choice.AfterDays,
		&choice.KeepPinned,
		&choice.KeepSaved,
		&choice.KeepArticles,
		&choice.MinInteractions,
		&startsAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return entities.DefaultOldPosts(), nil
	}
	if err != nil {
		return choice, err
	}
	if startsAt.Valid {
		choice.StartsAt = startsAt.Time.UTC()
	}
	return choice, nil
}

func (repo *oldPostsRepo) Edit(personID int64, choice entities.OldPosts) (entities.OldPosts, error) {
	if personID <= 0 {
		return choice, errors.New("a person is required")
	}
	before, err := repo.Read(personID)
	if err != nil {
		return choice, err
	}

	now := time.Now().UTC()
	switch {
	case choice.AfterDays == 0:
		choice.StartsAt = time.Time{}
	case before.AfterDays > 0 && before.SameChoice(choice):
		choice.StartsAt = before.StartsAt
	default:
		choice.StartsAt = now.Add(entities.OldPostsDelay).Truncate(time.Second)
	}

	var startsAt any
	if !choice.StartsAt.IsZero() {
		startsAt = choice.StartsAt
	}

	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	_, err = repo.db.ExecContext(ctx, saveOldPosts,
		personID,
		choice.AfterDays,
		choice.KeepPinned,
		choice.KeepSaved,
		choice.KeepArticles,
		choice.MinInteractions,
		startsAt,
		now,
	)
	if err != nil {
		return choice, err
	}
	return choice, nil
}

func (repo *oldPostsRepo) Count(personID int64, choice entities.OldPosts, at time.Time) (int64, error) {
	if personID <= 0 || choice.AfterDays <= 0 {
		return 0, nil
	}
	before := cutoff(choice, at)
	threads, threadArgs := oldThreadsQuery(personID, choice, before)
	replies, replyArgs := oldRepliesQuery(personID, choice, before)

	query := fmt.Sprintf(countOld, threads, replies)
	args := []any{personID}
	args = append(args, threadArgs...)
	args = append(args, threadArgs...)
	args = append(args, replyArgs...)

	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	var count int64
	err := repo.db.QueryRowContext(ctx, query, args...).Scan(&count)
	return count, err
}

func (repo *oldPostsRepo) Due(now time.Time, limit int) ([]int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	rows, err := repo.db.QueryContext(ctx, dueOldPosts,
		now.UTC(),
		constants.NodeActorPersonEntityType,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (repo *oldPostsRepo) Next(personID int64, choice entities.OldPosts, now time.Time, limit int) ([]int64, error) {
	if personID <= 0 || choice.AfterDays <= 0 || limit <= 0 {
		return nil, nil
	}
	before := cutoff(choice, now)

	threads, threadArgs := oldThreadsQuery(personID, choice, before)
	ids, err := repo.ids(threads+"\nORDER BY post.created_at, post.id\nLIMIT ?", append(threadArgs, limit))
	if err != nil || len(ids) >= limit {
		return ids, err
	}

	replies, replyArgs := oldRepliesQuery(personID, choice, before)
	more, err := repo.ids(replies+"\nORDER BY reply.created_at, reply.id\nLIMIT ?", append(replyArgs, limit-len(ids)))
	return append(ids, more...), err
}

func (repo *oldPostsRepo) ids(query string, args []any) ([]int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	rows, err := repo.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (repo *oldPostsRepo) Swept(personID int64, at time.Time) error {
	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, sweptOldPosts, at.UTC(), personID)
	return err
}
