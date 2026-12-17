package validator

import (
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
			name: "valid CRS configuration",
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
			// Regression test for the original POC failure.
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
			name:      "empty directives",
			config:    `{"directives":[]}`,
			wantError: "no Coraza directives supplied",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := v.Validate([]byte(tc.config))

			if tc.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}

			if err == nil {
				t.Fatal("expected validation failure")
			}

			if !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
