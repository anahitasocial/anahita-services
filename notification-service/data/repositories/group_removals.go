package repositories

import (
	"context"
	"database/sql"
	"strings"
	"time"

	an_const "anahita-libs/constants"
	"notification/data/entities"
)

// GroupRemovalInterface reads what a group's admins removed, that
// removed_by_group tells of (roadmap row 158 of anahita-web, item 9).
type GroupRemovalInterface interface {
	// Read answers the removals with these ids, by id; one that is not
	// there is left out.
	Read(ids []int64) (map[int64]*entities.GroupRemoval, error)
	// DeleteUntold removes, up to a batch, those made before then that no
	// notification tells of: told and gone, or never told, as when the
	// author turned removals off.
	DeleteUntold(before time.Time, batch int) (int64, error)
}

// NewGroupRemoval makes the removals' repository.
func NewGroupRemoval(db *sql.DB) GroupRemovalInterface {
	return &GroupRemoval{db: db, dbTimeout: an_const.DBTimeout}
}

// GroupRemoval reads group_removals.
type GroupRemoval struct {
	db        *sql.DB
	dbTimeout time.Duration
}

const readGroupRemovals = `
SELECT id, target_name, reason, created_at
FROM group_removals
WHERE id IN (%s)`

// Read answers the removals with these ids.
func (repo *GroupRemoval) Read(ids []int64) (map[int64]*entities.GroupRemoval, error) {
	found := map[int64]*entities.GroupRemoval{}
	if len(ids) == 0 {
		return found, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	rows, err := repo.db.QueryContext(ctx, strings.Replace(readGroupRemovals, "%s", marks, 1), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		removal := &entities.GroupRemoval{}
		if err := rows.Scan(&removal.ID, &removal.TargetName, &removal.Reason, &removal.CreatedAt); err != nil {
			return nil, err
		}
		found[removal.ID] = removal
	}
	return found, rows.Err()
}

const deleteUntoldGroupRemovals = `
DELETE FROM group_removals
WHERE created_at < ?
  AND NOT EXISTS (
        SELECT 1
        FROM notifications
        WHERE notifications.type = 'removed_by_group'
          AND notifications.object_id = group_removals.id
      )
LIMIT ?`

// DeleteUntold removes, up to a batch, those no notification tells of.
func (repo *GroupRemoval) DeleteUntold(before time.Time, batch int) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), repo.dbTimeout)
	defer cancel()

	result, err := repo.db.ExecContext(ctx, deleteUntoldGroupRemovals, before.UTC(), batch)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
