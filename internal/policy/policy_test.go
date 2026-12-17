package policy

import "testing"

func TestExtractCorazaConfigs(t *testing.T) {
	// Regression test for the singular dynamicModule field.
	data := []byte(`{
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

	configs, err := ExtractCorazaConfigs(data)
	if err != nil {
		t.Fatal(err)
	}

	if len(configs) != 1 {
		t.Fatalf(
			"expected 1 Coraza configuration, got %d",
			len(configs),
		)
	}
}
