package main

import (
	"os"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
)

// asFakeCommand runs the fake command this process was started as, and
// reports false when it is the test binary itself.
func asFakeCommand() bool {
	return clitest.AsFakeCommand(func() {
		// The engines' Python (media_test.go): this binary under its own name.
		if fixture := os.Getenv(fakePython); fixture != "" {
			os.Exit(fakePythonMain(fixture, os.Args[1:]))
		}
	})
}
