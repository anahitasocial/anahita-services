package repositories

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// GroupAnnounce is a post made in a group here that the group repeated to
// other servers (roadmap row 73, phase 3): its Update and Delete are
// repeated by the same group, after the post itself is gone.
type GroupAnnounce struct {
	NodeID  int64
	GroupID int64
}

// GroupAnnouncesInterface is the posts a group here repeated.
type GroupAnnouncesInterface interface {
	// Begin records that a group announced a post, and says whether it was
	// this call that did: the one that is told yes is the one that sends it.
	Begin(nodeID, groupID int64) (bool, error)
	// Read is the record of a post's announcement, or nil when none went out.
	Read(nodeID int64) (*GroupAnnounce, error)
	// End forgets an announcement, and says whether it was this call that did.
	End(nodeID int64) (bool, error)
}

type GroupAnnounces struct {
	db *sql.DB
}

func NewGroupAnnounces(db *sql.DB) *GroupAnnounces {
	return &GroupAnnounces{db: db}
}

const beginGroupAnnounce = `
INSERT IGNORE INTO activitypub_group_announces (node_id, group_id, created_at)
VALUES (?, ?, ?)`

func (repo *GroupAnnounces) Begin(nodeID, groupID int64) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	result, err := repo.db.ExecContext(ctx, beginGroupAnnounce, nodeID, groupID, time.Now().UTC())
	if err != nil {
		return false, err
	}
	added, err := result.RowsAffected()
	return added == 1, err
}

const readGroupAnnounce = `
SELECT node_id, group_id
FROM activitypub_group_announces
WHERE node_id = ?`

func (repo *GroupAnnounces) Read(nodeID int64) (*GroupAnnounce, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	announce := &GroupAnnounce{}
	err := repo.db.QueryRowContext(ctx, readGroupAnnounce, nodeID).Scan(&announce.NodeID, &announce.GroupID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return announce, nil
}

const endGroupAnnounce = `
DELETE FROM activitypub_group_announces
WHERE node_id = ?`

func (repo *GroupAnnounces) End(nodeID int64) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	result, err := repo.db.ExecContext(ctx, endGroupAnnounce, nodeID)
	if err != nil {
		return false, err
	}
	gone, err := result.RowsAffected()
	return gone == 1, err
}
