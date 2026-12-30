//go:build !unit && !integration

package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

// The files that a certificate manager writes.
const (
	certName = "tls.crt"
	keyName  = "tls.key"
)

// keyPair is a certificate of the API and its key, as the files have them.
type keyPair struct {
	certificate, key []byte
}

// newKeyPair makes a certificate with the given serial number.
func newKeyPair(t *testing.T, serial int64) keyPair {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}

	template := new(x509.Certificate)
	template.SerialNumber = big.NewInt(serial)
	template.NotAfter = time.Now().Add(time.Hour)

	certificate, err := x509.CreateCertificate(
		rand.Reader, template, template, key.Public(), key,
	)
	if err != nil {
		t.Fatalf("CreateCertificate: %v", err)
	}

	secret, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("MarshalPKCS8PrivateKey: %v", err)
	}

	return keyPair{
		certificate: pemOf("CERTIFICATE", certificate),
		key:         pemOf("PRIVATE KEY", secret),
	}
}

func pemOf(kind string, data []byte) []byte {
	return pem.EncodeToMemory(
		&pem.Block{Type: kind, Headers: nil, Bytes: data},
	)
}

// write replaces a file.
func write(t *testing.T, file string, content []byte) {
	t.Helper()

	const ownerOnly = 0o600

	err := os.WriteFile(file, content, ownerOnly)
	if err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

// A renewed certificate serves the next handshake. While only one of the two
// files is new, the old certificate goes on.
func TestCertificateFiles_renewal(t *testing.T) {
	t.Parallel()

	const (
		oldSerial int64 = 1
		newSerial int64 = 2
	)

	certFile := filepath.Join(t.TempDir(), certName)
	keyFile := filepath.Join(t.TempDir(), keyName)
	before, after := newKeyPair(t, oldSerial), newKeyPair(t, newSerial)

	write(t, certFile, before.certificate)
	write(t, keyFile, before.key)

	files, err := newCertificateFiles(certFile, keyFile, quiet())
	if err != nil {
		t.Fatalf("newCertificateFiles: %v", err)
	}

	config := files.config()
	wantSerial(t, "at the start", config, oldSerial)
	write(t, certFile, after.certificate)
	wantSerial(t, "with one new file", config, oldSerial)
	write(t, keyFile, after.key)
	wantSerial(t, "with both files", config, newSerial)

	err = os.Remove(certFile)
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}

	wantSerial(t, "without the file", config, newSerial)
}

// Many handshakes can come at once while the files change.
func TestCertificateFiles_race(t *testing.T) {
	t.Parallel()

	const (
		oldSerial  int64 = 1
		newSerial  int64 = 2
		handshakes       = 16
	)

	certFile := filepath.Join(t.TempDir(), certName)
	keyFile := filepath.Join(t.TempDir(), keyName)
	before, after := newKeyPair(t, oldSerial), newKeyPair(t, newSerial)

	write(t, certFile, before.certificate)
	write(t, keyFile, before.key)

	files, err := newCertificateFiles(certFile, keyFile, quiet())
	if err != nil {
		t.Fatalf("newCertificateFiles: %v", err)
	}

	config := files.config()

	write(t, certFile, after.certificate)
	write(t, keyFile, after.key)

	var all sync.WaitGroup

	begin := make(chan struct{})

	for range handshakes {
		all.Go(func() {
			<-begin
			wantSerial(t, "at once", config, newSerial)
		})
	}

	close(begin)
	all.Wait()
}

// wantSerial checks the serial number of the certificate of a handshake.
func wantSerial(t *testing.T, when string, config *tls.Config, want int64) {
	t.Helper()

	got, err := config.GetCertificate(new(tls.ClientHelloInfo))
	if err != nil {
		t.Errorf("%s: GetCertificate: %v", when, err)

		return
	}

	if serial := got.Leaf.SerialNumber.Int64(); serial != want {
		t.Errorf("%s: serial number %d, want %d", when, serial, want)
	}
}

// handshake connects the health check, with certFile, to an API that serves
// with pair.
func handshake(t *testing.T, certFile string, pair keyPair) error {
	t.Helper()

	security, err := localSecurity(certFile)
	if err != nil {
		t.Fatalf("localSecurity: %v", err)
	}

	served, err := tls.X509KeyPair(pair.certificate, pair.key)
	if err != nil {
		t.Fatalf("X509KeyPair: %v", err)
	}

	ours, theirs := net.Pipe()

	t.Cleanup(func() { _ = errors.Join(ours.Close(), theirs.Close()) })

	config := new(tls.Config)
	config.MinVersion = tls.VersionTLS12
	config.Certificates = []tls.Certificate{served}
	config.NextProtos = []string{"h2"}

	go func() { _ = tls.Server(theirs, config).HandshakeContext(t.Context()) }()

	_, _, err = security.ClientHandshake(t.Context(), "127.0.0.1", ours)

	return err //nolint:wrapcheck // The test compares the error.
}

// The serial numbers of the certificates.
const (
	ownSerial   = 1
	otherSerial = 2
)

// The health check takes the certificate of its file, whatever names it has,
// and no other one. The key can stand before the certificate in the file.
func TestLocalSecurity(t *testing.T) {
	t.Parallel()

	pair, other := newKeyPair(t, ownSerial), newKeyPair(t, otherSerial)

	for name, test := range map[string]struct {
		served keyPair
		want   error
		file   []byte
	}{
		"certificate": {served: pair, want: nil, file: pair.certificate},
		"key first": {
			served: pair, want: nil,
			file: slices.Concat(pair.key, pair.certificate),
		},
		"other certificate": {
			served: other, want: errOtherCertificate, file: pair.certificate,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			certFile := filepath.Join(t.TempDir(), certName)
			write(t, certFile, test.file)

			err := handshake(t, certFile, test.served)
			if !errors.Is(err, test.want) {
				t.Errorf("handshake: %v, want %v", err, test.want)
			}
		})
	}
}

func TestLocalSecurity_NoCertificate(t *testing.T) {
	t.Parallel()

	certFile := filepath.Join(t.TempDir(), certName)
	write(t, certFile, newKeyPair(t, ownSerial).key)

	_, err := localSecurity(certFile)
	if !errors.Is(err, errNoCertificate) {
		t.Errorf("localSecurity: %v, want %v", err, errNoCertificate)
	}
}
