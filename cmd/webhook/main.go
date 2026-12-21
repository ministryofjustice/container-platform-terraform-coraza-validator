package main

import (
	"context"
	"crypto/tls"
	"log"
	"net/http"
	"time"

	"github.com/ministryofjustice/container-platform-coraza-validator/internal/admission"
	"github.com/ministryofjustice/container-platform-coraza-validator/internal/tlsconfig"
	"github.com/ministryofjustice/container-platform-coraza-validator/internal/validator"
)

func main() {
	log.Println("Initialising Coraza admission webhook")

	// Verify the initial serving certificate before
	// starting the HTTPS server.
	certificateLoader, err := tlsconfig.NewCertificateLoader(
		"/certs/tls.crt",
		"/certs/tls.key",
	)

	if err != nil {
		log.Fatal(err)
	}

	// Delegate WAF compilation to the worker container.
	v := &validator.RemoteValidator{
		URL: "http://127.0.0.1:8080",

		Client: &http.Client{
			Timeout: 4 * time.Second,

			Transport: &http.Transport{
				Proxy: nil,
			},

			CheckRedirect: func(
				req *http.Request,
				via []*http.Request,
			) error {
				return http.ErrUseLastResponse
			},
		},
	}

	mux := http.NewServeMux()

	mux.Handle(
		"/validate",
		&admission.Handler{
			Validator: v,
		},
	)

	mux.HandleFunc(
		"/healthz",
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		},
	)

	mux.HandleFunc(
		"/readyz",
		func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(
				r.Context(),
				time.Second,
			)
			defer cancel()

			if !v.Ready(ctx) {
				http.Error(
					w,
					"validation worker not ready",
					http.StatusServiceUnavailable,
				)
				return
			}

			w.WriteHeader(http.StatusOK)
		},
	)

	server := &http.Server{
		Addr:              ":8443",
		Handler:           mux,
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       30 * time.Second,

		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,

			// Reload the current serving certificate
			// during new TLS handshakes.
			GetCertificate: certificateLoader.GetCertificate,
		},
	}

	log.Println(
		"Coraza admission webhook listening on :8443",
	)

	// Certificate loading is handled by GetCertificate.
	log.Fatal(
		server.ListenAndServeTLS("", ""),
	)
}
