package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/ministryofjustice/container-platform-coraza-validator/internal/validator"
	"go.uber.org/zap"
)

const maxConfigSize = 2 * 1024 * 1024

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(
			os.Stderr,
			"Usage: validate <config.json|->",
		)
		os.Exit(2)
	}

	var reader io.Reader

	// A dash indicates that configuration should be read
	// from stdin instead of a local configuration file.
	if os.Args[1] == "-" {
		reader = os.Stdin
	} else {
		file, err := os.Open(os.Args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}

		defer file.Close()

		reader = file
	}

	// Bound the amount of configuration read into memory.
	config, err := io.ReadAll(
		io.LimitReader(reader, maxConfigSize+1),
	)

	if err != nil {
		fmt.Fprintln(
			os.Stderr,
			"Unable to read configuration",
		)
		os.Exit(2)
	}

	if len(config) > maxConfigSize {
		fmt.Fprintln(
			os.Stderr,
			"Configuration too large",
		)
		os.Exit(2)
	}

	v := &validator.ComposerValidator{
		Logger: zap.NewNop(),
	}

	// Reuse Composer's existing WAF construction functionality.
	//
	// The parent worker process is responsible for enforcing
	// the execution deadline when invoked as a subprocess.
	if err := v.Validate(
		context.Background(),
		config,
	); err != nil {
		// Preserve the original compiler diagnostic.
		//
		// The worker captures stderr and forwards this
		// diagnostic to the admission webhook.
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Println("WAF configuration loaded successfully")
}
