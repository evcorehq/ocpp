package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"

	"github.com/evcorehq/ocpp/apiserver"
)

// certificateFiles gives the API server its certificate. It reads the files at
// each handshake, so a renewed certificate needs no restart, and the health
// check, which trusts the certificate in the file, goes on.
type certificateFiles struct {
	logger  *slog.Logger
	current *tls.Certificate
	// certificate and key are the content that current was made of.
	certificate, key  []byte
	certFile, keyFile string
	mu                sync.Mutex
}

// newCertificateFiles returns the certificate in the two files.
func newCertificateFiles(
	certFile, keyFile string,
	logger *slog.Logger,
) (*certificateFiles, error) {
	files := &certificateFiles{
		logger: logger, current: nil, certificate: nil, key: nil,
		certFile: certFile, keyFile: keyFile, mu: sync.Mutex{},
	}

	return files, files.reload()
}

// config returns the TLS configuration of the API listener.
func (f *certificateFiles) config() *tls.Config {
	config := apiserver.TLSConfig(*f.current)
	// Go asks GetCertificate for a client without a server name only when
	// there is no other certificate.
	config.Certificates = nil
	config.GetCertificate = f.get

	return config
}

// get returns the certificate of a handshake. A renewal writes two files, one
// after the other. Until both match, the old certificate stays in use.
func (f *certificateFiles) get(
	hello *tls.ClientHelloInfo,
) (*tls.Certificate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	err := f.reload()
	if err != nil {
		f.warn(hello.Context(), err)
	}

	return f.current, nil
}

// warn logs that the files are not usable.
func (f *certificateFiles) warn(ctx context.Context, err error) {
	f.logger.WarnContext(
		ctx, "the old API certificate stays in use", slog.Any(errorKey, err),
	)
}

// reload makes the certificate in the files the current one.
func (f *certificateFiles) reload() error {
	certificate, certErr := os.ReadFile(f.certFile)
	key, keyErr := os.ReadFile(f.keyFile)

	err := errors.Join(certErr, keyErr)
	if err != nil {
		return fmt.Errorf(certificateFailed, err)
	}

	if f.current != nil && bytes.Equal(certificate, f.certificate) &&
		bytes.Equal(key, f.key) {
		return nil
	}

	pair, err := tls.X509KeyPair(certificate, key)
	if err != nil {
		return fmt.Errorf(certificateFailed, err)
	}

	f.current, f.certificate, f.key = &pair, certificate, key

	return nil
}

// certificateFailed is the format of the error of a certificate that the core
// cannot use.
const certificateFailed = "api certificate: %w"
