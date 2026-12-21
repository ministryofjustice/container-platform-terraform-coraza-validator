package validator

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

// ProcessValidator runs Composer validation in a short-lived
// subprocess instead of the long-running worker process.
type ProcessValidator struct {
	BinaryPath string
	Timeout    time.Duration
}

var _ WAFValidator = (*ProcessValidator)(nil)

// Validate invokes the standalone validation executable.
//
// The child context inherits cancellation and deadlines
// from the original admission request.
func (v *ProcessValidator) Validate(
	ctx context.Context,
	config []byte,
) error {
	ctx, cancel := context.WithTimeout(ctx, v.Timeout)
	defer cancel()

	// Execute the validation binary directly.
	//
	// No shell is involved, and application configuration
	// is passed through stdin rather than command arguments.
	cmd := exec.CommandContext(
		ctx,
		v.BinaryPath,
		"-",
	)

	cmd.Stdin = bytes.NewReader(config)

	// Do not expose raw compiler output from untrusted
	// configurations until safe error handling is established.
	err := cmd.Run()

	// CommandContext terminates the child process when
	// its context is cancelled or its deadline expires.
	if ctx.Err() != nil {
		return ErrValidationTimeout
	}

	if err == nil {
		return nil
	}

	var exitErr *exec.ExitError

	if errors.As(err, &exitErr) {
		switch exitErr.ExitCode() {
		case 1:
			// Composer could not load the configuration.
			return ErrInvalidConfiguration

		default:
			// Unexpected process termination or CLI failure.
			return ErrValidatorUnavailable
		}
	}

	// Failure to start the validation executable.
	return ErrValidatorUnavailable
}
