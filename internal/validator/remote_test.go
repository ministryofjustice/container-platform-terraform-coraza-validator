package validator

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRemoteValidator(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		wantErr error
	}{
		{
			name:   "valid configuration",
			status: http.StatusOK,
		},
		{
			name:    "invalid configuration",
			status:  http.StatusUnprocessableEntity,
			wantErr: ErrInvalidConfiguration,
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
						w.WriteHeader(tc.status)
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
