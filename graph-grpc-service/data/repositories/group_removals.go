package repositories

import (
	"context"
	"database/sql"
	"time"
)

// GroupRemoval is a group's admins having removed what somebody else wrote
// in it (roadmap row 158 of anahita-web, item 9), here or as a group of
// another server: what its author is told of.
type GroupRemoval struct {
	NodeID    int64
	GroupID   int64
	AuthorID  int64
	RemovedBy int64
	// The post's opening words, as the moderation log names a post.
	TargetName string
	// Why, as a group of another server said it, or empty.
	Reason string
}

// GroupRemovalsRepoInterface keeps them, for notification-service to read.
type GroupRemovalsRepoInterface interface {
	// Add keeps one and answers its id.
	Add(removal GroupRemoval) (int64, error)
}

// NewGroupRemovalsRepo returns the group removals' repository.
func NewGroupRemovalsRepo(db *sql.DB) GroupRemovalsRepoInterface {
	return &groupRemovalsRepo{db: db, dbTimeout: purgeStatementTimeout}
}

type groupRemovalsRepo struct {
	db        *sql.DB
	dbTimeout time.Duration
}

const addGroupRemoval = `
INSERT INTO group_removals (node_id, group_id, author_id, removed_by, target_name, reason, created_at)
VALUES (?, ?, ?, ?, ?, ?, UTC_TIMESTAMP());
`

func (r *groupRemovalsRepo) Add(removal GroupRemoval) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	result, err := r.db.ExecContext(ctx, addGroupRemoval, removal.NodeID, removal.GroupID,
		removal.AuthorID, removal.RemovedBy, removal.TargetName, removal.Reason)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}
