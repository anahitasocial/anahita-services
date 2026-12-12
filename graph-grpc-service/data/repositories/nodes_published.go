package repositories

import (
	"context"
	"time"
)

// Published dates a draft that has just been published as made now: it is
// a post from this moment, in a feed and elsewhere, not from when it was
// begun (the user, 2026-10-16).
//
// authorID, when it is not 0, is who it is by from now: a channel's draft is
// its writer's while it is written, and the channel's once published
// (handlers.OwnPost in anahita-libs).
func (r *nodesRepo) Published(id, authorID int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	now := time.Now()
	if authorID > 0 {
		_, err := r.db.ExecContext(ctx, publishedAsQuery, now, now, authorID, id)
		return err
	}
	_, err := r.db.ExecContext(ctx, publishedQuery, now, now, id)
	return err
}

// publishedQuery dates a post made now.
const publishedQuery = `
UPDATE nodes
SET created_at = ?, updated_at = ?
WHERE id = ?`

// publishedAsQuery dates it, and gives it its author from now.
const publishedAsQuery = `
UPDATE nodes
SET created_at = ?, updated_at = ?, created_by = ?
WHERE id = ?`
