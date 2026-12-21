package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/ministryofjustice/container-platform-coraza-validator/internal/admission"
	"github.com/ministryofjustice/container-platform-coraza-validator/internal/validator"
)

func main() {
	log.Println("Initialising Coraza admission webhook")

	// Delegate all WAF compilation to the worker container.
	v := &validator.RemoteValidator{
		URL: "http://127.0.0.1:8080",

		Client: &http.Client{
			Timeout: 4 * time.Second,

			Transport: &http.Transport{
				// Do not use environment-configured proxies
				// for local worker communication.
				Proxy: nil,
			},

			// The internal worker protocol does not
			// require HTTP redirects.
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

	// Liveness checks the HTTPS process independently
	// of the validation worker.
	mux.HandleFunc(
		"/healthz",
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		},
	)

	// Readiness depends on successful worker initialisation.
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
	}

	log.Println(
		"Coraza admission webhook listening on :8443",
	)

	// Only the webhook container receives TLS material.
	// Automatic certificate rotation is implemented in certificate.go.
	log.Fatal(
		server.ListenAndServeTLS(
			"/certs/tls.crt",
			"/certs/tls.key",
		),
	)
}
