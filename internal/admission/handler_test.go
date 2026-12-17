package admission

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	admissionv1 "k8s.io/api/admission/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/ministryofjustice/container-platform-coraza-validator/internal/validator"
)

// fakeValidator allows Kubernetes admission to be tested
// independently of the actual Coraza compiler.
type fakeValidator struct {
	err   error
	calls int
}

func (v *fakeValidator) Validate(_ []byte) error {
	v.calls++
	return v.err
}

func TestAdmissionHandler(t *testing.T) {
	tests := []struct {
		name      string
		operation admissionv1.Operation
		err       error
		status    int
		allowed   bool
	}{
		{
			name:      "valid CREATE",
			operation: admissionv1.Create,
			status:    http.StatusOK,
			allowed:   true,
		},
		{
			name:      "invalid CREATE",
			operation: admissionv1.Create,
			err:       errors.New("invalid WAF configuration"),
			status:    http.StatusOK,
		},
		{
			name:      "valid UPDATE",
			operation: admissionv1.Update,
			status:    http.StatusOK,
			allowed:   true,
		},
		{
			name:      "invalid UPDATE",
			operation: admissionv1.Update,
			err:       errors.New("invalid WAF configuration"),
			status:    http.StatusOK,
		},
		{
			// Saturation must be treated as a webhook failure.
			name:      "validator busy",
			operation: admissionv1.Create,
			err:       validator.ErrValidatorBusy,
			status:    http.StatusServiceUnavailable,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := &fakeValidator{err: tc.err}
			handler := &Handler{Validator: v}

			object := []byte(`{
				"spec": {
					"dynamicModule": [
						{
							"name": "composer",
							"filterName": "coraza-waf",
							"config": {
								"directives": ["SecRuleEngine On"]
							}
						}
					]
				}
			}`)

			review := admissionv1.AdmissionReview{
				TypeMeta: metav1.TypeMeta{
					APIVersion: "admission.k8s.io/v1",
					Kind:       "AdmissionReview",
				},
				Request: &admissionv1.AdmissionRequest{
					UID:       "test-request",
					Operation: tc.operation,
					Namespace: "starter-pack-6",
					Name:      "test-coraza-waf",
					Resource: metav1.GroupVersionResource{
						Group:    "gateway.envoyproxy.io",
						Version:  "v1alpha1",
						Resource: "envoyextensionpolicies",
					},
					Object: runtime.RawExtension{
						Raw: object,
					},
				},
			}

			body, err := json.Marshal(review)
			if err != nil {
				t.Fatal(err)
			}

			req := httptest.NewRequest(
				http.MethodPost,
				"/validate",
				bytes.NewReader(body),
			)

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, req)

			if recorder.Code != tc.status {
				t.Fatalf(
					"expected HTTP %d, got %d",
					tc.status,
					recorder.Code,
				)
			}

			// Ensure the policy was actually validated.
			if v.calls != 1 {
				t.Fatalf("expected 1 call, got %d", v.calls)
			}

			// HTTP 503 is not an AdmissionReview response.
			if tc.status != http.StatusOK {
				return
			}

			var result admissionv1.AdmissionReview

			if err := json.Unmarshal(
				recorder.Body.Bytes(),
				&result,
			); err != nil {
				t.Fatal(err)
			}

			if result.Response == nil {
				t.Fatal("missing admission response")
			}

			if result.Response.UID != review.Request.UID {
				t.Fatal("admission UID was not preserved")
			}

			if result.Response.Allowed != tc.allowed {
				t.Fatalf(
					"expected allowed=%t, got %t",
					tc.allowed,
					result.Response.Allowed,
				)
			}
		})
	}
}
