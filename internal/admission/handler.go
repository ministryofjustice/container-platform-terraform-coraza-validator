package admission

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	admissionv1 "k8s.io/api/admission/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/ministryofjustice/container-platform-coraza-validator/internal/policy"
	"github.com/ministryofjustice/container-platform-coraza-validator/internal/validator"
)

const admissionTimeout = 4 * time.Second

// Handler processes Kubernetes validating admission requests.
//
// WAF compilation is delegated through the validator interface.
type Handler struct {
	Validator validator.WAFValidator
}

func (h *Handler) ServeHTTP(
	w http.ResponseWriter,
	r *http.Request,
) {
	start := time.Now()

	// Apply a single deadline to the complete admission request,
	// including policies containing multiple Coraza modules.
	ctx, cancel := context.WithTimeout(
		r.Context(),
		admissionTimeout,
	)
	defer cancel()

	if r.Method != http.MethodPost {
		http.Error(
			w,
			"method not allowed",
			http.StatusMethodNotAllowed,
		)
		return
	}

	// Bound the size of the AdmissionReview.
	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		2*1024*1024,
	)

	var review admissionv1.AdmissionReview

	if err := json.NewDecoder(r.Body).Decode(
		&review,
	); err != nil {
		http.Error(
			w,
			"invalid AdmissionReview",
			http.StatusBadRequest,
		)
		return
	}

	if review.Request == nil {
		http.Error(
			w,
			"missing admission request",
			http.StatusBadRequest,
		)
		return
	}

	req := review.Request

	// Log request identity without logging the full policy.
	log.Printf(
		"Admission request: operation=%s namespace=%s name=%s uid=%s dryRun=%t",
		req.Operation,
		req.Namespace,
		req.Name,
		req.UID,
		req.DryRun != nil && *req.DryRun,
	)

	// Preserve the original admission request UID.
	response := &admissionv1.AdmissionResponse{
		UID:     req.UID,
		Allowed: true,
	}

	var err error

	// Verify the expected Kubernetes resource and operation.
	if req.Resource.Group != "gateway.envoyproxy.io" ||
		req.Resource.Version != "v1alpha1" ||
		req.Resource.Resource != "envoyextensionpolicies" ||
		req.SubResource != "" {

		err = fmt.Errorf("unexpected admission resource")

	} else if req.Operation != admissionv1.Create &&
		req.Operation != admissionv1.Update {

		err = fmt.Errorf("unexpected admission operation")

	} else {
		err = h.validate(ctx, req.Object.Raw)
	}

	// Never return a successful decision after the overall
	// admission processing deadline has expired.
	if ctx.Err() != nil {
		err = validator.ErrValidationTimeout
	}

	// Infrastructure failures are handled according to
	// Kubernetes' configured webhook failurePolicy.
	switch {
	case errors.Is(err, validator.ErrValidatorBusy):
		log.Printf(
			"Admission unavailable: uid=%s reason=validator_busy",
			req.UID,
		)

		http.Error(
			w,
			"Coraza validator temporarily busy",
			http.StatusServiceUnavailable,
		)
		return

	case errors.Is(err, validator.ErrValidationTimeout),
		errors.Is(err, context.DeadlineExceeded),
		errors.Is(err, context.Canceled):

		log.Printf(
			"Admission unavailable: uid=%s reason=validation_timeout",
			req.UID,
		)

		http.Error(
			w,
			"Coraza validation deadline exceeded",
			http.StatusGatewayTimeout,
		)
		return

	case errors.Is(err, validator.ErrValidatorUnavailable):
		log.Printf(
			"Admission unavailable: uid=%s reason=worker_unavailable",
			req.UID,
		)

		http.Error(
			w,
			"Coraza validation worker unavailable",
			http.StatusServiceUnavailable,
		)
		return
	}

	// Invalid configuration is an explicit admission denial.
	if err != nil {
		response.Allowed = false
		response.Result = &metav1.Status{
			Reason:  metav1.StatusReasonInvalid,
			Message: err.Error(),
			Code:    http.StatusUnprocessableEntity,
		}
	}

	log.Printf(
		"Admission decision: operation=%s namespace=%s name=%s uid=%s allowed=%t duration=%s",
		req.Operation,
		req.Namespace,
		req.Name,
		req.UID,
		response.Allowed,
		time.Since(start),
	)

	result := admissionv1.AdmissionReview{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "admission.k8s.io/v1",
			Kind:       "AdmissionReview",
		},
		Response: response,
	}

	w.Header().Set(
		"Content-Type",
		"application/json",
	)

	if err := json.NewEncoder(w).Encode(result); err != nil {
		log.Printf(
			"Failed to encode admission response: %v",
			err,
		)
	}
}

// validate extracts every Coraza configuration from the policy.
//
// All configurations share the same admission context and deadline.
func (h *Handler) validate(
	ctx context.Context,
	data []byte,
) error {
	configs, err := policy.ExtractCorazaConfigs(data)

	if err != nil {
		log.Printf("Policy extraction failed: %v", err)
		return err
	}

	log.Printf(
		"Found %d Coraza WAF configuration(s)",
		len(configs),
	)

	for i, config := range configs {
		if err := ctx.Err(); err != nil {
			return validator.ErrValidationTimeout
		}

		log.Printf(
			"Validating Coraza WAF configuration %d",
			i+1,
		)

		// The RemoteValidator forwards configuration to
		// the isolated worker container.
		if err := h.Validator.Validate(
			ctx,
			config,
		); err != nil {
			log.Printf(
				"Coraza WAF configuration %d validation failed",
				i+1,
			)

			// Preserve the underlying error classification.
			return fmt.Errorf(
				"Coraza WAF validation failed: %w",
				err,
			)
		}

		log.Printf(
			"Coraza WAF configuration %d accepted",
			i+1,
		)
	}

	return nil
}
