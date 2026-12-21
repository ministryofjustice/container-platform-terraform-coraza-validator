package validator

import "errors"

// Infrastructure errors indicate that validation could not
// be completed, rather than an invalid WAF configuration.
var (
	ErrValidationTimeout = errors.New(
		"WAF validation deadline exceeded",
	)

	ErrValidatorUnavailable = errors.New(
		"WAF validation worker unavailable",
	)

	ErrInvalidConfiguration = errors.New(
		"Coraza WAF configuration failed to load",
	)
)

// MaxDiagnosticSize limits the amount of compiler output
// returned through the worker and Kubernetes admission response.
//
// This bounds memory consumption and response size.
// It does not sanitise potentially sensitive information.
const MaxDiagnosticSize = 8 * 1024

// ConfigurationError preserves the original compiler diagnostic
// while retaining the invalid-configuration error classification.
type ConfigurationError struct {
	Detail string
}

func (e *ConfigurationError) Error() string {
	if e.Detail == "" {
		return ErrInvalidConfiguration.Error()
	}

	return e.Detail
}

// Unwrap allows errors.Is() to identify this error as an
// invalid WAF configuration, even when detailed compiler
// diagnostics are attached.
func (e *ConfigurationError) Unwrap() error {
	return ErrInvalidConfiguration
}
