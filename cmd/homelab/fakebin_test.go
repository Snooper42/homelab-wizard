package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
)

// asFakeCommand runs the fake command this process was started as, and
// reports false when it is the test binary itself.
func asFakeCommand() bool {
	dir := os.Getenv(clitest.FakeBinDir)
	switch strings.TrimSuffix(strings.ToLower(filepath.Base(os.Args[0])), ".exe") {
	case "docker":
		if dir != "" {
			os.Exit(clitest.FakeDockerMain(dir, os.Args[1:]))
		}
	case "systemctl", "loginctl", "launchctl":
		if dir != "" {
			os.Exit(0)
		}
	default:
		// The engines' Python (media_test.go): this binary under its own name.
		if fixture := os.Getenv(fakePython); fixture != "" {
			os.Exit(fakePythonMain(fixture, os.Args[1:]))
		}
	}
	return false
}
