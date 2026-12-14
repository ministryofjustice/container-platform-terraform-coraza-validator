package policy

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// EnvoyExtensionPolicy contains only the fields required by
// the Coraza admission webhook.
//
// Kubernetes validates the complete resource against the CRD.
// Our responsibility is to extract the Composer configuration.
type EnvoyExtensionPolicy struct {
	Spec struct {
		// The installed Envoy Gateway CRD uses the singular
		// field "dynamicModule", despite it being an array.
		//
		// Using "dynamicModules" would silently skip validation
		// because Go ignores unknown JSON fields by default.
		DynamicModule []struct {
			Name       string          `json:"name"`
			FilterName string          `json:"filterName"`
			Config     json.RawMessage `json:"config"`
		} `json:"dynamicModule"`
	} `json:"spec"`
}

// ExtractCorazaConfigs extracts every composer/coraza-waf
// configuration from the submitted EnvoyExtensionPolicy.
func ExtractCorazaConfigs(data []byte) ([][]byte, error) {
	var p EnvoyExtensionPolicy

	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf(
			"failed to decode EnvoyExtensionPolicy: %w",
			err,
		)
	}

	var configs [][]byte

	for _, module := range p.Spec.DynamicModule {
		// Other extension types are outside the scope
		// of this Coraza-specific validator.
		if module.Name != "composer" ||
			module.FilterName != "coraza-waf" {
			continue
		}

		config := bytes.TrimSpace(module.Config)

		// Do not silently accept a Coraza module with
		// missing or null configuration.
		if len(config) == 0 ||
			bytes.Equal(config, []byte("null")) {
			return nil, fmt.Errorf(
				"missing composer/coraza-waf configuration",
			)
		}

		// Preserve the complete JSON configuration.
		// Composer-specific parsing belongs to the validator.
		configs = append(configs, config)
	}

	return configs, nil
}
