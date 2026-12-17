package admission

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"

	admissionv1 "k8s.io/api/admission/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/ministryofjustice/container-platform-coraza-validator/internal/policy"
	"github.com/ministryofjustice/container-platform-coraza-validator/internal/validator"
)

// Handler processes Kubernetes validating admission requests.
//
// The injected validator keeps admission independent of
// the underlying Composer validation implementation.
type Handler struct {
	Validator validator.WAFValidator
}

func (h *Handler) ServeHTTP(
	w http.ResponseWriter,
	r *http.Request,
) {
	if r.Method != http.MethodPost {
		http.Error(
			w,
			"method not allowed",
			http.StatusMethodNotAllowed,
		)
		return
	}

	// Bound the request body size to limit memory consumption.
	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		2*1024*1024,
	)

	var review admissionv1.AdmissionReview

	if err := json.NewDecoder(r.Body).Decode(&review); err != nil {
		log.Printf("Failed to decode AdmissionReview: %v", err)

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

	// Record request identity without logging the complete
	// application-specific WAF configuration.
	log.Printf(
		"Admission request: operation=%s namespace=%s name=%s uid=%s dryRun=%t",
		req.Operation,
		req.Namespace,
		req.Name,
		req.UID,
		req.DryRun != nil && *req.DryRun,
	)

	// Kubernetes requires the response UID to match
	// the original admission request.
	response := &admissionv1.AdmissionResponse{
		UID:     req.UID,
		Allowed: true,
	}

	var err error

	// Verify the expected resource and operation.
	if req.Resource.Group != "gateway.envoyproxy.io" ||
		req.Resource.Version != "v1alpha1" ||
		req.Resource.Resource != "envoyextensionpolicies" ||
		req.SubResource != "" {
		err = fmt.Errorf("unexpected admission resource")

	} else if req.Operation != admissionv1.Create &&
		req.Operation != admissionv1.Update {
		err = fmt.Errorf("unexpected admission operation")

	} else {
		err = h.validate(req.Object.Raw)
	}

	// Temporary saturation is an infrastructure failure,
	// not an invalid application configuration.
	//
	// HTTP 503 causes Kubernetes to apply failurePolicy.
	if errors.Is(err, validator.ErrValidatorBusy) {
		log.Printf(
			"Admission unavailable: operation=%s namespace=%s name=%s uid=%s reason=validator_busy",
			req.Operation,
			req.Namespace,
			req.Name,
			req.UID,
		)

		http.Error(
			w,
			"Coraza validator temporarily busy",
			http.StatusServiceUnavailable,
		)
		return
	}

	// Convert invalid configuration into an explicit denial.
	if err != nil {
		response.Allowed = false
		response.Result = &metav1.Status{
			Reason:  metav1.StatusReasonInvalid,
			Message: err.Error(),
			Code:    http.StatusUnprocessableEntity,
		}
	}

	// Record both accepted and rejected admission decisions.
	log.Printf(
		"Admission decision: operation=%s namespace=%s name=%s uid=%s allowed=%t",
		req.Operation,
		req.Namespace,
		req.Name,
		req.UID,
		response.Allowed,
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

// validate extracts and validates every Coraza configuration
// contained within the submitted EnvoyExtensionPolicy.
func (h *Handler) validate(data []byte) error {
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
		log.Printf(
			"Validating Coraza WAF configuration %d",
			i+1,
		)

		// The concurrency-limited validator acquires a slot
		// before invoking Composer's WAF construction.
		if err := h.Validator.Validate(config); err != nil {

			// Do not classify service saturation as an
			// invalid application configuration.
			if errors.Is(err, validator.ErrValidatorBusy) {
				log.Printf(
					"Coraza WAF configuration %d could not be validated: validator busy",
					i+1,
				)
				return err
			}

			log.Printf(
				"Coraza WAF configuration %d rejected",
				i+1,
			)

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
