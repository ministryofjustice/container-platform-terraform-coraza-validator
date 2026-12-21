package main

import (
	"context"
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

// Verify both CRS bundles before accepting admission requests.
//
// This checks the worker's configuration dependencies.
// It does not validate every existing application policy.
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
	// Support a lightweight exec-based Kubernetes health probe.
	//
	// The worker binds to localhost, which cannot be reached
	// directly by a normal kubelet HTTP probe.
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		runHealthcheck()
		return
	}

	log.Println("Initialising Coraza validation worker")

	processValidator := &validator.ProcessValidator{
		BinaryPath: "/validate",
		Timeout:    compilationTimeout,
	}

	// Apply concurrency control where compilation actually occurs.
	v := validator.NewLimitedValidator(
		processValidator,
		maxConcurrentValidations,
	)

	// Startup validation receives a longer deadline than
	// normal admission requests.
	startupValidator := &validator.ProcessValidator{
		BinaryPath: "/validate",
		Timeout:    60 * time.Second,
	}

	// Compile each CRS bundle sequentially to reduce
	// startup CPU and memory pressure.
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
			// internal HTTP request to the compiler.
			err = v.Validate(r.Context(), config)

			log.Printf(
				"Validation completed: duration=%s successful=%t",
				time.Since(start),
				err == nil,
			)

			// The internal protocol uses HTTP status codes.
			// Raw compiler output is not returned.
			switch {
			case err == nil:
				w.WriteHeader(http.StatusOK)

			case errors.Is(
				err,
				validator.ErrValidatorBusy,
			):
				w.WriteHeader(
					http.StatusServiceUnavailable,
				)

			case errors.Is(
				err,
				validator.ErrValidationTimeout,
			),
				errors.Is(err, context.DeadlineExceeded),
				errors.Is(err, context.Canceled):

				w.WriteHeader(
					http.StatusGatewayTimeout,
				)

			case errors.Is(
				err,
				validator.ErrInvalidConfiguration,
			):
				w.WriteHeader(
					http.StatusUnprocessableEntity,
				)

			default:
				w.WriteHeader(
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

	// Containers in the same pod share a network namespace.
	// Bind to localhost so no additional Kubernetes Service
	// is required for the worker.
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

// runHealthcheck allows Kubernetes to check the worker's
// localhost health endpoint without curl or a shell.
//
// This is particularly useful with a distroless image.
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
