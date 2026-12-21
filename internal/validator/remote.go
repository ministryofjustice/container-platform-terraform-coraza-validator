package validator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// RemoteValidator delegates compilation to the worker
// container running within the same Kubernetes pod.
type RemoteValidator struct {
	URL    string
	Client *http.Client
}

var _ WAFValidator = (*RemoteValidator)(nil)

// validationResponse represents the worker's structured
// configuration-validation error.
type validationResponse struct {
	Error string `json:"error"`
}

// Validate forwards raw Composer configuration to the worker.
func (v *RemoteValidator) Validate(
	ctx context.Context,
	config []byte,
) error {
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

	switch response.StatusCode {
	case http.StatusOK:
		return nil

	case http.StatusUnprocessableEntity:
		// Decode the original compiler diagnostic.
		//
		// Allow additional space for JSON escaping and
		// the truncation marker.
		const maxResponseSize = 64 * 1024

		body, err := io.ReadAll(
			io.LimitReader(
				response.Body,
				maxResponseSize+1,
			),
		)

		if err != nil || len(body) > maxResponseSize {
			return ErrValidatorUnavailable
		}

		var result validationResponse

		if err := json.Unmarshal(body, &result); err != nil {
			// A malformed worker response is an internal
			// protocol failure, not a compiler diagnostic.
			return ErrValidatorUnavailable
		}

		// Preserve the detailed error while retaining
		// ErrInvalidConfiguration for errors.Is().
		return &ConfigurationError{
			Detail: result.Error,
		}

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
