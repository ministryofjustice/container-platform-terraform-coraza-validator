package validator

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// createTestExecutable creates a harmless temporary executable
// for testing process exit codes and deadline enforcement.
//
// Bash is not required by the production image.
// These tests use the development environment's POSIX shell.
func createTestExecutable(
	t *testing.T,
	body string,
) string {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX test environment")
	}

	path := filepath.Join(t.TempDir(), "validate")

	if err := os.WriteFile(
		path,
		[]byte("#!/bin/sh\n"+body+"\n"),
		0700,
	); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestProcessValidator(t *testing.T) {
	tests := []struct {
		name    string
		script  string
		wantErr error
	}{
		{
			name:   "valid configuration",
			script: "exit 0",
		},
		{
			name:    "invalid configuration",
			script:  "exit 1",
			wantErr: ErrInvalidConfiguration,
		},
		{
			name:    "unexpected process failure",
			script:  "exit 2",
			wantErr: ErrValidatorUnavailable,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := &ProcessValidator{
				BinaryPath: createTestExecutable(
					t,
					tc.script,
				),
				Timeout: time.Second,
			}

			err := v.Validate(
				context.Background(),
				[]byte(`{}`),
			)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tc.wantErr,
					err,
				)
			}
		})
	}
}

func TestProcessValidatorTimeout(t *testing.T) {
	v := &ProcessValidator{
		// exec replaces the shell with the sleep process,
		// avoiding a separate descendant process.
		BinaryPath: createTestExecutable(
			t,
			"exec sleep 30",
		),
		Timeout: 200 * time.Millisecond,
	}

	start := time.Now()

	err := v.Validate(
		context.Background(),
		[]byte(`{}`),
	)

	if !errors.Is(err, ErrValidationTimeout) {
		t.Fatalf("expected timeout, got %v", err)
	}

	if time.Since(start) > 3*time.Second {
		t.Fatal("validation process did not terminate promptly")
	}
}

func TestProcessValidatorCancellation(t *testing.T) {
	v := &ProcessValidator{
		BinaryPath: createTestExecutable(
			t,
			"exec sleep 30",
		),
		Timeout: 30 * time.Second,
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		200*time.Millisecond,
	)
	defer cancel()

	err := v.Validate(ctx, []byte(`{}`))

	if !errors.Is(err, ErrValidationTimeout) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestProcessValidatorMissingBinary(t *testing.T) {
	v := &ProcessValidator{
		BinaryPath: filepath.Join(
			t.TempDir(),
			"missing-binary",
		),
		Timeout: time.Second,
	}

	err := v.Validate(
		context.Background(),
		[]byte(`{}`),
	)

	if !errors.Is(err, ErrValidatorUnavailable) {
		t.Fatalf("expected unavailable error, got %v", err)
	}
}
