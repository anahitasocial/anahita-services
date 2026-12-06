package data

import (
	"github.com/go-sql-driver/mysql"

	"database/sql"
	"log"
	"time"
)

// Pool is how many connections a service keeps to MySQL. Zero leaves the
// database/sql default: no limit on open connections, two idle.
type Pool struct {
	MaxOpen int
	MaxIdle int
}

// Open connects to MySQL, waiting for it while it may still be starting:
// fifteen tries, two seconds apart. A connection is recycled after five
// minutes, before MySQL or a proxy between drops it.
//
// Encrypted as MYSQL_TLS says (tls.go). A setting that is wrong, or an
// authority that cannot be read, is an error at once, not waited out.
func Open(dsn string, pool Pool) (*sql.DB, error) {
	settings, err := MySQLTLSFromEnv()
	if err != nil {
		return nil, err
	}
	cfg, err := connectorConfig(dsn, settings)
	if err != nil {
		return nil, err
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	log.Printf("database: TLS %v", cfg.TLS != nil)

	var lastErr error
	for attempt := 1; attempt <= 15; attempt++ {
		db := sql.OpenDB(connector)
		if err = db.Ping(); err == nil {
			if pool.MaxOpen > 0 {
				db.SetMaxOpenConns(pool.MaxOpen)
			}
			if pool.MaxIdle > 0 {
				db.SetMaxIdleConns(pool.MaxIdle)
			}
			db.SetConnMaxLifetime(5 * time.Minute)
			return db, nil
		}
		_ = db.Close()

		lastErr = err
		log.Printf("database not ready (attempt %d): %v", attempt, err)
		time.Sleep(2 * time.Second)
	}

	return nil, lastErr
}

// ConnectToDB is Open with the default pool, for the services that check for
// nil rather than an error.
func ConnectToDB(dsn string) *sql.DB {
	db, err := Open(dsn, Pool{})
	if err != nil {
		log.Println(err)
		return nil
	}
	log.Println("Connected to database!")
	return db
}
