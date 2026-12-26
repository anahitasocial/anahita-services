package federation

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// The servers an installation federates with when it federates only with
// chosen servers (docs/federation.md, "Only chosen servers"; roadmap row
// 209 of anahita-web): a list and a switch, kept by super administrators.
// With the switch on, IsBlocked refuses every server not on the list.

// DomainAllow is a server on the list of allowed.
type DomainAllow struct {
	// The server's name; `bsky.app` is Bluesky, as a whole.
	Domain string `json:"domain"`
	// The super administrator who allowed it.
	CreatedBy int64 `json:"created_by"`
	// When.
	CreatedAt time.Time `json:"created_at"`
}

// AllowsInterface is the servers allowed, and the switch.
type AllowsInterface interface {
	// BrowseAllowed is a page of the list, by name, and how many there are
	// in all. `search` narrows it to the names it is found in.
	BrowseAllowed(search string, limit, offset int) ([]*DomainAllow, int, error)
	// CountAllowed is how many there are.
	CountAllowed() (int, error)
	// Allow puts a server on the list.
	Allow(allow *DomainAllow) error
	// Disallow takes one off.
	Disallow(domain string) error
	// ReadOnlyAllowed says, from the database and not from what is
	// remembered, whether only the allowed are federated with.
	ReadOnlyAllowed() (bool, error)
	// EditOnlyAllowed turns the switch on or off.
	EditOnlyAllowed(only bool, by int64) error
}

const countAllows = `
SELECT COUNT(*)
FROM federation_domain_allows
WHERE domain LIKE ? ESCAPE '!'`

const browseAllows = `
SELECT domain, created_by, created_at
FROM federation_domain_allows
WHERE domain LIKE ? ESCAPE '!'
ORDER BY domain
LIMIT ? OFFSET ?`

func (repo *Blocks) BrowseAllowed(search string, limit, offset int) ([]*DomainAllow, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), blocksTimeout)
	defer cancel()

	pattern := "%" + likeEscaper.Replace(strings.TrimSpace(search)) + "%"

	var total int
	if err := repo.db.QueryRowContext(ctx, countAllows, pattern).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := repo.db.QueryContext(ctx, browseAllows, pattern, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	allows := []*DomainAllow{}
	for rows.Next() {
		allow := &DomainAllow{}
		if err := rows.Scan(&allow.Domain, &allow.CreatedBy, &allow.CreatedAt); err != nil {
			return nil, 0, err
		}
		allows = append(allows, allow)
	}
	return allows, total, rows.Err()
}

const countAllAllows = `
SELECT COUNT(*)
FROM federation_domain_allows`

func (repo *Blocks) CountAllowed() (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), blocksTimeout)
	defer cancel()

	var total int
	err := repo.db.QueryRowContext(ctx, countAllAllows).Scan(&total)
	return total, err
}

const addAllow = `
INSERT IGNORE INTO federation_domain_allows (domain, created_by, created_at)
VALUES (?, ?, ?)`

func (repo *Blocks) Allow(allow *DomainAllow) error {
	ctx, cancel := context.WithTimeout(context.Background(), blocksTimeout)
	defer cancel()

	if allow.CreatedAt.IsZero() {
		allow.CreatedAt = time.Now().UTC()
	}
	_, err := repo.db.ExecContext(ctx, addAllow, allow.Domain, allow.CreatedBy, allow.CreatedAt)
	repo.forget()
	return err
}

const deleteAllow = `
DELETE FROM federation_domain_allows
WHERE domain = ?`

func (repo *Blocks) Disallow(domain string) error {
	ctx, cancel := context.WithTimeout(context.Background(), blocksTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, deleteAllow, domain)
	repo.forget()
	return err
}

func (repo *Blocks) ReadOnlyAllowed() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), blocksTimeout)
	defer cancel()

	var value string
	err := repo.db.QueryRowContext(ctx, readAllowOnly).Scan(&value)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return value == "on", err
}

const setAllowOnly = `
INSERT INTO federation_settings (name, value, changed_by, changed_at)
VALUES ('allow_only', ?, ?, ?)
ON DUPLICATE KEY UPDATE
    value = VALUES(value),
    changed_by = VALUES(changed_by),
    changed_at = VALUES(changed_at)`

func (repo *Blocks) EditOnlyAllowed(only bool, by int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), blocksTimeout)
	defer cancel()

	value := "off"
	if only {
		value = "on"
	}
	_, err := repo.db.ExecContext(ctx, setAllowOnly, value, by, time.Now().UTC())
	repo.forget()
	return err
}
