package validator

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// createTestExecutable creates a harmless temporary executable
// for testing subprocess behaviour independently of Composer.
func createTestExecutable(
	t *testing.T,
	body string,
) string {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX test environment")
	}

	path := filepath.Join(
		t.TempDir(),
		"validate",
	)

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
		name       string
		script     string
		wantErr    error
		wantDetail string
	}{
		{
			name:   "valid configuration",
			script: "exit 0",
		},
		{
			name: "invalid configuration",
			script: `
				echo 'invalid arguments, expected collection TX' >&2
				exit 1
			`,
			wantErr:    ErrInvalidConfiguration,
			wantDetail: "invalid arguments, expected collection TX",
		},
		{
			name:       "invalid configuration without diagnostic",
			script:     "exit 1",
			wantErr:    ErrInvalidConfiguration,
			wantDetail: ErrInvalidConfiguration.Error(),
		},
		{
			name: "unexpected process failure",
			script: `
				echo 'internal process information' >&2
				exit 2
			`,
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

			if tc.wantDetail != "" {
				if err == nil ||
					!strings.Contains(
						err.Error(),
						tc.wantDetail,
					) {
					t.Fatalf(
						"expected diagnostic %q, got %v",
						tc.wantDetail,
						err,
					)
				}
			}

			// Infrastructure errors must not expose
			// arbitrary subprocess stderr.
			if errors.Is(err, ErrValidatorUnavailable) {
				if strings.Contains(
					err.Error(),
					"internal process information",
				) {
					t.Fatal("unexpected process output exposed")
				}
			}
		})
	}
}

// Verify that compiler output cannot grow without limit.
func TestLimitedOutput(t *testing.T) {
	output := &limitedOutput{
		limit: 32,
	}

	data := []byte(strings.Repeat("x", 100))

	n, err := output.Write(data)

	if err != nil {
		t.Fatal(err)
	}

	if n != len(data) {
		t.Fatal("unexpected short write")
	}

	if output.buffer.Len() != 32 {
		t.Fatalf(
			"expected 32 captured bytes, got %d",
			output.buffer.Len(),
		)
	}

	if !strings.Contains(
		output.String(),
		"[compiler output truncated]",
	) {
		t.Fatal("missing truncation marker")
	}
}

func TestProcessValidatorTimeout(t *testing.T) {
	v := &ProcessValidator{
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
