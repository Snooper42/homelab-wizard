package linkscmd

import (
	"os"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
)

// The stand-in docker on PATH is this binary (clitest): asked for as docker, it answers as docker and runs no test.
func TestMain(m *testing.M) {
	if clitest.AsFakeCommand(nil) {
		return
	}
	os.Setenv("DOCKER_API", "off")
	os.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
	os.Exit(m.Run())
}
