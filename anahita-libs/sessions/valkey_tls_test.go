package sessions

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

func TestValkeyTLSDefault(t *testing.T) {
	cases := []struct {
		value, env string
		on, fails  bool
	}{
		{"", "", false, false},
		{"", "dev", false, false},
		// Anywhere but a developer's machine, on unless turned off.
		{"", "prod", true, false},
		{"on", "dev", true, false},
		{"true", "dev", true, false},
		{"off", "prod", false, false},
		{"FALSE", "prod", false, false},
		{"yes", "prod", false, true},
	}
	for _, c := range cases {
		t.Setenv(ValkeyTLSEnv, c.value)
		t.Setenv("ENV", c.env)
		on, err := valkeyTLSFromEnv()
		if on != c.on || (err != nil) != c.fails {
			t.Errorf("VALKEY_TLS=%q ENV=%q: on %v, %v", c.value, c.env, on, err)
		}
	}
}

// authority makes a throwaway authority, writes its certificate, and returns
// the path and a server certificate it signed for "valkey".
func authority(t *testing.T) (string, *x509.Certificate) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "anahita-grpc-ca"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	caCert, _ := x509.ParseCertificate(caDER)
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(2), DNSNames: []string{"valkey"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, caCert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leafCert, _ := x509.ParseCertificate(leafDER)
	path := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, leafCert
}

func TestTheValkeyComponentIsCheckedByTheAuthority(t *testing.T) {
	path, server := authority(t)
	t.Setenv(ValkeyTLSEnv, "")
	t.Setenv("ENV", "prod")
	t.Setenv(ValkeyTLSCAEnv, path)
	options, err := valkeyOptions(fakeValkeyConnection{addr: "valkey:6379"})
	if err != nil {
		t.Fatal(err)
	}
	if options.TLSConfig == nil || options.TLSConfig.ServerName != "valkey" {
		t.Fatalf("TLS: %+v", options.TLSConfig)
	}
	if _, err := server.Verify(x509.VerifyOptions{DNSName: "valkey", Roots: options.TLSConfig.RootCAs}); err != nil {
		t.Errorf("the component's certificate is not trusted: %v", err)
	}
}

// A named authority that cannot be read stops the service: never a
// connection checked against less than was asked for.
func TestANamedAuthorityMustBeThere(t *testing.T) {
	t.Setenv(ValkeyTLSEnv, "on")
	t.Setenv(ValkeyTLSCAEnv, "/nowhere/ca.crt")
	if _, err := valkeyOptions(fakeValkeyConnection{addr: "valkey:6379"}); err == nil {
		t.Error("connected with a named authority missing")
	}
}

// Without the installation's authority mounted, as with ElastiCache outside
// Kubernetes, the public authorities are enough.
func TestThePublicAuthoritiesAlone(t *testing.T) {
	t.Setenv(ValkeyTLSEnv, "true")
	t.Setenv(ValkeyTLSCAEnv, "")
	if _, err := os.Stat(DefaultValkeyTLSCA); err == nil {
		t.Skip("this machine has the installation's authority mounted")
	}
	options, err := valkeyOptions(fakeValkeyConnection{addr: "cache.example.com:6379"})
	if err != nil || options.TLSConfig == nil || options.TLSConfig.RootCAs == nil {
		t.Errorf("%+v, %v", options, err)
	}
}
