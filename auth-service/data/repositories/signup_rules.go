package repositories

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// The administrators' rules for sign-ups (roadmap row 190 of anahita-web;
// docs/registration.md, "Who may sign up"): email domains and addresses to
// refuse sign-ups from, or to send to approval.

// What a rule does to a sign-up it matches.
const (
	SignupRuleRefuse   = "refuse"
	SignupRuleApproval = "approval"
)

// SignupEmailDomain is an email domain refused, or sent to approval. It
// covers every name under it.
type SignupEmailDomain struct {
	// The domain: example.com.
	Domain string `json:"domain"`
	// `refuse` or `approval`.
	Action string `json:"action"`
	// Why, for the administrators who come after.
	Note string `json:"note"`
	// The administrator who made it.
	CreatedBy int64 `json:"created_by"`
	// When.
	CreatedAt time.Time `json:"created_at"`
}

// SignupAddressRule is an address or a range refused, or sent to approval.
type SignupAddressRule struct {
	// Its id: what deleting it names.
	ID int64 `json:"id"`
	// The address or range, as CIDR: 203.0.113.0/24.
	CIDR string `json:"cidr"`
	// `refuse` or `approval`.
	Action string `json:"action"`
	// Why.
	Note string `json:"note"`
	// When it stops; none for good.
	ExpiresAt *time.Time `json:"expires_at"`
	// The administrator who made it.
	CreatedBy int64 `json:"created_by"`
	// When.
	CreatedAt time.Time `json:"created_at"`
}

// SignupRulesInterface is the administrators' rules for sign-ups.
type SignupRulesInterface interface {
	// BrowseDomains is a page of the domains, by name; `search` narrows it
	// to the names and notes it is found in.
	BrowseDomains(search string, limit, offset int) ([]*SignupEmailDomain, int, error)
	// Domains is every domain, for screening a sign-up.
	Domains() ([]*SignupEmailDomain, error)
	// AddDomain adds a domain, or changes what it does and why.
	AddDomain(domain *SignupEmailDomain) error
	DeleteDomain(domain string) (bool, error)

	// BrowseAddresses is a page of the address rules that have not ended,
	// newest first; `search` narrows it to the addresses and notes.
	BrowseAddresses(search string, limit, offset int) ([]*SignupAddressRule, int, error)
	// Addresses is every rule that has not ended, for screening a sign-up.
	Addresses() ([]*SignupAddressRule, error)
	// AddAddress adds a rule, or changes the one for the same range.
	AddAddress(rule *SignupAddressRule) (*SignupAddressRule, error)
	DeleteAddress(id int64) (bool, error)
}

func NewSignupRules(db *sql.DB) SignupRulesInterface {
	return &signupRules{db: db}
}

type signupRules struct {
	db *sql.DB
}

// What is searched for is looked for as it was typed, not as a pattern.
var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func likePattern(search string) string {
	return "%" + likeEscaper.Replace(strings.TrimSpace(search)) + "%"
}

const countSignupDomains = `
SELECT COUNT(*)
FROM signup_email_domains
WHERE domain LIKE ? ESCAPE '!'
   OR note LIKE ? ESCAPE '!'`

const browseSignupDomains = `
SELECT domain, action, note, created_by, created_at
FROM signup_email_domains
WHERE domain LIKE ? ESCAPE '!'
   OR note LIKE ? ESCAPE '!'
ORDER BY domain
LIMIT ? OFFSET ?`

const allSignupDomains = `
SELECT domain, action, note, created_by, created_at
FROM signup_email_domains`

func scanSignupDomains(rows *sql.Rows) ([]*SignupEmailDomain, error) {
	defer rows.Close()
	out := []*SignupEmailDomain{}
	for rows.Next() {
		d := &SignupEmailDomain{}
		if err := rows.Scan(&d.Domain, &d.Action, &d.Note, &d.CreatedBy, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (repo *signupRules) BrowseDomains(search string, limit, offset int) ([]*SignupEmailDomain, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	pattern := likePattern(search)
	var total int
	if err := repo.db.QueryRowContext(ctx, countSignupDomains, pattern, pattern).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := repo.db.QueryContext(ctx, browseSignupDomains, pattern, pattern, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	domains, err := scanSignupDomains(rows)
	return domains, total, err
}

func (repo *signupRules) Domains() ([]*SignupEmailDomain, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	rows, err := repo.db.QueryContext(ctx, allSignupDomains)
	if err != nil {
		return nil, err
	}
	return scanSignupDomains(rows)
}

const addSignupDomain = `
INSERT INTO signup_email_domains (domain, action, note, created_by, created_at)
VALUES (?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
    action = VALUES(action),
    note = VALUES(note)`

func (repo *signupRules) AddDomain(domain *SignupEmailDomain) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	if domain.CreatedAt.IsZero() {
		domain.CreatedAt = time.Now().UTC()
	}
	_, err := repo.db.ExecContext(ctx, addSignupDomain, domain.Domain, domain.Action, domain.Note, domain.CreatedBy, domain.CreatedAt)
	return err
}

const deleteSignupDomain = `
DELETE FROM signup_email_domains
WHERE domain = ?`

func (repo *signupRules) DeleteDomain(domain string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	result, err := repo.db.ExecContext(ctx, deleteSignupDomain, domain)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

const countSignupAddresses = `
SELECT COUNT(*)
FROM signup_address_rules
WHERE (expires_at IS NULL OR expires_at > ?)
  AND (cidr LIKE ? ESCAPE '!' OR note LIKE ? ESCAPE '!')`

const browseSignupAddresses = `
SELECT id, cidr, action, note, expires_at, created_by, created_at
FROM signup_address_rules
WHERE (expires_at IS NULL OR expires_at > ?)
  AND (cidr LIKE ? ESCAPE '!' OR note LIKE ? ESCAPE '!')
ORDER BY created_at DESC, id DESC
LIMIT ? OFFSET ?`

const allSignupAddresses = `
SELECT id, cidr, action, note, expires_at, created_by, created_at
FROM signup_address_rules
WHERE expires_at IS NULL
   OR expires_at > ?`

func scanSignupAddresses(rows *sql.Rows) ([]*SignupAddressRule, error) {
	defer rows.Close()
	out := []*SignupAddressRule{}
	for rows.Next() {
		r := &SignupAddressRule{}
		var expires sql.NullTime
		if err := rows.Scan(&r.ID, &r.CIDR, &r.Action, &r.Note, &expires, &r.CreatedBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		if expires.Valid {
			t := expires.Time
			r.ExpiresAt = &t
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (repo *signupRules) BrowseAddresses(search string, limit, offset int) ([]*SignupAddressRule, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	now := time.Now().UTC()
	pattern := likePattern(search)
	var total int
	if err := repo.db.QueryRowContext(ctx, countSignupAddresses, now, pattern, pattern).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := repo.db.QueryContext(ctx, browseSignupAddresses, now, pattern, pattern, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	rules, err := scanSignupAddresses(rows)
	return rules, total, err
}

func (repo *signupRules) Addresses() ([]*SignupAddressRule, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	rows, err := repo.db.QueryContext(ctx, allSignupAddresses, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	return scanSignupAddresses(rows)
}

const addSignupAddress = `
INSERT INTO signup_address_rules (cidr, action, note, expires_at, created_by, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
    action = VALUES(action),
    note = VALUES(note),
    expires_at = VALUES(expires_at)`

const readSignupAddressByCIDR = `
SELECT id, cidr, action, note, expires_at, created_by, created_at
FROM signup_address_rules
WHERE cidr = ?`

func (repo *signupRules) AddAddress(rule *SignupAddressRule) (*SignupAddressRule, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	var expires any
	if rule.ExpiresAt != nil {
		expires = rule.ExpiresAt.UTC()
	}
	if _, err := repo.db.ExecContext(ctx, addSignupAddress, rule.CIDR, rule.Action, rule.Note, expires, rule.CreatedBy, time.Now().UTC()); err != nil {
		return nil, err
	}
	rows, err := repo.db.QueryContext(ctx, readSignupAddressByCIDR, rule.CIDR)
	if err != nil {
		return nil, err
	}
	kept, err := scanSignupAddresses(rows)
	if err != nil || len(kept) == 0 {
		return nil, err
	}
	return kept[0], nil
}

const deleteSignupAddress = `
DELETE FROM signup_address_rules
WHERE id = ?`

func (repo *signupRules) DeleteAddress(id int64) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()

	result, err := repo.db.ExecContext(ctx, deleteSignupAddress, id)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}
