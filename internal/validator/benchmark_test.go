package validator

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
)

// BenchmarkComposerValidator measures repeated in-process
// validation of an identical configuration.
//
// Composer may reuse a previously constructed WAF if it
// remains available and its dependencies are unchanged.
func BenchmarkComposerValidator(b *testing.B) {
	v := &ComposerValidator{}

	ctx := context.Background()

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
		if err := v.Validate(ctx, config); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkDistinctConfigurations exercises Composer with
// different configurations, reducing cache reuse.
//
// This provides a baseline for the cost of compiling
// policies submitted by different application teams.
func BenchmarkDistinctConfigurations(b *testing.B) {
	v := &ComposerValidator{}

	ctx := context.Background()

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
				fmt.Sprintf(
					"# benchmark iteration %d",
					i,
				),
			},
		})

		if err != nil {
			b.Fatal(err)
		}

		if err := v.Validate(ctx, config); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkLatestCRS measures the compilation cost of
// Composer's latest CRS bundle.
func BenchmarkLatestCRS(b *testing.B) {
	v := &ComposerValidator{}

	ctx := context.Background()

	config := []byte(`{
		"crs_version": "latest",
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
		if err := v.Validate(ctx, config); err != nil {
			b.Fatal(err)
		}
	}
}
