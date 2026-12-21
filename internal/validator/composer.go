package validator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	boecoraza "github.com/tetratelabs/built-on-envoy/extensions/composer/waf/coraza"

	// Composer v0.17.0 registers its bundled CRS versions
	// through this package's init function.
	//
	// The blank import ensures that both LTS and latest CRS
	// are registered when using the WAF loader outside Envoy.
	_ "github.com/tetratelabs/built-on-envoy/extensions/composer/waf/crs"

	"go.uber.org/zap"
)

// ComposerValidator reuses the WAF construction functionality
// provided by Built On Envoy Composer.
type ComposerValidator struct {
	Logger *zap.Logger
}

// composerConfig represents the Composer v0.17.0 JSON configuration.
//
// Composer's parseConfig function is not exported, so Container
// Platform temporarily maintains this compatibility adapter.
//
// Keep these fields aligned with upstream waf/config.go until
// BOE provides a reusable configuration validation API.
type composerConfig struct {
	Directives         []string        `json:"directives"`
	Mode               string          `json:"mode"`
	RequestURIPathOnly *bool           `json:"request_uri_path_only"`
	CRSVersion         string          `json:"crs_version"`
	Metrics            json.RawMessage `json:"metrics"`
	Metadata           json.RawMessage `json:"metadata"`
}

// Ensure ComposerValidator implements the WAFValidator interface.
var _ WAFValidator = (*ComposerValidator)(nil)

// Validate attempts to construct a complete Coraza WAF.
//
// This performs configuration-load validation rather than
// simply checking individual SecLang directives.
func (v *ComposerValidator) Validate(data []byte) error {
	var cfg composerConfig

	// Validate the Composer JSON structure and field types.
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf(
			"invalid Composer configuration: %w",
			err,
		)
	}

	// Match the supported modes in Composer v0.17.0.
	//
	// An empty mode defaults to REQUEST_ONLY upstream.
	// RESPONSE_ONLY remains supported but is deprecated.
	switch cfg.Mode {
	case "", "REQUEST_ONLY", "FULL", "RESPONSE_ONLY":
	default:
		return fmt.Errorf(
			"invalid WAF mode: %q",
			cfg.Mode,
		)
	}

	// Validate Composer-specific metrics configuration.
	if err := validateMetrics(cfg.Metrics); err != nil {
		return err
	}

	// Validate the dynamic metadata configuration introduced
	// in Composer v0.17.0.
	if err := validateMetadata(cfg.Metadata); err != nil {
		return err
	}

	// Container Platform requires an explicit directives array.
	//
	// This is a local policy restriction rather than an
	// upstream Composer JSON parsing requirement.
	if len(cfg.Directives) == 0 {
		return fmt.Errorf("no Coraza directives supplied")
	}

	logger := v.Logger
	if logger == nil {
		logger = zap.NewNop()
	}

	// Composer expects SecLang directives as a single string.
	directives := strings.Join(cfg.Directives, "\n")

	// Reuse Composer's existing WAF construction functionality.
	//
	// Composer is responsible for:
	//   - CRS version selection and validation
	//   - Embedded Coraza and CRS configuration
	//   - Include and operator data file resolution
	//   - SecLang compilation
	//   - Shared WAF caching
	//   - Included-file change detection
	//   - Automatic WAF cleanup
	//
	// An empty CRSVersion delegates version selection to
	// Composer's default, which is LTS in v0.17.0.
	//
	// We deliberately discard the returned SharedWAF reference.
	// Unlike Envoy, the admission validator does not need to
	// retain a WAF for processing subsequent HTTP traffic.
	//
	// Composer uses weak references and runtime.AddCleanup
	// to release WAFs once they are no longer reachable.
	_, err := boecoraza.GetOrCreateSharedWAFFromConfig(
		boecoraza.Config{
			Directives: directives,
			CRSVersion: cfg.CRSVersion,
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

// validateMetrics mirrors the configuration checks performed
// by Composer v0.17.0's unexported parseMetrics function.
//
// The validator does not need to initialise Envoy metrics;
// it only needs to establish whether the settings are valid.
func validateMetrics(raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}

	var metrics struct {
		AuthorityLabel *string `json:"authority_label"`
		RuleMatches    *bool   `json:"rule_matches"`
	}

	// Composer rejects unknown metrics fields so that
	// misspelled settings are not silently ignored.
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&metrics); err != nil {
		return fmt.Errorf("invalid metrics: %w", err)
	}

	// Match the authority label values supported by Composer.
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

	// rule_matches is a boolean. Its type is validated
	// automatically during JSON decoding.

	return nil
}

// validateMetadata mirrors Composer v0.17.0's unexported
// parseMetadata function.
//
// Metadata settings are validated here even though the
// admission validator does not generate Envoy dynamic metadata.
func validateMetadata(raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}

	var metadata struct {
		MatchedRules *bool `json:"matched_rules"`
	}

	// Reject unsupported or misspelled metadata settings,
	// matching the behaviour of Composer's parser.
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&metadata); err != nil {
		return fmt.Errorf("invalid metadata: %w", err)
	}

	return nil
}
