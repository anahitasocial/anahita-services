package repositories

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"anahita-libs/data/entities"
)

// HeldPostsRepoInterface keeps the posts an administrator deleted (roadmap
// row 158 of anahita-web): turned off, each with its thread, until the time
// to appeal ends, when the sweeper deletes them; an accepted appeal turns
// them on again. Turned off, a post is left out of every list, as one
// deleted.
type HeldPostsRepoInterface interface {
	// Hold turns a post off with everything under it, and keeps each until
	// then: the nodes, the post first. One held already, under a reply
	// held before, stays in that hold.
	Hold(postID, logID int64, until time.Time) ([]*entities.AnahitaNode, error)

	// Due are the holds whose time has run out, the oldest first: not
	// those whose appeal is open.
	Due(before time.Time, limit int) ([]int64, error)

	// Release forgets a hold, its nodes turned on again when on.
	Release(holdID int64, on bool) error

	// Holds says whether a post is held, the one deleted.
	Holds(holdID int64) (bool, error)
}

// NewHeldPostsRepo returns the held posts' repository.
func NewHeldPostsRepo(db *sql.DB) HeldPostsRepoInterface {
	return &heldPostsRepo{db: db, dbTimeout: purgeStatementTimeout}
}

type heldPostsRepo struct {
	db        *sql.DB
	dbTimeout time.Duration
}

func (r *heldPostsRepo) Hold(postID, logID int64, until time.Time) ([]*entities.AnahitaNode, error) {
	if postID <= 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	var held []*entities.AnahitaNode
	if held, err = readSubtree(ctx, tx, postID); err != nil || len(held) == 0 {
		if err == nil {
			err = tx.Commit()
		}
		return nil, err
	}

	ids := make([]any, 0, len(held))
	rows := make([]string, 0, len(held))
	args := make([]any, 0, len(held)*5)
	now := time.Now().UTC()
	for _, node := range held {
		ids = append(ids, node.ID)
		rows = append(rows, "(?, ?, ?, ?, ?)")
		args = append(args, node.ID, postID, nullableID(logID), until.UTC(), now)
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")

	if _, err = tx.ExecContext(ctx, `
UPDATE nodes
SET enabled = 0
WHERE id IN (`+marks+`)`, ids...); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `
INSERT IGNORE INTO held_posts
  (node_id, hold_id, log_id, appeal_ends_at, created_at)
VALUES
  `+strings.Join(rows, ",\n  "), args...); err != nil {
		return nil, err
	}

	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return held, nil
}

// A hold whose appeal is still open is kept until it is answered, past
// its time (the appeals table, abuse-report-service's).
const heldPostsDue = `
SELECT hold_id
FROM held_posts
WHERE node_id = hold_id
  AND appeal_ends_at <= ?
  AND NOT EXISTS (
        SELECT 1
        FROM appeals
        WHERE appeals.log_id = held_posts.log_id
          AND appeals.status = 'open'
      )
ORDER BY appeal_ends_at ASC, hold_id ASC
LIMIT ?`

func (r *heldPostsRepo) Due(before time.Time, limit int) ([]int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	rows, err := r.db.QueryContext(ctx, heldPostsDue, before.UTC(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

const heldPostsTurnOn = `
UPDATE nodes node
JOIN held_posts held
  ON held.node_id = node.id
SET node.enabled = 1
WHERE held.hold_id = ?`

const heldPostsForget = `
DELETE FROM held_posts
WHERE hold_id = ?`

func (r *heldPostsRepo) Release(holdID int64, on bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	if on {
		if _, err = tx.ExecContext(ctx, heldPostsTurnOn, holdID); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, heldPostsForget, holdID); err != nil {
		return err
	}
	return tx.Commit()
}

const heldPostsHolds = `
SELECT COUNT(*)
FROM held_posts
WHERE hold_id = ?`

func (r *heldPostsRepo) Holds(holdID int64) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	var count int
	err := r.db.QueryRowContext(ctx, heldPostsHolds, holdID).Scan(&count)
	return count > 0, err
}
