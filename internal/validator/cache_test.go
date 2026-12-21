package validator

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestIncludedFileChanges verifies that the same Composer
// configuration is revalidated when an included file changes.
//
// This protects against stale validation results when CP
// configuration dependencies are updated.
func TestIncludedFileChanges(t *testing.T) {
	v := &ComposerValidator{}

	// Use a temporary file rather than modifying the real
	// Container Platform configuration.
	path := filepath.Join(t.TempDir(), "custom.conf")

	if err := os.WriteFile(
		path,
		[]byte("SecRuleEngine On\n"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	config, err := json.Marshal(map[string]any{
		"crs_version": "lts",
		"directives": []string{
			"Include @coraza.conf",
			"Include " + path,
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	// The original configuration must compile successfully.
	if err := v.Validate(config); err != nil {
		t.Fatalf(
			"initial validation failed: %v",
			err,
		)
	}

	// Change the included file without changing the
	// submitted Composer configuration.
	if err := os.WriteFile(
		path,
		[]byte("SecRuleEngine Invalid\n"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	// Composer must not accept a stale cached WAF.
	if err := v.Validate(config); err == nil {
		t.Fatal(
			"expected changed included file to be rejected",
		)
	} else if !strings.Contains(
		err.Error(),
		"Coraza WAF configuration failed to load",
	) {
		t.Fatalf("unexpected error: %v", err)
	}

	// Restore the valid file and verify recovery.
	if err := os.WriteFile(
		path,
		[]byte("SecRuleEngine On\n"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	if err := v.Validate(config); err != nil {
		t.Fatalf(
			"validation failed after restoring file: %v",
			err,
		)
	}
}