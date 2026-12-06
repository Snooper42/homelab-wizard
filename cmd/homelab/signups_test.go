package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSignupsCloseRecreatesVaultwarden(t *testing.T) {
	calls := fakeDocker(t, nil)
	root, _ := repoCopy(t, "VAULTWARDEN_SIGNUPS_ALLOWED=true")
	if out, code := homelabCmd(t, root, "", "signups", "close"); code != 0 {
		t.Fatalf("close exit %d:\n%s", code, out)
	}
	env, _ := os.ReadFile(filepath.Join(root, ".env"))
	if !strings.Contains(string(env), "VAULTWARDEN_SIGNUPS_ALLOWED=false") {
		t.Fatalf(".env:\n%s", env)
	}
	if log := readCalls(t, calls); !strings.Contains(log, "up --detach vaultwarden") {
		t.Fatalf("vaultwarden was not recreated:\n%s", log)
	}
	if out, _ := homelabCmd(t, root, "", "signups"); !strings.Contains(out, "closed") {
		t.Fatalf("status: %s", out)
	}
}
