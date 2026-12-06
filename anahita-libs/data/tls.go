package data

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"strings"

	"anahita-libs/constants"

	"github.com/go-sql-driver/mysql"
)

// TLS to MySQL (roadmap row 194 of anahita-web): read the same way by every
// service, as GRPC_TLS is (anahita-libs/grpctls).
//
//	MYSQL_TLS     "on" or "off". Unset means on, except with ENV=dev or
//	              no ENV at all.
//	MYSQL_TLS_CA  the authority the server's certificate is checked
//	              against. Default /run/secrets/grpc/ca.crt, the
//	              installation's own, which every service mounts already;
//	              on RDS, AWS's bundle.
//
// It fails closed: with TLS on and no authority to check the server
// against, a service does not start, rather than send in plain text. A DSN
// that says tls= itself is the operator's choice, and is left as it is.
const (
	MySQLTLSEnv   = "MYSQL_TLS"
	MySQLTLSCAEnv = "MYSQL_TLS_CA"

	// DefaultMySQLTLSCA is the installation's own authority, where the gRPC
	// certificates are mounted.
	DefaultMySQLTLSCA = "/run/secrets/grpc/ca.crt"
)

// MySQLTLS is what the environment asks for.
type MySQLTLS struct {
	Enabled bool
	CA      string
}

// MySQLTLSFromEnv reads MYSQL_TLS, MYSQL_TLS_CA and ENV.
func MySQLTLSFromEnv() (MySQLTLS, error) {
	settings := MySQLTLS{CA: os.Getenv(MySQLTLSCAEnv)}
	if settings.CA == "" {
		settings.CA = DefaultMySQLTLSCA
	}

	switch mode := strings.ToLower(strings.TrimSpace(os.Getenv(MySQLTLSEnv))); mode {
	case "on":
		settings.Enabled = true
	case "off":
	case "":
		// Plain text only on a developer's machine: anywhere else,
		// forgetting the setting must not be what turns encryption off.
		env := os.Getenv("ENV")
		settings.Enabled = env != "" && env != constants.ConfigEnvDev
	default:
		return settings, fmt.Errorf("%s must be \"on\" or \"off\", not %q", MySQLTLSEnv, mode)
	}
	return settings, nil
}

// connectorConfig is the DSN as the driver reads it, with TLS to the server
// when the settings ask for it.
func connectorConfig(dsn string, settings MySQLTLS) (*mysql.Config, error) {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, err
	}
	if !settings.Enabled || cfg.TLSConfig != "" {
		return cfg, nil
	}

	authority, err := os.ReadFile(settings.CA)
	if err != nil {
		return nil, fmt.Errorf("%s is on, and the authority to check MySQL against cannot be read: %w "+
			"(set %s, or %s=off)", MySQLTLSEnv, err, MySQLTLSCAEnv, MySQLTLSEnv)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(authority) {
		return nil, fmt.Errorf("%s holds no certificate", settings.CA)
	}

	// The server's name is the DSN's host, filled in by the driver. Keys
	// are agreed as Go agrees them, X25519MLKEM768 first, where the server
	// can.
	cfg.TLS = &tls.Config{
		MinVersion: tls.VersionTLS12,
		RootCAs:    pool,
	}
	return cfg, nil
}
