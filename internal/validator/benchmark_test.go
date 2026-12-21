package validator

import (
	"encoding/json"
	"fmt"
	"testing"
)

// BenchmarkComposerValidator measures repeated validation
// of an identical configuration.
func BenchmarkComposerValidator(b *testing.B) {
	v := &ComposerValidator{}

	config := []byte(`{
		"crs_version": "lts",
		"directives": [
			"Include @coraza.conf",
			"SecRuleEngine On",
			"Include @crs-setup.conf",
			"Include @owasp_crs/*.conf"
		]
	}`)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if err := v.Validate(config); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkDistinctConfigurations exercises the WAF loader
// with different configurations, reducing cache reuse.
//
// This is useful for assessing the cost of validating
// policies from different application teams.
func BenchmarkDistinctConfigurations(b *testing.B) {
	v := &ComposerValidator{}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		config, err := json.Marshal(map[string]any{
			"crs_version": "lts",
			"directives": []string{
				"Include @coraza.conf",
				"SecRuleEngine On",
				"Include @crs-setup.conf",
				"Include @owasp_crs/*.conf",

				// Change the configuration without changing
				// its effective WAF behaviour.
				fmt.Sprintf("# benchmark iteration %d", i),
			},
		})

		if err != nil {
			b.Fatal(err)
		}

		if err := v.Validate(config); err != nil {
			b.Fatal(err)
		}
	}
}