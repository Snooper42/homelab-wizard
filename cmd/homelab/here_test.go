package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// The agent's always-on parts run in its own process (jobscmd.Cmd.Here): each is the command itself, with its own words.
func TestAPartRunsInTheAgentsOwnProcess(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "PHONE_COMPANION=false")
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	var said bytes.Buffer
	if err := h.jobsCmd().Here(context.Background(), &ui.UI{Out: &said}, "serve"); err != nil || !strings.Contains(said.String(), "the phone companion is off") {
		t.Errorf("serve: %v, said %q", err, said.String())
	}
	if err := h.jobsCmd().Here(context.Background(), &ui.UI{Out: &said}, "serve", "--port", "x"); err == nil {
		t.Error("a part that failed came back as done")
	}
}
