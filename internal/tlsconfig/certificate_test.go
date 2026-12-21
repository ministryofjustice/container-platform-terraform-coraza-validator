package tlsconfig

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// writeCertificate creates a temporary test certificate
// and private key without requiring cert-manager or OpenSSL.
func writeCertificate(
	t *testing.T,
	certFile string,
	keyFile string,
	serial int64,
) {
	t.Helper()

	key, err := ecdsa.GenerateKey(
		elliptic.P256(),
		rand.Reader,
	)

	if err != nil {
		t.Fatal(err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(time.Hour),

		DNSNames: []string{
			"coraza-validator.envoy-gateway-system.svc",
		},

		KeyUsage: x509.KeyUsageDigitalSignature,

		ExtKeyUsage: []x509.ExtKeyUsage{
			x509.ExtKeyUsageServerAuth,
		},
	}

	der, err := x509.CreateCertificate(
		rand.Reader,
		template,
		template,
		&key.PublicKey,
		key,
	)

	if err != nil {
		t.Fatal(err)
	}

	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		certFile,
		pem.EncodeToMemory(&pem.Block{
			Type:  "CERTIFICATE",
			Bytes: der,
		}),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		keyFile,
		pem.EncodeToMemory(&pem.Block{
			Type:  "EC PRIVATE KEY",
			Bytes: keyDER,
		}),
		0600,
	); err != nil {
		t.Fatal(err)
	}
}

func TestCertificateLoaderRotation(t *testing.T) {
	dir := t.TempDir()

	certFile := filepath.Join(dir, "tls.crt")
	keyFile := filepath.Join(dir, "tls.key")

	writeCertificate(t, certFile, keyFile, 1)

	loader, err := NewCertificateLoader(
		certFile,
		keyFile,
	)

	if err != nil {
		t.Fatal(err)
	}

	certificate, err := loader.GetCertificate(nil)
	if err != nil {
		t.Fatal(err)
	}

	if certificate.Leaf.SerialNumber.Int64() != 1 {
		t.Fatal("unexpected initial certificate")
	}

	// Simulate cert-manager replacing the mounted Secret.
	writeCertificate(t, certFile, keyFile, 2)

	certificate, err = loader.GetCertificate(nil)
	if err != nil {
		t.Fatal(err)
	}

	if certificate.Leaf.SerialNumber.Int64() != 2 {
		t.Fatal("renewed certificate was not loaded")
	}

	// Simulate a temporary invalid Secret update.
	if err := os.WriteFile(
		keyFile,
		[]byte("invalid key"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	certificate, err = loader.GetCertificate(nil)
	if err != nil {
		t.Fatal(err)
	}

	// The previous valid certificate must remain available.
	if certificate.Leaf.SerialNumber.Int64() != 2 {
		t.Fatal("previous valid certificate was not retained")
	}
}

func TestCertificateLoaderMissingCertificate(t *testing.T) {
	dir := t.TempDir()

	_, err := NewCertificateLoader(
		filepath.Join(dir, "missing.crt"),
		filepath.Join(dir, "missing.key"),
	)

	if err == nil {
		t.Fatal("expected initial certificate loading failure")
	}
}
