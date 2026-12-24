// Package moderated keeps in the moderation log what an administrator of
// the server does to profiles and posts that are not theirs (roadmap row
// 232 of anahita-web).
//
// A person deleting their own post, or a group's admin acting in their own
// group, is not moderation: only an administrator or super administrator
// acting on somebody else's is recorded.
package moderated

import (
	"context"
	"database/sql"
	"log"
	"time"

	"anahita-libs/constants"
	"anahita-libs/data/entities"
	"anahita-libs/moderation"
	"graph/data/repositories"
)

// By is who did it: their id and account type.
type By struct {
	ID         int64
	PersonType string
}

// Administrator says whether By is an administrator of the server.
func (by By) Administrator() bool {
	return by.ID > 0 && (by.PersonType == constants.PersonTypeAdmin ||
		by.PersonType == constants.PersonTypeSuperAdmin)
}

// Record keeps an entry for what By did to target, when it is moderation,
// and answers its id: 0 when nothing was kept. Called once the change has
// succeeded; a failure is logged and undoes nothing.
func Record(db *sql.DB, repos *repositories.Repositories, by By, target *entities.AnahitaNode, action string, details map[string]any) int64 {
	if db == nil || target == nil || !by.Administrator() {
		return 0
	}
	if !Moderating(repos, by.ID, target) {
		return 0
	}
	return moderation.Log(db, moderation.Entry{
		ActorID:    by.ID,
		Action:     action,
		TargetType: target.Type,
		TargetID:   target.ID,
		TargetName: moderation.NameOf(target),
		SubjectID:  SubjectOf(target),
		Details:    details,
	})
}

// Moderating says whether acting on target is acting on somebody else's:
// not one's own profile, not what one made, not a profile one is an admin
// of, nor a post in it. Hashtags and locations belong to nobody.
func Moderating(repos *repositories.Repositories, by int64, target *entities.AnahitaNode) bool {
	if shared(target) {
		return true
	}
	if by == target.ID || by == target.CreatedBy {
		return false
	}
	profile := target.ID
	if !target.IsActor() {
		if by == target.OwnerID {
			return false
		}
		profile = target.OwnerID
	}
	if repos == nil || repos.Edges == nil || profile <= 0 {
		return true
	}
	admin, err := repos.Edges.Exists(&entities.AnahitaEdge{
		Type:    constants.EdgeActorAdminEntityType,
		NodeAID: by,
		NodeBID: profile,
	})
	if err != nil {
		// Unknown: record it. An entry too many is better than an
		// administrator's action left out.
		log.Printf("moderation log: is %d an admin of %d: %v", by, profile, err)
		return true
	}
	return !admin
}

// SubjectOf is the person an entry is about: the person themselves, or who
// made the group or the post. Nobody for a hashtag or a location.
func SubjectOf(target *entities.AnahitaNode) int64 {
	switch {
	case shared(target):
		return 0
	case target.Type == constants.NodeActorPersonEntityType:
		return target.ID
	default:
		return target.CreatedBy
	}
}

func shared(target *entities.AnahitaNode) bool {
	return target.Type == constants.NodeBaseHashtagEntityType ||
		target.Type == constants.NodeBaseLocationEntityType
}

// requested is the entry that asked for a profile's purge, if an
// administrator's was recorded.
const requested = `
SELECT actor_id, target_type, target_name, subject_id
FROM moderation_log
WHERE target_id = ?
  AND action IN (?, ?)
ORDER BY id DESC
LIMIT 1`

// Purged records a profile purged on request, once it is gone, when the
// request was an administrator's and recorded: the profile itself can no
// longer be read to ask.
func Purged(db *sql.DB, profileID int64) {
	if db == nil || profileID <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var (
		entry   = moderation.Entry{Action: moderation.ProfilePurged, TargetID: profileID}
		subject sql.NullInt64
	)
	err := db.QueryRowContext(ctx, requested, profileID,
		moderation.PurgeRequested, moderation.RemovedAsSpam,
	).Scan(&entry.ActorID, &entry.TargetType, &entry.TargetName, &subject)
	if err == sql.ErrNoRows {
		return
	}
	if err != nil {
		log.Printf("moderation log: reading the purge request of %d: %v", profileID, err)
		return
	}
	entry.SubjectID = subject.Int64
	moderation.Log(db, entry)
}
