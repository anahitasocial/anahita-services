package sessions

import (
	"anahita-libs/constants"
	"anahita-libs/getenv"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/go-redis/redis"
)

// ValkeyTLSEnv turns on TLS for the Valkey connection. Managed Valkey and Redis
// offerings usually accept nothing else, and until this existed the address
// and password were the only things that could be configured.
//
// Read from the environment here, not through each service's config, because
// every service that uses Valkey builds its client in this package and the
// setting means the same thing in all of them.
//
// Unset, it is on, except with ENV=dev or no ENV at all (roadmap row 195, as
// MYSQL_TLS and AMQP_TLS): true or on, false or off.
const ValkeyTLSEnv = "VALKEY_TLS"

// ValkeyTLSCAEnv names a private authority to check the server against, in
// place of the installation's own. Either way the public authorities are
// trusted too, for a managed Valkey such as ElastiCache.
const ValkeyTLSCAEnv = "VALKEY_TLS_CA"

// DefaultValkeyTLSCA is the installation's own authority, which gives the
// valkey component its certificate and which every service mounts already.
const DefaultValkeyTLSCA = "/run/secrets/grpc/ca.crt"

// oldTLSEnv is ValkeyTLSEnv's name before Valkey took Redis's place
// (roadmap row 165), read for one release.
const oldTLSEnv = "REDIS_TLS"

// valkeyConnection is what both clients in this package need to connect.
type valkeyConnection interface {
	GetValkeyAddr() string
	GetValkeyPassword() string
	GetValkeyDB() int
}

// valkeyOptions builds the client options, with TLS when VALKEY_TLS says so.
//
// An unparsable value is an error, not "false": a deployment that asked for
// TLS with VALKEY_TLS=yes and silently got a plaintext connection would send
// session data in the clear while believing otherwise.
func valkeyOptions(config valkeyConnection) (*redis.Options, error) {
	options := &redis.Options{
		Addr:     config.GetValkeyAddr(),
		Password: config.GetValkeyPassword(),
		DB:       config.GetValkeyDB(),
	}

	useTLS, err := valkeyTLSFromEnv()
	if err != nil || !useTLS {
		return options, err
	}

	roots, err := valkeyAuthorities()
	if err != nil {
		return nil, err
	}
	// The server's certificate is checked against the host in VALKEY_ADDR.
	host, _, err := net.SplitHostPort(options.Addr)
	if err != nil {
		host = options.Addr
	}
	options.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host, RootCAs: roots}
	return options, nil
}

// valkeyTLSFromEnv reads VALKEY_TLS (or REDIS_TLS) and ENV.
func valkeyTLSFromEnv() (bool, error) {
	value := strings.ToLower(strings.TrimSpace(getenv.Renamed(ValkeyTLSEnv, oldTLSEnv)))
	switch value {
	case "":
		env := os.Getenv("ENV")
		return env != "" && env != constants.ConfigEnvDev, nil
	case "on":
		return true, nil
	case "off":
		return false, nil
	}
	useTLS, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false (on or off), not %q", ValkeyTLSEnv, value)
	}
	return useTLS, nil
}

// valkeyAuthorities is what the server is checked against: the public
// authorities, and the installation's own or the one VALKEY_TLS_CA names.
// A named authority that cannot be read stops the service; the
// installation's, when it is not mounted, is left out.
func valkeyAuthorities() (*x509.CertPool, error) {
	roots, err := x509.SystemCertPool()
	if err != nil || roots == nil {
		roots = x509.NewCertPool()
	}

	path, named := os.Getenv(ValkeyTLSCAEnv), true
	if path == "" {
		path, named = DefaultValkeyTLSCA, false
	}
	authority, err := os.ReadFile(path)
	if err != nil {
		if !named && errors.Is(err, fs.ErrNotExist) {
			return roots, nil
		}
		return nil, fmt.Errorf("%s: the authority to check Valkey against cannot be read: %w", ValkeyTLSCAEnv, err)
	}
	if !roots.AppendCertsFromPEM(authority) {
		return nil, fmt.Errorf("%s holds no certificate", path)
	}
	return roots, nil
}
