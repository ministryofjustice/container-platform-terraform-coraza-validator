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
	// from stdin rather than a local file.
	//
	// This allows the worker to pass configuration directly
	// without creating temporary policy files.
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
		fmt.Fprintln(os.Stderr, "Unable to read configuration")
		os.Exit(2)
	}

	if len(config) > maxConfigSize {
		fmt.Fprintln(os.Stderr, "Configuration too large")
		os.Exit(2)
	}

	v := &validator.ComposerValidator{
		Logger: zap.NewNop(),
	}

	// Reuse the existing Composer configuration loader.
	//
	// When invoked by the worker, the parent process is
	// responsible for enforcing the execution deadline.
	if err := v.Validate(
		context.Background(),
		config,
	); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Println("WAF configuration loaded successfully")
}
