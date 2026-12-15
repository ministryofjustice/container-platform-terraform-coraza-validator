package main

import (
	"log"
	"net/http"
	"time"

	"github.com/ministryofjustice/container-platform-coraza-validator/internal/admission"
	"github.com/ministryofjustice/container-platform-coraza-validator/internal/validator"
	"go.uber.org/zap"
)

func main() {
	// Use the same validator implementation as the standalone CLI.
	v := &validator.ComposerValidator{
		Logger: zap.NewNop(),
	}

	mux := http.NewServeMux()

	// Kubernetes sends AdmissionReview requests to this endpoint.
	mux.Handle(
		"/validate",
		&admission.Handler{
			Validator: v,
		},
	)

	// Basic process health endpoint.
	//
	// This confirms that the HTTPS server is responding.
	// A separate readiness check will be added during hardening.
	mux.HandleFunc(
		"/healthz",
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		},
	)

	server := &http.Server{
		Addr:              ":8443",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
	}

	log.Println("Coraza admission webhook listening on :8443")

	// Kubernetes admission webhooks require HTTPS.
	// cert-manager provisions the mounted certificate and key.
	//
	// This loads the certificate at startup. Certificate rotation
	// requires additional handling before production use.
	log.Fatal(
		server.ListenAndServeTLS(
			"/certs/tls.crt",
			"/certs/tls.key",
		),
	)
}
