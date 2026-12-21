package validator

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// ProcessValidator runs Composer validation in a short-lived
// subprocess rather than inside the long-running worker.
type ProcessValidator struct {
	BinaryPath string
	Timeout    time.Duration
}

var _ WAFValidator = (*ProcessValidator)(nil)

// limitedOutput captures compiler output up to a fixed limit.
//
// Additional output is discarded rather than allowing an
// untrusted configuration to consume unlimited memory.
type limitedOutput struct {
	buffer    bytes.Buffer
	limit     int
	truncated bool
}

func (o *limitedOutput) Write(p []byte) (int, error) {
	originalLength := len(p)

	remaining := o.limit - o.buffer.Len()

	if remaining <= 0 {
		if originalLength > 0 {
			o.truncated = true
		}

		return originalLength, nil
	}

	if len(p) > remaining {
		p = p[:remaining]
		o.truncated = true
	}

	_, err := o.buffer.Write(p)

	// Report the original length so that the subprocess
	// can continue writing without encountering a short write.
	return originalLength, err
}

// String returns the captured compiler diagnostic.
func (o *limitedOutput) String() string {
	result := strings.TrimSpace(
		strings.ToValidUTF8(o.buffer.String(), ""),
	)

	if o.truncated {
		result += "\n[compiler output truncated]"
	}

	return result
}

// Validate invokes the existing standalone validation CLI.
//
// The subprocess is terminated when its execution deadline
// expires or the parent admission request is cancelled.
func (v *ProcessValidator) Validate(
	ctx context.Context,
	config []byte,
) error {
	ctx, cancel := context.WithTimeout(ctx, v.Timeout)
	defer cancel()

	// Execute the validation binary directly.
	//
	// No shell is involved. Application configuration is
	// passed through stdin rather than command arguments.
	cmd := exec.CommandContext(
		ctx,
		v.BinaryPath,
		"-",
	)

	cmd.Stdin = bytes.NewReader(config)

	// Capture stderr because the standalone CLI writes
	// configuration-loading errors to stderr.
	//
	// Standard output is not needed by the worker.
	stderr := &limitedOutput{
		limit: MaxDiagnosticSize,
	}

	cmd.Stderr = stderr

	// Bound additional waiting for subprocess I/O cleanup.
	cmd.WaitDelay = 250 * time.Millisecond

	err := cmd.Run()

	// Deadline expiry and cancellation are infrastructure
	// failures, not invalid WAF configuration.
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
			// Exit code 1 is the standalone CLI's normal
			// configuration-validation failure.
			//
			// Preserve the original compiler diagnostic.
			return &ConfigurationError{
				Detail: stderr.String(),
			}

		default:
			// Do not expose stderr from unexpected process
			// failures, panics or abnormal termination.
			return ErrValidatorUnavailable
		}
	}

	// Failure to start the executable or complete its I/O
	// is an infrastructure failure.
	return ErrValidatorUnavailable
}
