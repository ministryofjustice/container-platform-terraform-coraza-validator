package validator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	boecoraza "github.com/tetratelabs/built-on-envoy/extensions/composer/waf/coraza"
	"go.uber.org/zap"
)

// ComposerValidator validates WAF configuration using the existing
// Coraza implementation provided by Built On Envoy Composer.
type ComposerValidator struct {
	Logger *zap.Logger
}

// composerConfig represents Composer's JSON configuration.
//
// Composer's parseConfig() function is not exported, so Container
// Platform currently maintains this compatibility adapter.
//
// Review this structure whenever the Composer dependency changes.
type composerConfig struct {
	Directives         []string        `json:"directives"`
	Mode               string          `json:"mode"`
	RequestURIPathOnly *bool           `json:"request_uri_path_only"`
	Metrics            json.RawMessage `json:"metrics"`
}

// Ensure ComposerValidator implements the WAFValidator interface.
var _ WAFValidator = (*ComposerValidator)(nil)

// Validate attempts to construct a complete Coraza WAF using
// the submitted Composer configuration.
//
// This validates configuration loading, not just SecLang syntax.
func (v *ComposerValidator) Validate(data []byte) error {
	var cfg composerConfig

	// Decode Composer configuration and validate basic JSON types.
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf(
			"invalid Composer configuration: %w",
			err,
		)
	}

	// Composer-specific configuration checks.
	//
	// These are the candidate values used in the POC adapter.
	// Confirm exact parity with the pinned upstream parser.
	switch cfg.Mode {
	case "", "REQUEST_ONLY", "FULL", "RESPONSE_ONLY":
	default:
		return fmt.Errorf(
			"invalid WAF mode: %q",
			cfg.Mode,
		)
	}

	if err := validateMetrics(cfg.Metrics); err != nil {
		return err
	}

	// CP requires an explicit directives array.
	// This is a local restriction, not necessarily an upstream one.
	if len(cfg.Directives) == 0 {
		return fmt.Errorf("no Coraza directives supplied")
	}

	logger := v.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	// Composer expects the SecLang directives as a single string.
	directives := strings.Join(cfg.Directives, "\n")

	// Reuse Composer's existing WAF construction functionality.
	//
	// This provides the same embedded Coraza configuration,
	// OWASP CRS resources and local filesystem resolution
	// used by Composer inside Envoy.
	//
	// Coraza compiles the complete configuration, including
	// SecRule, SecAction and referenced configuration files.
	//
	// POC LIMITATION:
	// The shared WAF reference must be released using Composer's
	// actual lifecycle API before production use.
	_, err := boecoraza.GetOrCreateSharedWAFFromConfig(
		boecoraza.Config{
			Directives: directives,
		},
		logger,
	)

	if err != nil {
		return fmt.Errorf(
			"Coraza WAF configuration failed to load: %w",
			err,
		)
	}

	return nil
}

// validateMetrics validates Composer-specific metrics settings.
//
// This is part of our temporary compatibility adapter.
// Ideally, BOE will expose its own reusable configuration parser.
func validateMetrics(raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}

	var metrics struct {
		AuthorityLabel *string `json:"authority_label"`
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&metrics); err != nil {
		return fmt.Errorf("invalid metrics: %w", err)
	}

	if metrics.AuthorityLabel != nil {
		switch *metrics.AuthorityLabel {
		case "authority",
			"route_name",
			"virtual_host_name",
			"none":
		default:
			return fmt.Errorf(
				"invalid metrics.authority_label: %q",
				*metrics.AuthorityLabel,
			)
		}
	}

	return nil
}
