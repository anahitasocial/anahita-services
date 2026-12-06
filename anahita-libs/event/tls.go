package event

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/url"
	"os"
	"strings"

	"anahita-libs/constants"

	amqp "github.com/rabbitmq/amqp091-go"
)

// TLS to RabbitMQ (roadmap row 194 of anahita-web), read as MYSQL_TLS is
// (anahita-libs/data):
//
//	AMQP_TLS     "on" or "off". Unset means on, except with ENV=dev or no
//	             ENV at all.
//	AMQP_TLS_CA  the authority the broker's certificate is checked against.
//	             Default /run/secrets/grpc/ca.crt, the installation's own.
//
// With TLS on, AMQP_ADDR must be amqps://: an amqp:// address is refused,
// never sent in plain text. Keys are agreed as Go agrees them,
// X25519MLKEM768 first, which RabbitMQ on Erlang 28 or later agrees too.
const (
	AMQPTLSEnv   = "AMQP_TLS"
	AMQPTLSCAEnv = "AMQP_TLS_CA"

	DefaultAMQPTLSCA = "/run/secrets/grpc/ca.crt"
)

// AMQPTLS is what the environment asks for.
type AMQPTLS struct {
	Enabled bool
	CA      string
}

// AMQPTLSFromEnv reads AMQP_TLS, AMQP_TLS_CA and ENV.
func AMQPTLSFromEnv() (AMQPTLS, error) {
	settings := AMQPTLS{CA: os.Getenv(AMQPTLSCAEnv)}
	if settings.CA == "" {
		settings.CA = DefaultAMQPTLSCA
	}

	switch mode := strings.ToLower(strings.TrimSpace(os.Getenv(AMQPTLSEnv))); mode {
	case "on":
		settings.Enabled = true
	case "off":
	case "":
		env := os.Getenv("ENV")
		settings.Enabled = env != "" && env != constants.ConfigEnvDev
	default:
		return settings, fmt.Errorf("%s must be \"on\" or \"off\", not %q", AMQPTLSEnv, mode)
	}
	return settings, nil
}

// tlsConfigFor is how an address is dialled: nil for plain text, with TLS
// off; with it on, the broker checked against the authority, its name the
// address's host (amqp091-go fills it in).
func tlsConfigFor(addr string, settings AMQPTLS) (*tls.Config, error) {
	if !settings.Enabled {
		return nil, nil
	}
	address, err := url.Parse(addr)
	if err != nil {
		return nil, fmt.Errorf("AMQP_ADDR: %w", err)
	}
	if address.Scheme != "amqps" {
		return nil, fmt.Errorf("%s is on, and AMQP_ADDR is %s://, not amqps:// (port 5671), "+
			"or set %s=off", AMQPTLSEnv, address.Scheme, AMQPTLSEnv)
	}

	authority, err := os.ReadFile(settings.CA)
	if err != nil {
		return nil, fmt.Errorf("%s is on, and the authority to check RabbitMQ against cannot be read: %w "+
			"(set %s, or %s=off)", AMQPTLSEnv, err, AMQPTLSCAEnv, AMQPTLSEnv)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(authority) {
		return nil, fmt.Errorf("%s holds no certificate", settings.CA)
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool}, nil
}

// dial connects to the bus as the settings say.
func dial(addr string) (*amqp.Connection, error) {
	settings, err := AMQPTLSFromEnv()
	if err != nil {
		return nil, err
	}
	config, err := tlsConfigFor(addr, settings)
	if err != nil {
		return nil, err
	}
	if config == nil {
		return amqp.Dial(addr)
	}
	return amqp.DialTLS(addr, config)
}
