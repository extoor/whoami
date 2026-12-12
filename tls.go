package main

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

// certCheckInterval: how often a handshake may look at the certificate files for a renewed certificate.
const certCheckInterval = 10 * time.Second

// certReloader serves the certificate of certFile / keyFile and loads it again when either file changes (a renewed
// certificate is picked up without a restart). A renewal that cannot be loaded keeps the previous certificate.
type certReloader struct {
	certFile, keyFile string

	mu        sync.Mutex
	cert      *tls.Certificate
	certMod   time.Time
	keyMod    time.Time
	lastCheck time.Time
	now       func() time.Time
}

func newCertReloader(certFile, keyFile string) (*certReloader, error) {
	r := &certReloader{certFile: certFile, keyFile: keyFile, now: time.Now}
	if err := r.load(); err != nil {
		return nil, err
	}
	return r, nil
}

func modTime(path string) (time.Time, error) {
	st, err := os.Stat(path)
	if err != nil {
		return time.Time{}, err
	}
	return st.ModTime(), nil
}

// load reads both files; the caller holds mu (or the reloader is not shared yet).
func (r *certReloader) load() error {
	cm, err := modTime(r.certFile)
	if err != nil {
		return fmt.Errorf("TLS certificate: %w", err)
	}
	km, err := modTime(r.keyFile)
	if err != nil {
		return fmt.Errorf("TLS key: %w", err)
	}
	c, err := tls.LoadX509KeyPair(r.certFile, r.keyFile)
	if err != nil {
		return fmt.Errorf("TLS certificate / key: %w", err)
	}
	if c.Leaf != nil && r.now().After(c.Leaf.NotAfter) {
		lg("main").Warn("TLS certificate has expired", "file", r.certFile, "not_after", c.Leaf.NotAfter.UTC())
	}
	r.cert, r.certMod, r.keyMod, r.lastCheck = &c, cm, km, r.now()
	return nil
}

// getCertificate is tls.Config.GetCertificate.
func (r *certReloader) getCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.now().Sub(r.lastCheck) >= certCheckInterval {
		r.lastCheck = r.now()
		cm, err1 := modTime(r.certFile)
		km, err2 := modTime(r.keyFile)
		if err1 == nil && err2 == nil && (!cm.Equal(r.certMod) || !km.Equal(r.keyMod)) {
			old := r.cert
			if err := r.load(); err != nil {
				r.cert = old
				lg("main").Warn("renewed TLS certificate not loaded, keeping the previous one", "err", err)
			} else {
				lg("main").Info("TLS certificate loaded again", "file", r.certFile, "not_after", r.cert.Leaf.NotAfter.UTC())
			}
		}
	}
	return r.cert, nil
}

// tlsConfig: TLS 1.3 only; with clientCAFile a client certificate signed by that CA is required.
func tlsConfig(certFile, keyFile, clientCAFile string) (*tls.Config, error) {
	if certFile == "" || keyFile == "" {
		return nil, errors.New("--tls-cert and --tls-key go together")
	}
	r, err := newCertReloader(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	cfg := &tls.Config{
		MinVersion:     tls.VersionTLS13,
		GetCertificate: r.getCertificate,
		NextProtos:     []string{"h2", "http/1.1"},
	}
	if clientCAFile != "" {
		pem, err := os.ReadFile(clientCAFile)
		if err != nil {
			return nil, fmt.Errorf("TLS client CA: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("TLS client CA: no PEM certificate in %s", clientCAFile)
		}
		cfg.ClientCAs = pool
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
	}
	return cfg, nil
}
