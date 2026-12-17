package main

import (
	"log"
	"net/http"
	"time"

	"github.com/ministryofjustice/container-platform-coraza-validator/internal/admission"
	"github.com/ministryofjustice/container-platform-coraza-validator/internal/validator"
	"go.uber.org/zap"
)

const (
	// Initial concurrency limit per validator pod.
	// Benchmark before enabling production enforcement.
	maxConcurrentValidations = 2
)

// startupConfig verifies that the validator can load its
// required configuration dependencies.
//
// This is a startup dependency check, not global
// configuration compatibility validation.
const startupConfig = `{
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

	// Initialise Composer's existing validation functionality.
	composerValidator := &validator.ComposerValidator{
		Logger: zap.NewNop(),
	}

	// Limit the number of simultaneous WAF compilations.
	v := validator.NewLimitedValidator(
		composerValidator,
		maxConcurrentValidations,
	)

	log.Printf(
		"Maximum concurrent WAF validations per pod: %d",
		maxConcurrentValidations,
	)

	// Verify required Coraza, CRS and CP configuration
	// resources before accepting admission requests.
	log.Println("Running startup WAF configuration validation")

	if err := v.Validate([]byte(startupConfig)); err != nil {
		// Do not accept admission requests if the validator
		// cannot initialise successfully.
		log.Fatalf(
			"Startup WAF configuration validation failed: %v",
			err,
		)
	}

	log.Println(
		"Startup WAF configuration validation successful",
	)

	mux := http.NewServeMux()

	// Inject the concurrency-limited validator.
	mux.Handle(
		"/validate",
		&admission.Handler{
			Validator: v,
		},
	)

	// Liveness confirms that the HTTPS process is responding.
	// Do not perform expensive compilation during probes.
	mux.HandleFunc(
		"/healthz",
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		},
	)

	// The server starts only after successful startup validation.
	// Therefore, reaching /readyz confirms initialisation passed.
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

	// cert-manager provisions the mounted TLS certificate.
	//
	// ListenAndServeTLS loads the certificate at startup.
	// Certificate rotation must be handled separately.
	log.Fatal(
		server.ListenAndServeTLS(
			"/certs/tls.crt",
			"/certs/tls.key",
		),
	)
}
