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
