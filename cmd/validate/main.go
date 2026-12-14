package main

import (
	"fmt"
	"os"

	"github.com/ministryofjustice/container-platform-coraza-validator/internal/validator"
	"go.uber.org/zap"
)

func main() {
	// Accept a file containing raw Composer JSON rather than
	// a complete Kubernetes EnvoyExtensionPolicy resource.
	if len(os.Args) != 2 {
		fmt.Fprintln(
			os.Stderr,
			"Usage: validate <config.json>",
		)
		os.Exit(2)
	}

	config, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	v := &validator.ComposerValidator{
		Logger: zap.NewNop(),
	}

	// Reuse exactly the same validation implementation
	// as the Kubernetes admission webhook.
	if err := v.Validate(config); err != nil {
		fmt.Fprintln(
			os.Stderr,
			"Configuration invalid:",
			err,
		)
		os.Exit(1)
	}

	fmt.Println("WAF configuration loaded successfully")
}
