package tlsconfig

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log"
	"sync"
	"time"
)

// CertificateLoader reloads serving certificates from the
// Kubernetes-mounted TLS Secret.
type CertificateLoader struct {
	certFile string
	keyFile  string

	mu          sync.Mutex
	certificate *tls.Certificate
}

// loadCertificate loads and verifies the certificate's
// current validity period.
func loadCertificate(
	certFile string,
	keyFile string,
) (*tls.Certificate, error) {
	certificate, err := tls.LoadX509KeyPair(
		certFile,
		keyFile,
	)

	if err != nil {
		return nil, err
	}

	// Ensure the parsed leaf certificate is available.
	if certificate.Leaf == nil {
		certificate.Leaf, err = x509.ParseCertificate(
			certificate.Certificate[0],
		)

		if err != nil {
			return nil, err
		}
	}

	if !certificateValid(&certificate) {
		return nil, fmt.Errorf(
			"TLS certificate is outside its validity period",
		)
	}

	return &certificate, nil
}

func certificateValid(
	certificate *tls.Certificate,
) bool {
	if certificate == nil || certificate.Leaf == nil {
		return false
	}

	now := time.Now()

	return !now.Before(certificate.Leaf.NotBefore) &&
		now.Before(certificate.Leaf.NotAfter)
}

// NewCertificateLoader verifies that the initial certificate
// and private key can be loaded successfully.
func NewCertificateLoader(
	certFile string,
	keyFile string,
) (*CertificateLoader, error) {
	certificate, err := loadCertificate(
		certFile,
		keyFile,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"failed to load initial TLS certificate: %w",
			err,
		)
	}

	log.Printf(
		"TLS certificate loaded: serial=%s expires=%s",
		certificate.Leaf.SerialNumber,
		certificate.Leaf.NotAfter,
	)

	return &CertificateLoader{
		certFile:    certFile,
		keyFile:     keyFile,
		certificate: certificate,
	}, nil
}

// GetCertificate is invoked during full TLS handshakes.
//
// Reloading the mounted files allows cert-manager certificate
// renewal without restarting the webhook container.
func (l *CertificateLoader) GetCertificate(
	_ *tls.ClientHelloInfo,
) (*tls.Certificate, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	certificate, err := loadCertificate(
		l.certFile,
		l.keyFile,
	)

	if err == nil {
		// Log certificate changes rather than every handshake.
		if l.certificate == nil ||
			l.certificate.Leaf.SerialNumber.Cmp(
				certificate.Leaf.SerialNumber,
			) != 0 {

			log.Printf(
				"TLS certificate reloaded: serial=%s expires=%s",
				certificate.Leaf.SerialNumber,
				certificate.Leaf.NotAfter,
			)
		}

		l.certificate = certificate

		return l.certificate, nil
	}

	// A Secret update may temporarily expose an inconsistent
	// certificate/key pair. Retain the previous certificate
	// provided it is still valid.
	if certificateValid(l.certificate) {
		return l.certificate, nil
	}

	return nil, fmt.Errorf(
		"unable to load a valid TLS certificate: %w",
		err,
	)
}
