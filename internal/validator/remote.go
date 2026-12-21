package validator

import (
	"bytes"
	"context"
	"errors"
	"net/http"
)

// RemoteValidator delegates compilation to the worker
// container running within the same Kubernetes pod.
type RemoteValidator struct {
	URL    string
	Client *http.Client
}

var _ WAFValidator = (*RemoteValidator)(nil)

// Validate forwards raw Composer configuration to the worker.
func (v *RemoteValidator) Validate(
	ctx context.Context,
	config []byte,
) error {
	// Propagate the original admission request context.
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		v.URL+"/validate",
		bytes.NewReader(config),
	)

	if err != nil {
		return ErrValidatorUnavailable
	}

	req.Header.Set(
		"Content-Type",
		"application/json",
	)

	response, err := v.Client.Do(req)
	if err != nil {
		if ctx.Err() != nil ||
			errors.Is(err, context.DeadlineExceeded) {
			return ErrValidationTimeout
		}

		return ErrValidatorUnavailable
	}

	defer response.Body.Close()

	// Translate worker responses into validation results.
	// Do not expose arbitrary worker response contents.
	switch response.StatusCode {
	case http.StatusOK:
		return nil

	case http.StatusUnprocessableEntity:
		return ErrInvalidConfiguration

	case http.StatusServiceUnavailable:
		return ErrValidatorBusy

	case http.StatusGatewayTimeout:
		return ErrValidationTimeout

	default:
		return ErrValidatorUnavailable
	}
}

// Ready confirms that the worker has completed startup
// validation and is responding to requests.
func (v *RemoteValidator) Ready(
	ctx context.Context,
) bool {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		v.URL+"/readyz",
		nil,
	)

	if err != nil {
		return false
	}

	response, err := v.Client.Do(req)
	if err != nil {
		return false
	}

	defer response.Body.Close()

	return response.StatusCode == http.StatusOK
}
