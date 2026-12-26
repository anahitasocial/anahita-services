package repositories

import (
	"context"
	"errors"
)

// ErrNotFeaturable is returned when featuring an actor that is disabled,
// archived or deleted.
//
// The featured list is what onboarding offers a new member to follow, and
// every one of those states is a reason not to: a disabled account is
// suspended, an archived one is finished and no longer pushed at anybody, and
// a deleted one is on its way out. The list's own query drops them too — this
// refuses the write so that a super administrator is told, rather than
// featuring somebody who then silently never appears.
//
// The message is what crosses gRPC, and callers match on it.
var ErrNotFeaturable = errors.New("not_featurable")

// EditFeatured features or unfeatures an actor.
//
// A statement by the installation, not by the actor, so it is its own
// single-purpose write rather than a field on Edit — which writes the whole
// node from whatever it was handed.
//
// Featuring stamps featured_at only when it is not already set, so featuring
// twice does not move the actor to the top of the list; the date is also the
// order, and re-featuring is not a way to bump somebody. Unfeaturing clears it
// whatever state the actor is in — taking a disabled account off the list is
// always allowed.
//
// Returns false when nothing changed: already in that state, or absent.
const setDiscoverable = `
UPDATE nodes
SET discoverable = ?
WHERE id = ?
  AND discoverable <> ?;
`

// EditDiscoverable says whether a profile chose to be discovered (roadmap
// row 185 of anahita-web); true when that changed it.
func (r *nodesRepo) EditDiscoverable(id int64, discoverable bool) (bool, error) {
	if id <= 0 {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()
	return r.execChanged(ctx, setDiscoverable, discoverable, id, discoverable)
}

// The mark of a domain proved (roadmap row 63 of anahita-web): verified
// says there is one, verified_domain is which. Only on a profile made here.
// A change is a change to the profile (updated_at), which other servers
// are sent: the domain goes to the fediverse as a link.
const setVerifiedDomain = `
UPDATE nodes
SET verified = ?,
    verified_domain = ?,
    updated_at = NOW()
WHERE id = ?
  AND type LIKE 'node.actor.%'
  AND uri IS NULL
  AND verified_domain <> ?`

// EditVerifiedDomain marks an actor verified for a domain, or takes the mark
// off with an empty one; true when that changed it.
func (r *nodesRepo) EditVerifiedDomain(id int64, domain string) (bool, error) {
	if id <= 0 {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()
	return r.execChanged(ctx, setVerifiedDomain, domain != "", domain, id, domain)
}

// A lapsed proof takes off only its own mark: a channel verified for one
// domain keeps it when another, its feed's, lapses.
const lapseVerifiedDomain = `
UPDATE nodes
SET verified = 0,
    verified_domain = '',
    updated_at = NOW()
WHERE id = ?
  AND verified_domain = ?`

// A proof found again puts its mark back only where there is none.
const restoreVerifiedDomain = `
UPDATE nodes
SET verified = 1,
    verified_domain = ?,
    updated_at = NOW()
WHERE id = ?
  AND type LIKE 'node.actor.%'
  AND uri IS NULL
  AND verified_domain = ''`

func (r *nodesRepo) LapseVerifiedDomain(id int64, domain string) (bool, error) {
	if id <= 0 || domain == "" {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()
	return r.execChanged(ctx, lapseVerifiedDomain, id, domain)
}

func (r *nodesRepo) RestoreVerifiedDomain(id int64, domain string) (bool, error) {
	if id <= 0 || domain == "" {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()
	return r.execChanged(ctx, restoreVerifiedDomain, domain, id)
}

func (r *nodesRepo) EditFeatured(id int64, featured bool) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), r.dbTimeout)
	defer cancel()

	if id <= 0 {
		return false, nil
	}

	if !featured {
		const query = `
UPDATE nodes
SET featured_at = NULL
WHERE id = ? AND featured_at IS NOT NULL;
`
		return r.execChanged(ctx, query, id)
	}

	// The lifecycle guard is in the statement, not only in the check below,
	// so an actor disabled between the two cannot slip onto the list.
	const query = `
UPDATE nodes
SET featured_at = NOW()
WHERE id = ? AND featured_at IS NULL
  AND enabled = 1 AND archived_at IS NULL AND deleted_at IS NULL;
`
	changed, err := r.execChanged(ctx, query, id)
	if err != nil || changed {
		return changed, err
	}

	// Nothing changed. Either it was already featured, which is success, or it
	// is in a state that cannot be featured, which the caller has to be told.
	const check = `
SELECT COUNT(*) FROM nodes
WHERE id = ? AND (enabled = 0 OR archived_at IS NOT NULL OR deleted_at IS NOT NULL);
`
	var refused int
	if err := r.db.QueryRowContext(ctx, check, id).Scan(&refused); err != nil {
		return false, err
	}
	if refused > 0 {
		return false, ErrNotFeaturable
	}

	return false, nil
}

// execChanged runs a single-row UPDATE and reports whether it touched a row.
func (r *nodesRepo) execChanged(ctx context.Context, query string, args ...any) (bool, error) {
	result, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return affected > 0, nil
}
