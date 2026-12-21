package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/ministryofjustice/container-platform-coraza-validator/internal/admission"
	"github.com/ministryofjustice/container-platform-coraza-validator/internal/validator"
	"go.uber.org/zap"
)

const (
	// Initial concurrency limit per validator pod.
	maxConcurrentValidations = 2
)

// startupConfigTemplate verifies that the validator can load
// both CRS bundles provided by Composer v0.17.0.
//
// This is a startup dependency check, not a compatibility
// check against all existing application-specific WAF policies.
const startupConfigTemplate = `{
	"crs_version": "%s",
	"directives": [
		"Include @coraza.conf",
		"SecRuleEngine On",
		"Include @crs-setup.conf",
		"Include @owasp_crs/*.conf",
		"Include /etc/coraza/cp/coraza-cp.conf"
	]
}`

func main() {
	log.Println("Initialising Coraza admission validator")

	composerValidator := &validator.ComposerValidator{
		Logger: zap.NewNop(),
	}

	// Limit simultaneous WAF compilations.
	v := validator.NewLimitedValidator(
		composerValidator,
		maxConcurrentValidations,
	)

	log.Printf(
		"Maximum concurrent WAF validations per pod: %d",
		maxConcurrentValidations,
	)

	// Validate both supported CRS bundles before accepting
	// admission requests.
	//
	// Compile sequentially to avoid unnecessary startup
	// CPU and memory pressure.
	for _, version := range []string{"lts", "latest"} {
		log.Printf(
			"Running startup WAF configuration validation: crs_version=%s",
			version,
		)

		config := fmt.Sprintf(
			startupConfigTemplate,
			version,
		)

		if err := v.Validate([]byte(config)); err != nil {
			log.Fatalf(
				"Startup WAF configuration validation failed: crs_version=%s error=%v",
				version,
				err,
			)
		}

		log.Printf(
			"Startup WAF configuration validation successful: crs_version=%s",
			version,
		)
	}

	mux := http.NewServeMux()

	// Kubernetes admission requests use the concurrency-limited
	// validator rather than the underlying compiler directly.
	mux.Handle(
		"/validate",
		&admission.Handler{
			Validator: v,
		},
	)

	// Liveness confirms that the HTTPS process is responding.
	mux.HandleFunc(
		"/healthz",
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		},
	)

	// The server only starts after both CRS bundles have
	// successfully passed their startup dependency checks.
	mux.HandleFunc(
		"/readyz",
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

	log.Println("Coraza admission validator initialised successfully")
	log.Println("Coraza admission webhook listening on :8443")

	// Certificate reloading will be implemented separately
	// during Step 50.
	log.Fatal(
		server.ListenAndServeTLS(
			"/certs/tls.crt",
			"/certs/tls.key",
		),
	)
}