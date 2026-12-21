package admission

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	admissionv1 "k8s.io/api/admission/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/ministryofjustice/container-platform-coraza-validator/internal/validator"
)

// fakeValidator allows Kubernetes admission behaviour to
// be tested independently of Composer and the worker.
type fakeValidator struct {
	err   error
	calls int
}

func (v *fakeValidator) Validate(
	_ context.Context,
	_ []byte,
) error {
	v.calls++
	return v.err
}

// contextValidator allows tests to control validation
// behaviour using the supplied admission context.
type contextValidator struct {
	validate func(context.Context, []byte) error
}

func (v *contextValidator) Validate(
	ctx context.Context,
	config []byte,
) error {
	return v.validate(ctx, config)
}

// newAdmissionReview constructs an AdmissionReview containing
// the proposed EnvoyExtensionPolicy.
//
// Using a helper avoids duplicating the Kubernetes request
// structure throughout the admission tests.
func newAdmissionReview(
	operation admissionv1.Operation,
	object []byte,
) admissionv1.AdmissionReview {
	return admissionv1.AdmissionReview{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "admission.k8s.io/v1",
			Kind:       "AdmissionReview",
		},
		Request: &admissionv1.AdmissionRequest{
			UID:       "test-request",
			Operation: operation,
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
}

// validPolicy contains a single Coraza dynamic module.
//
// IMPORTANT: Envoy Gateway uses the singular dynamicModule
// field even though its value is an array.
const validPolicy = `{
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
}`

// multipleCorazaPolicy verifies that every Coraza
// configuration is processed within one admission request.
const multipleCorazaPolicy = `{
	"spec": {
		"dynamicModule": [
			{
				"name": "composer",
				"filterName": "coraza-waf",
				"config": {
					"crs_version": "lts",
					"directives": ["SecRuleEngine On"]
				}
			},
			{
				"name": "composer",
				"filterName": "coraza-waf",
				"config": {
					"crs_version": "latest",
					"directives": ["SecRuleEngine On"]
				}
			}
		]
	}
}`

// TestAdmissionHandler verifies valid and invalid policies,
// together with temporary validation infrastructure failures.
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
			err:       validator.ErrInvalidConfiguration,
			status:    http.StatusOK,
			allowed:   false,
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
			err:       validator.ErrInvalidConfiguration,
			status:    http.StatusOK,
			allowed:   false,
		},
		{
			// Worker saturation is an infrastructure failure.
			name:      "validator busy",
			operation: admissionv1.Create,
			err:       validator.ErrValidatorBusy,
			status:    http.StatusServiceUnavailable,
		},
		{
			// Worker communication failures must not be
			// reported as invalid application configuration.
			name:      "worker unavailable",
			operation: admissionv1.Create,
			err:       validator.ErrValidatorUnavailable,
			status:    http.StatusServiceUnavailable,
		},
		{
			name:      "compilation timeout",
			operation: admissionv1.Create,
			err:       validator.ErrValidationTimeout,
			status:    http.StatusGatewayTimeout,
		},
		{
			name:      "context deadline exceeded",
			operation: admissionv1.Create,
			err:       context.DeadlineExceeded,
			status:    http.StatusGatewayTimeout,
		},
		{
			name:      "context cancelled",
			operation: admissionv1.Create,
			err:       context.Canceled,
			status:    http.StatusGatewayTimeout,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := &fakeValidator{
				err: tc.err,
			}

			handler := &Handler{
				Validator: v,
			}

			review := newAdmissionReview(
				tc.operation,
				[]byte(validPolicy),
			)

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

			// Ensure the Coraza configuration was actually
			// passed to the validation implementation.
			if v.calls != 1 {
				t.Fatalf(
					"expected 1 validation call, got %d",
					v.calls,
				)
			}

			// Infrastructure failures return HTTP errors,
			// rather than AdmissionReview responses.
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

			// Kubernetes requires the original request UID.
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

			// Invalid configuration must include a useful
			// admission status rather than an empty denial.
			if !tc.allowed {
				if result.Response.Result == nil {
					t.Fatal("missing denial status")
				}

				if result.Response.Result.Code !=
					http.StatusUnprocessableEntity {
					t.Fatalf(
						"unexpected denial code: %d",
						result.Response.Result.Code,
					)
				}
			}
		})
	}
}

// TestAdmissionHandlerMultipleConfigurations verifies that
// every Coraza configuration within a policy is validated.
func TestAdmissionHandlerMultipleConfigurations(
	t *testing.T,
) {
	v := &fakeValidator{}

	handler := &Handler{
		Validator: v,
	}

	review := newAdmissionReview(
		admissionv1.Create,
		[]byte(multipleCorazaPolicy),
	)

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

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected HTTP 200, got %d",
			recorder.Code,
		)
	}

	if v.calls != 2 {
		t.Fatalf(
			"expected 2 validation calls, got %d",
			v.calls,
		)
	}

	var result admissionv1.AdmissionReview

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Response == nil ||
		!result.Response.Allowed {
		t.Fatal("expected policy to be accepted")
	}
}

// TestAdmissionHandlerSharedDeadline verifies that multiple
// configurations share one admission deadline.
//
// Each configuration must not receive a new four-second
// admission processing budget.
func TestAdmissionHandlerSharedDeadline(t *testing.T) {
	var deadlines []time.Time

	v := &contextValidator{
		validate: func(
			ctx context.Context,
			_ []byte,
		) error {
			deadline, ok := ctx.Deadline()

			if !ok {
				return errors.New(
					"missing admission deadline",
				)
			}

			deadlines = append(
				deadlines,
				deadline,
			)

			return nil
		},
	}

	handler := &Handler{
		Validator: v,
	}

	review := newAdmissionReview(
		admissionv1.Create,
		[]byte(multipleCorazaPolicy),
	)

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

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected HTTP 200, got %d",
			recorder.Code,
		)
	}

	var result admissionv1.AdmissionReview

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Response == nil ||
		!result.Response.Allowed {
		t.Fatal("expected policy to be accepted")
	}

	if len(deadlines) != 2 {
		t.Fatalf(
			"expected 2 deadlines, got %d",
			len(deadlines),
		)
	}

	// Both configurations must inherit the same deadline.
	if !deadlines[0].Equal(deadlines[1]) {
		t.Fatal(
			"configurations received different deadlines",
		)
	}
}

// TestAdmissionHandlerDeadlineExceeded verifies that
// cancellation is propagated to the validation implementation.
func TestAdmissionHandlerDeadlineExceeded(t *testing.T) {
	v := &contextValidator{
		validate: func(
			ctx context.Context,
			_ []byte,
		) error {
			// Simulate a compilation that does not finish
			// before the request deadline.
			<-ctx.Done()

			return ctx.Err()
		},
	}

	handler := &Handler{
		Validator: v,
	}

	review := newAdmissionReview(
		admissionv1.Create,
		[]byte(validPolicy),
	)

	body, err := json.Marshal(review)
	if err != nil {
		t.Fatal(err)
	}

	// Use a shorter parent deadline to keep the test fast.
	// The handler must respect this earlier deadline.
	ctx, cancel := context.WithTimeout(
		context.Background(),
		100*time.Millisecond,
	)
	defer cancel()

	req := httptest.NewRequest(
		http.MethodPost,
		"/validate",
		bytes.NewReader(body),
	).WithContext(ctx)

	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusGatewayTimeout {
		t.Fatalf(
			"expected HTTP 504, got %d",
			recorder.Code,
		)
	}
}

// TestAdmissionHandlerRejectsEntirePolicy verifies that
// one invalid configuration rejects the complete policy,
// even if an earlier configuration was valid.
func TestAdmissionHandlerRejectsEntirePolicy(t *testing.T) {
	calls := 0

	v := &contextValidator{
		validate: func(
			_ context.Context,
			_ []byte,
		) error {
			calls++

			if calls == 2 {
				return validator.ErrInvalidConfiguration
			}

			return nil
		},
	}

	handler := &Handler{
		Validator: v,
	}

	review := newAdmissionReview(
		admissionv1.Create,
		[]byte(multipleCorazaPolicy),
	)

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

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected HTTP 200, got %d",
			recorder.Code,
		)
	}

	if calls != 2 {
		t.Fatalf(
			"expected 2 validation calls, got %d",
			calls,
		)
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

	if result.Response.Allowed {
		t.Fatal(
			"expected entire policy to be rejected",
		)
	}
}

// TestAdmissionHandlerWithoutCoraza verifies that policies
// without a Coraza module are not rejected solely because
// they do not contain WAF configuration.
func TestAdmissionHandlerWithoutCoraza(t *testing.T) {
	v := &fakeValidator{}

	handler := &Handler{
		Validator: v,
	}

	object := []byte(`{
		"spec": {
			"dynamicModule": [
				{
					"name": "composer",
					"filterName": "another-filter",
					"config": {}
				}
			]
		}
	}`)

	review := newAdmissionReview(
		admissionv1.Create,
		object,
	)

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

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected HTTP 200, got %d",
			recorder.Code,
		)
	}

	// No Coraza configuration should have been validated.
	if v.calls != 0 {
		t.Fatalf(
			"expected 0 validation calls, got %d",
			v.calls,
		)
	}

	var result admissionv1.AdmissionReview

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&result,
	); err != nil {
		t.Fatal(err)
	}

	if result.Response == nil ||
		!result.Response.Allowed {
		t.Fatal("expected non-Coraza policy to be accepted")
	}
}

// TestAdmissionHandlerDetailedCompilerError verifies that
// the original compiler diagnostic is returned to Kubernetes.
func TestAdmissionHandlerDetailedCompilerError(t *testing.T) {
	diagnostic := "Coraza WAF configuration failed to load: " +
		"invalid arguments, expected collection TX"

	v := &fakeValidator{
		err: &validator.ConfigurationError{
			Detail: diagnostic,
		},
	}

	handler := &Handler{
		Validator: v,
	}

	review := newAdmissionReview(
		admissionv1.Create,
		[]byte(validPolicy),
	)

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

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected HTTP 200, got %d",
			recorder.Code,
		)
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

	if result.Response.Allowed {
		t.Fatal("expected invalid policy to be rejected")
	}

	if result.Response.Result == nil {
		t.Fatal("missing admission denial status")
	}

	expected := "Coraza WAF validation failed: " + diagnostic

	if result.Response.Result.Message != expected {
		t.Fatalf(
			"expected diagnostic %q, got %q",
			expected,
			result.Response.Result.Message,
		)
	}
}
