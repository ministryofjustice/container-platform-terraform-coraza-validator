package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/ministryofjustice/container-platform-coraza-validator/internal/validator"
)

const (
	maxConcurrentValidations = 2
	maxConfigSize            = 2 * 1024 * 1024
	compilationTimeout       = 3 * time.Second
	workerAddress            = "127.0.0.1:8080"
)

// Verify both CRS bundles before accepting validation requests.
//
// This checks the worker's configuration dependencies,
// rather than validating every existing application policy.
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

// validationResponse is the internal protocol used to return
// detailed configuration errors to the admission webhook.
type validationResponse struct {
	Error string `json:"error"`
}

func main() {
	// Support Kubernetes exec-based health checks without
	// requiring curl or a shell in the distroless image.
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		runHealthcheck()
		return
	}

	log.Println("Initialising Coraza validation worker")

	processValidator := &validator.ProcessValidator{
		BinaryPath: "/validate",
		Timeout:    compilationTimeout,
	}

	// Apply concurrency control where compilation occurs.
	v := validator.NewLimitedValidator(
		processValidator,
		maxConcurrentValidations,
	)

	// Startup checks have a longer execution deadline
	// than normal admission requests.
	startupValidator := &validator.ProcessValidator{
		BinaryPath: "/validate",
		Timeout:    60 * time.Second,
	}

	for _, version := range []string{"lts", "latest"} {
		config := fmt.Sprintf(
			startupConfigTemplate,
			version,
		)

		if err := startupValidator.Validate(
			context.Background(),
			[]byte(config),
		); err != nil {
			log.Fatalf(
				"Startup validation failed: crs_version=%s error=%v",
				version,
				err,
			)
		}

		log.Printf(
			"Startup validation successful: crs_version=%s",
			version,
		)
	}

	mux := http.NewServeMux()

	mux.HandleFunc(
		"/validate",
		func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(
					w,
					"method not allowed",
					http.StatusMethodNotAllowed,
				)
				return
			}

			r.Body = http.MaxBytesReader(
				w,
				r.Body,
				maxConfigSize,
			)

			config, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(
					w,
					"invalid configuration request",
					http.StatusBadRequest,
				)
				return
			}

			start := time.Now()

			// Propagate cancellation from the webhook's
			// HTTP request to the compilation subprocess.
			err = v.Validate(r.Context(), config)

			log.Printf(
				"Validation completed: duration=%s successful=%t",
				time.Since(start),
				err == nil,
			)

			switch {
			case err == nil:
				w.WriteHeader(http.StatusOK)

			case errors.Is(
				err,
				validator.ErrValidatorBusy,
			):
				http.Error(
					w,
					"validator busy",
					http.StatusServiceUnavailable,
				)

			case errors.Is(
				err,
				validator.ErrValidationTimeout,
			),
				errors.Is(err, context.DeadlineExceeded),
				errors.Is(err, context.Canceled):

				http.Error(
					w,
					"validation deadline exceeded",
					http.StatusGatewayTimeout,
				)

			case errors.Is(
				err,
				validator.ErrInvalidConfiguration,
			):
				// Return the original compiler diagnostic
				// as a structured configuration error.
				//
				// Do not log the raw diagnostic here because
				// it may contain application-specific data.
				w.Header().Set(
					"Content-Type",
					"application/json",
				)

				w.WriteHeader(
					http.StatusUnprocessableEntity,
				)

				response := validationResponse{
					Error: err.Error(),
				}

				if encodeErr := json.NewEncoder(w).Encode(
					response,
				); encodeErr != nil {
					log.Printf(
						"Failed to encode validation response: %v",
						encodeErr,
					)
				}

			default:
				// Unexpected failures must not expose
				// process output or stack traces.
				http.Error(
					w,
					"validation worker unavailable",
					http.StatusInternalServerError,
				)
			}
		},
	)

	// These endpoints are available only after successful
	// startup validation.
	mux.HandleFunc(
		"/healthz",
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		},
	)

	mux.HandleFunc(
		"/readyz",
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		},
	)

	// Bind to localhost because containers in the same
	// Kubernetes pod share a network namespace.
	server := &http.Server{
		Addr:              workerAddress,
		Handler:           mux,
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       4 * time.Second,
		WriteTimeout:      4 * time.Second,
		IdleTimeout:       30 * time.Second,
	}

	log.Printf(
		"Coraza validation worker listening on %s",
		workerAddress,
	)

	log.Fatal(server.ListenAndServe())
}

// runHealthcheck supports exec-based Kubernetes probes
// using the existing worker executable.
func runHealthcheck() {
	client := &http.Client{
		Timeout: time.Second,
		Transport: &http.Transport{
			Proxy: nil,
		},
	}

	response, err := client.Get(
		"http://" + workerAddress + "/healthz",
	)

	if err != nil {
		os.Exit(1)
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		os.Exit(1)
	}
}
