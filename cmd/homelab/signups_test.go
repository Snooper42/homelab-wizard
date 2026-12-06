package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
)

func TestSignupsCloseRecreatesVaultwarden(t *testing.T) {
	calls := clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "VAULTWARDEN_SIGNUPS_ALLOWED=true")
	if out, code := homelabCmd(t, root, "", "signups", "close"); code != 0 {
		t.Fatalf("close exit %d:\n%s", code, out)
	}
	env, _ := os.ReadFile(filepath.Join(root, ".env"))
	if !strings.Contains(string(env), "VAULTWARDEN_SIGNUPS_ALLOWED=false") {
		t.Fatalf(".env:\n%s", env)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "up --detach vaultwarden") {
		t.Fatalf("vaultwarden was not recreated:\n%s", log)
	}
	if out, _ := homelabCmd(t, root, "", "signups"); !strings.Contains(out, "closed") {
		t.Fatalf("status: %s", out)
	}
}
