package federation

import (
	"context"
	"database/sql"
	"sort"
	"strings"
	"sync"
	"time"
)

// The servers an installation refuses or limits, and the ones it alone
// federates with when it federates only with chosen servers, whichever
// protocol they speak: kept by super administrators, read by every service
// that goes out to other servers (docs/federation.md, "Servers that are
// refused", "Servers that are limited" and "Only chosen servers"; roadmap
// rows 108, 209 and 210 of anahita-web).

// What is done to a server on the list.
const (
	// Refused: not listened to, sent nothing, not looked up.
	SeverityRefuse = "refuse"
	// Limited: its posts reach only those who follow its profiles, and a
	// follow from it waits for approval.
	SeverityLimit = "limit"
)

// IsSeverity says whether a severity is one of the two.
func IsSeverity(severity string) bool {
	return severity == SeverityRefuse || severity == SeverityLimit
}

// DomainBlock is a server this installation refuses, or limits.
type DomainBlock struct {
	// The server's name.
	Domain string `json:"domain"`
	// SeverityRefuse or SeverityLimit.
	Severity string `json:"severity"`
	// Why.
	Reason string `json:"reason"`
	// The super administrator who refused or limited it.
	CreatedBy int64 `json:"created_by"`
	// When.
	CreatedAt time.Time `json:"created_at"`
}

// BlocksInterface is the servers that are refused or limited, and the
// ones allowed.
type BlocksInterface interface {
	// IsBlocked says whether this server will have nothing to do with
	// another: refused, by its own name or any name it is under, or not
	// allowed while only chosen servers are.
	IsBlocked(domain string) bool
	// IsRefused says whether a server is on the list of refused alone,
	// whatever is allowed: for what a server that was let in points to
	// elsewhere, its pictures on another host, a handle on Bluesky.
	IsRefused(domain string) bool
	// IsLimited says whether a server is limited, by its own name or any
	// name it is under.
	IsLimited(domain string) bool
	// Browse is a page of the list, by name, and how many there are in
	// all. `search` narrows it to the names and reasons it is found in.
	Browse(search string, limit, offset int) ([]*DomainBlock, int, error)
	// Add refuses or limits a server, or changes which, or why.
	Add(block *DomainBlock) error
	Delete(domain string) error
	// All is the whole list, by name: to download, and to compare a file
	// with.
	All() ([]*DomainBlock, error)
	// AddMany refuses or limits servers that are on the list of neither
	// yet, in one transaction, and leaves those that are as they were. It
	// says how many it added.
	AddMany(blocks []*DomainBlock) (int, error)
}

// How long the lists are remembered before they are read again. They are
// asked of every message that arrives; a change that takes half a minute to
// take hold is the price of not asking the database each time.
const blocksRemembered = 30 * time.Second

const blocksTimeout = 3 * time.Second

// blockLists is everything IsBlocked, IsRefused and IsLimited answer from,
// read together.
type blockLists struct {
	refused map[string]bool
	limited map[string]bool
	allowed map[string]bool
	// Only the allowed are federated with.
	only bool
}

type Blocks struct {
	db *sql.DB

	// This server's own names: never refused for not being allowed.
	own []string

	mu     sync.Mutex
	lists  *blockLists
	readAt time.Time
}

func NewBlocks(db *sql.DB) *Blocks {
	return &Blocks{db: db}
}

// WithOwn names this server, so that nothing of its own is refused while
// only chosen servers are federated with: its address, its API's.
func (repo *Blocks) WithOwn(names ...string) *Blocks {
	for _, name := range names {
		if name = CleanDomain(name); name != "" {
			repo.own = append(repo.own, name)
		}
	}
	return repo
}

// CleanDomain is a server's name as it is kept and compared: lower case,
// with nothing around it, and no address or handle left on it.
func CleanDomain(domain string) string {
	domain = strings.ToLower(strings.TrimSpace(domain))
	domain = strings.TrimPrefix(strings.TrimPrefix(domain, "https://"), "http://")
	if at := strings.LastIndex(domain, "@"); at >= 0 {
		domain = domain[at+1:]
	}
	if slash := strings.IndexAny(domain, "/:"); slash >= 0 {
		domain = domain[:slash]
	}
	return strings.Trim(domain, ".")
}

// covered says whether a name, or any name it is under, is in a list.
func covered(list map[string]bool, domain string) bool {
	for {
		if list[domain] {
			return true
		}
		dot := strings.Index(domain, ".")
		if dot < 0 {
			return false
		}
		domain = domain[dot+1:]
	}
}

// isOwn says whether a name is this server's, or under it.
func (repo *Blocks) isOwn(domain string) bool {
	for _, own := range repo.own {
		if domain == own || strings.HasSuffix(domain, "."+own) {
			return true
		}
	}
	return false
}

func (repo *Blocks) IsBlocked(domain string) bool {
	domain = CleanDomain(domain)
	if domain == "" {
		return false
	}
	lists := repo.remembered()
	if covered(lists.refused, domain) {
		return true
	}
	return lists.only && !covered(lists.allowed, domain) && !repo.isOwn(domain)
}

func (repo *Blocks) IsRefused(domain string) bool {
	domain = CleanDomain(domain)
	return domain != "" && covered(repo.remembered().refused, domain)
}

func (repo *Blocks) IsLimited(domain string) bool {
	domain = CleanDomain(domain)
	return domain != "" && covered(repo.remembered().limited, domain)
}

// Limited is every server limited, by name: for the graph, which leaves
// their posts out of what is found (roadmap row 210).
func (repo *Blocks) Limited() []string {
	limited := repo.remembered().limited
	names := make([]string, 0, len(limited))
	for name := range limited {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// OnlyAllowed says whether only the allowed servers are federated with.
func (repo *Blocks) OnlyAllowed() bool {
	return repo.remembered().only
}

const readBlockedDomains = `
SELECT domain, severity
FROM federation_domain_blocks`

const readAllowedDomains = `
SELECT domain
FROM federation_domain_allows`

const readAllowOnly = `
SELECT value
FROM federation_settings
WHERE name = 'allow_only'`

// remembered is the lists, read again when they are stale. When they
// cannot be read the last ones known are kept: a database that is away for
// a moment does not open the door to everybody who was refused.
func (repo *Blocks) remembered() *blockLists {
	repo.mu.Lock()
	defer repo.mu.Unlock()

	if repo.lists != nil && time.Since(repo.readAt) < blocksRemembered {
		return repo.lists
	}

	lists, err := repo.read()
	if err != nil {
		if repo.lists == nil {
			repo.lists = &blockLists{refused: map[string]bool{}, limited: map[string]bool{}, allowed: map[string]bool{}}
		}
		return repo.lists
	}
	repo.lists, repo.readAt = lists, time.Now()
	return lists
}

func (repo *Blocks) read() (*blockLists, error) {
	ctx, cancel := context.WithTimeout(context.Background(), blocksTimeout)
	defer cancel()

	lists := &blockLists{refused: map[string]bool{}, limited: map[string]bool{}, allowed: map[string]bool{}}

	rows, err := repo.db.QueryContext(ctx, readBlockedDomains)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var domain, severity string
		if rows.Scan(&domain, &severity) != nil {
			continue
		}
		if severity == SeverityLimit {
			lists.limited[domain] = true
		} else {
			lists.refused[domain] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = repo.db.QueryContext(ctx, readAllowedDomains)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var domain string
		if rows.Scan(&domain) == nil {
			lists.allowed[domain] = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var value string
	switch err := repo.db.QueryRowContext(ctx, readAllowOnly).Scan(&value); {
	case err == sql.ErrNoRows:
	case err != nil:
		return nil, err
	default:
		lists.only = value == "on"
	}
	return lists, nil
}

func (repo *Blocks) forget() {
	repo.mu.Lock()
	repo.readAt = time.Time{}
	repo.mu.Unlock()
}

const countBlocks = `
SELECT COUNT(*)
FROM federation_domain_blocks
WHERE domain LIKE ? ESCAPE '!'
   OR reason LIKE ? ESCAPE '!'`

const browseBlocks = `
SELECT domain, severity, reason, created_by, created_at
FROM federation_domain_blocks
WHERE domain LIKE ? ESCAPE '!'
   OR reason LIKE ? ESCAPE '!'
ORDER BY domain
LIMIT ? OFFSET ?`

// What is searched for is looked for as it was typed, not as a pattern.
var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// Browse reads a page and not the list: an installation that takes a list
// of servers to refuse from somebody else has thousands.
func (repo *Blocks) Browse(search string, limit, offset int) ([]*DomainBlock, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), blocksTimeout)
	defer cancel()

	pattern := "%" + likeEscaper.Replace(strings.TrimSpace(search)) + "%"

	var total int
	if err := repo.db.QueryRowContext(ctx, countBlocks, pattern, pattern).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := repo.db.QueryContext(ctx, browseBlocks, pattern, pattern, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	blocks := []*DomainBlock{}
	for rows.Next() {
		block := &DomainBlock{}
		if err := rows.Scan(&block.Domain, &block.Severity, &block.Reason, &block.CreatedBy, &block.CreatedAt); err != nil {
			return nil, 0, err
		}
		blocks = append(blocks, block)
	}
	return blocks, total, rows.Err()
}

const addBlock = `
INSERT INTO federation_domain_blocks (domain, severity, reason, created_by, created_at)
VALUES (?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
    severity = VALUES(severity),
    reason = VALUES(reason)`

func (repo *Blocks) Add(block *DomainBlock) error {
	ctx, cancel := context.WithTimeout(context.Background(), blocksTimeout)
	defer cancel()

	if block.CreatedAt.IsZero() {
		block.CreatedAt = time.Now().UTC()
	}
	block.Severity = severityOf(block)
	_, err := repo.db.ExecContext(ctx, addBlock, block.Domain, block.Severity, block.Reason, block.CreatedBy, block.CreatedAt)
	repo.forget()
	return err
}

const deleteBlock = `
DELETE FROM federation_domain_blocks
WHERE domain = ?`

func (repo *Blocks) Delete(domain string) error {
	ctx, cancel := context.WithTimeout(context.Background(), blocksTimeout)
	defer cancel()

	_, err := repo.db.ExecContext(ctx, deleteBlock, domain)
	repo.forget()
	return err
}

const allBlocks = `
SELECT domain, severity, reason, created_by, created_at
FROM federation_domain_blocks
ORDER BY domain`

func (repo *Blocks) All() ([]*DomainBlock, error) {
	ctx, cancel := context.WithTimeout(context.Background(), blocksTimeout)
	defer cancel()

	rows, err := repo.db.QueryContext(ctx, allBlocks)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	blocks := []*DomainBlock{}
	for rows.Next() {
		block := &DomainBlock{}
		if err := rows.Scan(&block.Domain, &block.Severity, &block.Reason, &block.CreatedBy, &block.CreatedAt); err != nil {
			return nil, err
		}
		blocks = append(blocks, block)
	}
	return blocks, rows.Err()
}

// A server refused or limited already stays as it is, with its reason.
const addBlockIfNew = `
INSERT IGNORE INTO federation_domain_blocks (domain, severity, reason, created_by, created_at)
VALUES (?, ?, ?, ?, ?)`

// severityOf is a block's severity, a refusal when it says none.
func severityOf(block *DomainBlock) string {
	if block.Severity == SeverityLimit {
		return SeverityLimit
	}
	return SeverityRefuse
}

// How long a whole file may take: thousands of rows, one at a time.
const blocksManyTimeout = 30 * time.Second

func (repo *Blocks) AddMany(blocks []*DomainBlock) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), blocksManyTimeout)
	defer cancel()

	tx, err := repo.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, addBlockIfNew)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	now := time.Now().UTC()
	added := 0
	for _, block := range blocks {
		result, err := stmt.ExecContext(ctx, block.Domain, severityOf(block), block.Reason, block.CreatedBy, now)
		if err != nil {
			return 0, err
		}
		if n, _ := result.RowsAffected(); n > 0 {
			added++
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	repo.forget()
	return added, nil
}
