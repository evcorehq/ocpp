//go:build !unit && !integration

package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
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

	certFile := filepath.Join(t.TempDir(), "tls.crt")
	keyFile := filepath.Join(t.TempDir(), "tls.key")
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

	certFile := filepath.Join(t.TempDir(), "tls.crt")
	keyFile := filepath.Join(t.TempDir(), "tls.key")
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
