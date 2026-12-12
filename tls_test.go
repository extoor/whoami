package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  []byte
}

func newTestCA(t *testing.T, cn string) testCA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: cn},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	return testCA{cert: cert, key: key, pem: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})}
}

// issue returns certificate and key PEM signed by ca, for a server (127.0.0.1) or a client.
func (ca testCA) issue(t *testing.T, serial int64, client bool) (certPEM, keyPEM []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "whoami.service"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature,
	}
	if client {
		tpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
	} else {
		tpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		tpl.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	kder, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder})
}

func writeFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// tlsServer starts the whoami handler behind cfg the way run() does (ServeTLS, certificates from GetCertificate)
// and returns its URL.
func tlsServer(t *testing.T, cfg *tls.Config) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: testHandler(Options{}), TLSConfig: cfg, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.ServeTLS(ln, "", "") }()
	t.Cleanup(func() { _ = srv.Close() })
	return "https://" + ln.Addr().String()
}

func client(ca testCA, cert *tls.Certificate, maxVersion uint16) *http.Client {
	pool := x509.NewCertPool()
	pool.AddCert(ca.cert)
	cfg := &tls.Config{RootCAs: pool, MaxVersion: maxVersion}
	if cert != nil {
		cfg.Certificates = []tls.Certificate{*cert}
	}
	return &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: cfg}}
}

func get(c *http.Client, url string) (int, error) {
	resp, err := c.Get(url + "/healthz")
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

func TestMutualTLS(t *testing.T) {
	dir := t.TempDir()
	ca := newTestCA(t, "test CA")
	other := newTestCA(t, "other CA")
	sc, sk := ca.issue(t, 2, false)
	cc, ck := ca.issue(t, 3, true)
	oc, ok := other.issue(t, 4, true)
	cfg, err := tlsConfig(writeFile(t, dir, "s.pem", sc), writeFile(t, dir, "s-key.pem", sk), writeFile(t, dir, "ca.pem", ca.pem))
	if err != nil {
		t.Fatal(err)
	}
	url := tlsServer(t, cfg)

	good, _ := tls.X509KeyPair(cc, ck)
	if code, err := get(client(ca, &good, 0), url); err != nil || code != 200 {
		t.Fatalf("with a client certificate of the CA: %d %v", code, err)
	}
	if _, err := get(client(ca, nil, 0), url); err == nil {
		t.Fatal("without a client certificate: want a handshake error")
	}
	foreign, _ := tls.X509KeyPair(oc, ok)
	if _, err := get(client(ca, &foreign, 0), url); err == nil {
		t.Fatal("with a client certificate of another CA: want a handshake error")
	}
	if _, err := get(client(ca, &good, tls.VersionTLS12), url); err == nil {
		t.Fatal("TLS 1.2 client: want a handshake error (TLS 1.3 only)")
	}
}

func TestTLSWithoutClientCA(t *testing.T) {
	dir := t.TempDir()
	ca := newTestCA(t, "test CA")
	sc, sk := ca.issue(t, 2, false)
	cfg, err := tlsConfig(writeFile(t, dir, "s.pem", sc), writeFile(t, dir, "s-key.pem", sk), "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ClientAuth != tls.NoClientCert {
		t.Fatalf("ClientAuth = %v, want none", cfg.ClientAuth)
	}
	if code, err := get(client(ca, nil, 0), tlsServer(t, cfg)); err != nil || code != 200 {
		t.Fatalf("plain TLS: %d %v", code, err)
	}
}

func TestCertReload(t *testing.T) {
	dir := t.TempDir()
	ca := newTestCA(t, "test CA")
	c1, k1 := ca.issue(t, 10, false)
	certFile, keyFile := writeFile(t, dir, "s.pem", c1), writeFile(t, dir, "s-key.pem", k1)
	r, err := newCertReloader(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	r.now = func() time.Time { return now }
	serial := func() int64 {
		c, err := r.getCertificate(nil)
		if err != nil {
			t.Fatal(err)
		}
		leaf, _ := x509.ParseCertificate(c.Certificate[0])
		return leaf.SerialNumber.Int64()
	}
	if s := serial(); s != 10 {
		t.Fatalf("serial %d, want 10", s)
	}

	c2, k2 := ca.issue(t, 11, false)
	writeFile(t, dir, "s.pem", c2)
	writeFile(t, dir, "s-key.pem", k2)
	later := now.Add(time.Minute)
	for _, f := range []string{certFile, keyFile} {
		if err := os.Chtimes(f, later, later); err != nil {
			t.Fatal(err)
		}
	}
	if s := serial(); s != 10 {
		t.Fatalf("before the check interval: serial %d, want still 10", s)
	}
	now = now.Add(certCheckInterval)
	if s := serial(); s != 11 {
		t.Fatalf("after renewal: serial %d, want 11", s)
	}

	// a broken renewal keeps the last good certificate
	writeFile(t, dir, "s-key.pem", []byte("not a key"))
	later = later.Add(time.Minute)
	if err := os.Chtimes(keyFile, later, later); err != nil {
		t.Fatal(err)
	}
	now = now.Add(certCheckInterval)
	if s := serial(); s != 11 {
		t.Fatalf("after a broken renewal: serial %d, want 11", s)
	}
}

func TestTLSConfigErrors(t *testing.T) {
	dir := t.TempDir()
	ca := newTestCA(t, "test CA")
	sc, sk := ca.issue(t, 2, false)
	cert, key := writeFile(t, dir, "s.pem", sc), writeFile(t, dir, "s-key.pem", sk)
	cases := []struct{ name, cert, key, ca, want string }{
		{"key without cert", "", key, "", "go together"},
		{"cert without key", cert, "", "", "go together"},
		{"missing cert", filepath.Join(dir, "none.pem"), key, "", "TLS certificate"},
		{"key of another cert", cert, writeFile(t, dir, "ca.pem", ca.pem), "", "TLS certificate / key"},
		{"CA file without PEM", cert, key, writeFile(t, dir, "junk.pem", []byte("junk")), "no PEM certificate"},
		{"missing CA file", cert, key, filepath.Join(dir, "none-ca.pem"), "TLS client CA"},
	}
	for _, c := range cases {
		_, err := tlsConfig(c.cert, c.key, c.ca)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}

func TestHealthOnly(t *testing.T) {
	h := healthOnly()
	cases := []struct {
		method, path string
		code         int
	}{
		{http.MethodGet, "/healthz", 200},
		{http.MethodHead, "/healthz", 200},
		{http.MethodPost, "/healthz", 405},
		{http.MethodGet, "/", 404},
		{http.MethodGet, "/?format=json", 404},
	}
	for _, c := range cases {
		w := do(t, h, httptest.NewRequest(c.method, c.path, nil))
		if w.Code != c.code {
			t.Errorf("%s %s: %d, want %d", c.method, c.path, w.Code, c.code)
		}
	}
	if w := do(t, h, httptest.NewRequest(http.MethodGet, "/healthz", nil)); w.Body.String() != "ok\n" ||
		w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("body %q, Cache-Control %q", w.Body.String(), w.Header().Get("Cache-Control"))
	}
}
