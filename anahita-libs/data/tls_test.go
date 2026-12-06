package data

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

func TestMySQLTLSFromEnv(t *testing.T) {
	cases := []struct {
		mode, env string
		on        bool
		fails     bool
	}{
		{"", "", false, false},
		{"", "dev", false, false},
		// Anywhere but a developer's machine, on unless turned off.
		{"", "prod", true, false},
		{"on", "dev", true, false},
		{"off", "prod", false, false},
		{"OFF", "prod", false, false},
		{"yes", "prod", false, true},
	}
	for _, c := range cases {
		t.Setenv(MySQLTLSEnv, c.mode)
		t.Setenv("ENV", c.env)
		t.Setenv(MySQLTLSCAEnv, "")
		settings, err := MySQLTLSFromEnv()
		if (err != nil) != c.fails || settings.Enabled != c.on {
			t.Errorf("MYSQL_TLS=%q ENV=%q: on %v, %v", c.mode, c.env, settings.Enabled, err)
		}
		if settings.CA != DefaultMySQLTLSCA {
			t.Errorf("the authority: %q", settings.CA)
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

const testDSN = "anahita:secret@tcp(mysql:3306)/anahita?parseTime=true"

func TestTLSIsAskedOfTheServerByTheAuthority(t *testing.T) {
	cfg, err := connectorConfig(testDSN, MySQLTLS{Enabled: true, CA: authorityFile(t)})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TLS == nil || cfg.TLS.RootCAs == nil || cfg.TLS.InsecureSkipVerify {
		t.Fatalf("TLS: %+v", cfg.TLS)
	}
	if !cfg.ParseTime || cfg.Addr != "mysql:3306" {
		t.Errorf("the rest of the DSN: %+v", cfg)
	}
}

func TestTLSOffIsPlainText(t *testing.T) {
	cfg, err := connectorConfig(testDSN, MySQLTLS{Enabled: false, CA: "/nowhere/ca.crt"})
	if err != nil || cfg.TLS != nil {
		t.Errorf("off: %+v, %v", cfg.TLS, err)
	}
}

// With TLS on and no authority, a service does not start: never plain text
// in its place.
func TestNoAuthorityIsAnError(t *testing.T) {
	if _, err := connectorConfig(testDSN, MySQLTLS{Enabled: true, CA: "/nowhere/ca.crt"}); err == nil {
		t.Error("started with no authority")
	}
	empty := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(empty, []byte("nothing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := connectorConfig(testDSN, MySQLTLS{Enabled: true, CA: empty}); err == nil {
		t.Error("started with an authority holding no certificate")
	}
}

// A DSN that says tls= itself is the operator's choice.
func TestTheDSNsOwnChoiceIsKept(t *testing.T) {
	cfg, err := connectorConfig(testDSN+"&tls=skip-verify", MySQLTLS{Enabled: true, CA: "/nowhere/ca.crt"})
	if err != nil || cfg.TLSConfig != "skip-verify" || cfg.TLS == nil || !cfg.TLS.InsecureSkipVerify {
		t.Errorf("tls=skip-verify: %+v, %v", cfg.TLS, err)
	}
}

func TestOpenRefusesAWrongSetting(t *testing.T) {
	t.Setenv(MySQLTLSEnv, "maybe")
	if _, err := Open(testDSN, Pool{}); err == nil {
		t.Error("opened with MYSQL_TLS=maybe")
	}
	t.Setenv(MySQLTLSEnv, "on")
	t.Setenv(MySQLTLSCAEnv, "/nowhere/ca.crt")
	start := time.Now()
	if _, err := Open(testDSN, Pool{}); err == nil {
		t.Error("opened with no authority")
	}
	if time.Since(start) > time.Second {
		t.Error("a wrong setting was waited out, not refused at once")
	}
}
