package repositories

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

// What other ActivityPub servers say of themselves in their NodeInfo, as
// far as it is needed here (anahita-web roadmap row 123, phase 2): whether
// a server keeps messages encrypted, as Anahita does.

// Server is what is kept of one server.
type Server struct {
	Domain          string
	EncryptedAtRest bool
	// When it is to be read again: a week after it was read, an hour
	// after it could not be.
	NextCheckAt time.Time
}

// ServersInterface keeps what other servers say of themselves.
type ServersInterface interface {
	// Read is what is kept of these servers, by their domain; a server
	// never read is not in it.
	Read(domains []string) (map[string]*Server, error)
	// Add keeps what was just read of a server, in place of what was.
	Add(server *Server) error
}

type Servers struct {
	db *sql.DB
}

func NewServers(db *sql.DB) *Servers {
	return &Servers{db: db}
}

const selectServers = `
	SELECT
		domain,
		encrypted_at_rest,
		next_check_at
	FROM activitypub_servers
	WHERE domain IN (%s)`

func (repo *Servers) Read(domains []string) (map[string]*Server, error) {
	found := map[string]*Server{}
	if len(domains) == 0 {
		return found, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	args := make([]any, len(domains))
	for i, domain := range domains {
		args[i] = domain
	}
	query := strings.Replace(selectServers, "%s", strings.TrimSuffix(strings.Repeat("?,", len(domains)), ","), 1)
	rows, err := repo.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		server := &Server{}
		if err := rows.Scan(&server.Domain, &server.EncryptedAtRest, &server.NextCheckAt); err != nil {
			return nil, err
		}
		found[server.Domain] = server
	}
	return found, rows.Err()
}

const upsertServer = `
	INSERT INTO activitypub_servers
		(domain, encrypted_at_rest, next_check_at)
	VALUES
		(?, ?, ?)
	ON DUPLICATE KEY UPDATE
		encrypted_at_rest = VALUES(encrypted_at_rest),
		next_check_at = VALUES(next_check_at)`

func (repo *Servers) Add(server *Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbTimeout)
	defer cancel()
	_, err := repo.db.ExecContext(ctx, upsertServer, server.Domain, server.EncryptedAtRest, server.NextCheckAt.UTC())
	return err
}
