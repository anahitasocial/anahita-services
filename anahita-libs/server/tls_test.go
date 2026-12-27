package server

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
)

// authority is a throwaway certificate authority, as cert-manager's
// anahita-grpc-ca is.
type authority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pool *x509.CertPool
}

func newAuthority(t *testing.T) *authority {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &authority{cert: cert, key: key, pool: pool}
}

// issue is a certificate for name, good for both ends of a connection.
func (a *authority) issue(t *testing.T, name string) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: name},
		DNSNames:     []string{name},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, a.cert, &key.PublicKey, a.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// THE RULE THIS GUARDS (anahita-web roadmap row 248): with TLS on, a
// service run over TLS answers its routes only over TLS, and only to a
// caller with a certificate from the installation's authority; its plain
// port answers /ping and nothing else.
func TestAServiceRunOverTLSAnswersOnlyOverTLS(t *testing.T) {
	ca := newAuthority(t)
	other := newAuthority(t)

	e := New(false, "")
	e.GET("/messages/chats", func(c echo.Context) error { return c.String(http.StatusOK, "chats") })

	server := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{ca.issue(t, "localhost")},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    ca.pool,
	}
	secure, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		runOverTLS(ctx, e, server, secure, plain)
		close(stopped)
	}()
	t.Cleanup(func() {
		cancel()
		<-stopped
	})

	get := func(client *http.Client, url string) (int, string, error) {
		resp, err := client.Get(url)
		if err != nil {
			return 0, "", err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body), nil
	}
	client := func(certs ...tls.Certificate) *http.Client {
		return &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{
			RootCAs:      ca.pool,
			ServerName:   "localhost",
			Certificates: certs,
		}}}
	}
	secureURL := "https://" + secure.Addr().String()
	plainURL := "http://" + plain.Addr().String()

	// The gateway, with a certificate from the authority.
	if code, body, err := get(client(ca.issue(t, "gateway")), secureURL+"/messages/chats"); err != nil || code != http.StatusOK || body != "chats" {
		t.Errorf("the gateway was not answered: %d %q %v", code, body, err)
	}
	// No certificate, or one from another authority.
	if _, _, err := get(client(), secureURL+"/messages/chats"); err == nil {
		t.Error("a caller with no certificate was answered")
	}
	if _, _, err := get(client(other.issue(t, "gateway")), secureURL+"/messages/chats"); err == nil {
		t.Error("a caller from another authority was answered")
	}
	// Plain text on the TLS port.
	if code, _, err := get(http.DefaultClient, "http://"+secure.Addr().String()+"/messages/chats"); err == nil && code == http.StatusOK {
		t.Error("plain text was answered on the TLS port")
	}

	// The plain port: /ping, and nothing else.
	if code, body, err := get(http.DefaultClient, plainURL+"/ping"); err != nil || code != http.StatusOK || body != "pong" {
		t.Errorf("ping: %d %q %v", code, body, err)
	}
	if code, _, err := get(http.DefaultClient, plainURL+"/messages/chats"); err != nil || code != http.StatusNotFound {
		t.Errorf("a route on the plain port: %d %v", code, err)
	}
}
