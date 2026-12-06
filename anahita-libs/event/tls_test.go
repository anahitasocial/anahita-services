package event

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAMQPTLSFromEnv(t *testing.T) {
	cases := []struct {
		mode, env string
		on, fails bool
	}{
		{"", "", false, false},
		{"", "dev", false, false},
		// Anywhere but a developer's machine, on unless turned off.
		{"", "prod", true, false},
		{"on", "dev", true, false},
		{"off", "prod", false, false},
		{"sometimes", "prod", false, true},
	}
	for _, c := range cases {
		t.Setenv(AMQPTLSEnv, c.mode)
		t.Setenv("ENV", c.env)
		t.Setenv(AMQPTLSCAEnv, "")
		settings, err := AMQPTLSFromEnv()
		if (err != nil) != c.fails || settings.Enabled != c.on || settings.CA != DefaultAMQPTLSCA {
			t.Errorf("AMQP_TLS=%q ENV=%q: %+v, %v", c.mode, c.env, settings, err)
		}
	}
}

// authorityFile writes a throwaway authority's certificate.
func authorityFile(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "anahita-grpc-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheBrokerIsCheckedByTheAuthority(t *testing.T) {
	config, err := tlsConfigFor("amqps://anahita:secret@rabbitmq:5671", AMQPTLS{Enabled: true, CA: authorityFile(t)})
	if err != nil || config == nil || config.RootCAs == nil || config.InsecureSkipVerify {
		t.Fatalf("%+v, %v", config, err)
	}
}

func TestTLSOffDialsAsTheAddressSays(t *testing.T) {
	config, err := tlsConfigFor("amqp://anahita:secret@rabbitmq:5672", AMQPTLS{CA: "/nowhere/ca.crt"})
	if err != nil || config != nil {
		t.Errorf("off: %+v, %v", config, err)
	}
}

// With TLS on, an amqp:// address or no authority stops a service: never
// plain text in its place.
func TestWithTLSOnPlainTextIsRefused(t *testing.T) {
	ca := authorityFile(t)
	if _, err := tlsConfigFor("amqp://anahita:secret@rabbitmq:5672", AMQPTLS{Enabled: true, CA: ca}); err == nil {
		t.Error("amqp:// with TLS on")
	}
	if _, err := tlsConfigFor("amqps://anahita:secret@rabbitmq:5671", AMQPTLS{Enabled: true, CA: "/nowhere/ca.crt"}); err == nil {
		t.Error("no authority")
	}
}

type address string

func (a address) GetAmqpAddr() string { return string(a) }

func TestConnectRefusesAWrongSettingAtOnce(t *testing.T) {
	t.Setenv(AMQPTLSEnv, "on")
	t.Setenv(AMQPTLSCAEnv, "")
	start := time.Now()
	if _, err := ConnectToAMQP(address("amqp://anahita:secret@127.0.0.1:1/")); err == nil {
		t.Error("connected with amqp:// and TLS on")
	}
	if time.Since(start) > time.Second {
		t.Error("a wrong setting was waited out, not refused at once")
	}
}
