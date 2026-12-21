package validator

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRemoteValidator(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		wantErr    error
		wantDetail string
	}{
		{
			name:   "valid configuration",
			status: http.StatusOK,
		},
		{
			name:   "invalid configuration",
			status: http.StatusUnprocessableEntity,
			body: `{
				"error": "invalid arguments, expected collection TX"
			}`,
			wantErr:    ErrInvalidConfiguration,
			wantDetail: "invalid arguments, expected collection TX",
		},
		{
			name:       "empty compiler diagnostic",
			status:     http.StatusUnprocessableEntity,
			body:       `{"error":""}`,
			wantErr:    ErrInvalidConfiguration,
			wantDetail: ErrInvalidConfiguration.Error(),
		},
		{
			name:    "malformed worker response",
			status:  http.StatusUnprocessableEntity,
			body:    "not valid JSON",
			wantErr: ErrValidatorUnavailable,
		},
		{
			name:    "oversized worker response",
			status:  http.StatusUnprocessableEntity,
			body:    strings.Repeat("x", 70*1024),
			wantErr: ErrValidatorUnavailable,
		},
		{
			name:    "worker busy",
			status:  http.StatusServiceUnavailable,
			wantErr: ErrValidatorBusy,
		},
		{
			name:    "compilation timeout",
			status:  http.StatusGatewayTimeout,
			wantErr: ErrValidationTimeout,
		},
		{
			name:    "worker failure",
			status:  http.StatusInternalServerError,
			body:    "internal process information",
			wantErr: ErrValidatorUnavailable,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(
				http.HandlerFunc(
					func(
						w http.ResponseWriter,
						r *http.Request,
					) {
						w.Header().Set(
							"Content-Type",
							"application/json",
						)

						w.WriteHeader(tc.status)

						_, _ = w.Write(
							[]byte(tc.body),
						)
					},
				),
			)
			defer server.Close()

			v := &RemoteValidator{
				URL: server.URL,
				Client: &http.Client{
					Timeout: time.Second,
				},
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

			// Verify that the original compiler diagnostic
			// survives communication with the worker.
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

			if errors.Is(err, ErrValidatorUnavailable) {
				if strings.Contains(
					err.Error(),
					"internal process information",
				) {
					t.Fatal("internal worker output exposed")
				}
			}
		})
	}
}

func TestRemoteValidatorCancellation(t *testing.T) {
	server := httptest.NewServer(
		http.HandlerFunc(
			func(
				w http.ResponseWriter,
				r *http.Request,
			) {
				select {
				case <-r.Context().Done():
				case <-time.After(time.Second):
				}
			},
		),
	)
	defer server.Close()

	v := &RemoteValidator{
		URL: server.URL,
		Client: &http.Client{
			Timeout: 2 * time.Second,
		},
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		100*time.Millisecond,
	)
	defer cancel()

	err := v.Validate(ctx, []byte(`{}`))

	if !errors.Is(err, ErrValidationTimeout) {
		t.Fatalf("expected timeout, got %v", err)
	}
}
