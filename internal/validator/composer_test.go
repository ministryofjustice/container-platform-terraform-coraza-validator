package validator

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestComposerValidator(t *testing.T) {
	v := &ComposerValidator{}

	tests := []struct {
		name      string
		config    string
		wantError string
	}{
		{
			name: "valid configuration",
			config: `{
				"directives": [
					"Include @coraza.conf",
					"SecRuleEngine On"
				]
			}`,
		},
		{
			// Composer v0.17.0 defaults to LTS.
			name: "default CRS configuration",
			config: `{
				"directives": [
					"Include @coraza.conf",
					"SecRuleEngine On",
					"Include @crs-setup.conf",
					"Include @owasp_crs/*.conf"
				]
			}`,
		},
		{
			name: "explicit LTS CRS",
			config: `{
				"crs_version": "lts",
				"directives": [
					"Include @coraza.conf",
					"SecRuleEngine On",
					"Include @crs-setup.conf",
					"Include @owasp_crs/*.conf"
				]
			}`,
		},
		{
			name: "explicit latest CRS",
			config: `{
				"crs_version": "latest",
				"directives": [
					"Include @coraza.conf",
					"SecRuleEngine On",
					"Include @crs-setup.conf",
					"Include @owasp_crs/*.conf"
				]
			}`,
		},
		{
			// CRS selection must be validated by Composer,
			// not by a locally maintained list of versions.
			name: "unsupported CRS version",
			config: `{
				"crs_version": "invalid",
				"directives": ["SecRuleEngine On"]
			}`,
			wantError: "unsupported crs_version",
		},
		{
			name: "invalid CRS version type",
			config: `{
				"crs_version": true,
				"directives": ["SecRuleEngine On"]
			}`,
			wantError: "invalid Composer configuration",
		},
		{
			name: "valid full mode",
			config: `{
				"mode": "FULL",
				"directives": ["SecRuleEngine On"]
			}`,
		},
		{
			name: "invalid mode",
			config: `{
				"mode": "INVALID",
				"directives": ["SecRuleEngine On"]
			}`,
			wantError: "invalid WAF mode",
		},
		{
			// New metrics setting introduced in v0.17.0.
			name: "valid rule match metrics",
			config: `{
				"metrics": {
					"authority_label": "route_name",
					"rule_matches": true
				},
				"directives": ["SecRuleEngine On"]
			}`,
		},
		{
			name: "invalid rule match metrics type",
			config: `{
				"metrics": {
					"rule_matches": "true"
				},
				"directives": ["SecRuleEngine On"]
			}`,
			wantError: "invalid metrics",
		},
		{
			name: "unknown metrics field",
			config: `{
				"metrics": {
					"unknown_field": true
				},
				"directives": ["SecRuleEngine On"]
			}`,
			wantError: "invalid metrics",
		},
		{
			name: "invalid authority label",
			config: `{
				"metrics": {
					"authority_label": "invalid"
				},
				"directives": ["SecRuleEngine On"]
			}`,
			wantError: "invalid metrics.authority_label",
		},
		{
			// Dynamic metadata configuration in v0.17.0.
			name: "valid metadata configuration",
			config: `{
				"metadata": {
					"matched_rules": true
				},
				"directives": ["SecRuleEngine On"]
			}`,
		},
		{
			name: "invalid metadata field type",
			config: `{
				"metadata": {
					"matched_rules": "true"
				},
				"directives": ["SecRuleEngine On"]
			}`,
			wantError: "invalid metadata",
		},
		{
			name: "unknown metadata field",
			config: `{
				"metadata": {
					"unknown_field": true
				},
				"directives": ["SecRuleEngine On"]
			}`,
			wantError: "invalid metadata",
		},
		{
			// Regression test for the original configuration
			// failure observed in the shared Envoy Gateway.
			name: "invalid SecAction collection",
			config: `{
				"directives": [
					"Include @coraza.conf",
					"SecRuleEngine On",
					"SecAction \"id:1003,phase:1,pass,setvar:ip.requests=+1,expirevar:ip.requests=60\""
				]
			}`,
			wantError: "expected collection TX",
		},
		{
			name:      "malformed JSON",
			config:    `{"directives":`,
			wantError: "invalid Composer configuration",
		},
		{
			// CP requires an explicit, non-empty directives array.
			name:      "empty directives",
			config:    `{"directives":[]}`,
			wantError: "no Coraza directives supplied",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Supply a context to the updated WAFValidator
			// interface introduced in Step 48.3.
			//
			// These tests verify configuration-loading behaviour
			// and do not require an execution deadline.
			err := v.Validate(
				context.Background(),
				[]byte(tc.config),
			)

			// Valid configurations must compile successfully.
			if tc.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}

			// Invalid configurations must return an error.
			if err == nil {
				t.Fatal("expected validation failure")
			}

			// Verify the intended validation failure rather
			// than accepting an unrelated compiler error.
			if !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf(
					"expected error containing %q, got %v",
					tc.wantError,
					err,
				)
			}
		})
	}
}

// TestComposerValidatorCancelledContext verifies that an
// already cancelled request returns a cancellation error.
//
// Composer does not support interrupting an active WAF
// compilation through context alone. Active compilation
// termination is handled by ProcessValidator.
func TestComposerValidatorCancelledContext(t *testing.T) {
	v := &ComposerValidator{}

	// Create and immediately cancel the validation context.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	config := []byte(`{
		"directives": [
			"Include @coraza.conf",
			"SecRuleEngine On"
		]
	}`)

	err := v.Validate(ctx, config)

	// The adapter should respect cancellation before
	// attempting to construct a Coraza WAF.
	if !errors.Is(err, context.Canceled) {
		t.Fatalf(
			"expected context.Canceled, got %v",
			err,
		)
	}
}
