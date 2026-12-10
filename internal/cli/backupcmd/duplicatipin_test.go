package backupcmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/compose"
)

// Duplicati is pinned (SRE audit M7): the nightly update leaves it be, a
// homelab with no DUPLICATI_VERSION runs the same tag the rebuild falls back
// to and .env.example names, and DUPLICATI_VERSION moves it on.
func TestDuplicatiIsPinned(t *testing.T) {
	c, err := catalog.Load(clitest.RepoDir())
	if err != nil {
		t.Fatal(err)
	}
	a, ok := c.Get("duplicati")
	if !ok {
		t.Fatal("no duplicati in the catalog")
	}
	if how, why := a.UpdatePolicy(); how != "manual" || !strings.Contains(why, "DUPLICATI_VERSION") {
		t.Errorf("Duplicati's updates are %q (%q), want manual, saying how to move it on", how, why)
	}
	none, err := compose.Interpolate(a.Image, compose.MapLookup(map[string]string{}))
	if err != nil || none != duplicatiPinned {
		t.Errorf("with no .env, Duplicati runs %q (%v); the rebuild falls back to %q", none, err, duplicatiPinned)
	}
	chosen, err := compose.Interpolate(a.Image, compose.MapLookup(map[string]string{"DUPLICATI_VERSION": "v9.9"}))
	if err != nil || chosen != "lscr.io/linuxserver/duplicati:v9.9" {
		t.Errorf("DUPLICATI_VERSION=v9.9 runs %q (%v)", chosen, err)
	}
	example, err := os.ReadFile(filepath.Join(clitest.RepoDir(), ".env.example"))
	if err != nil {
		t.Fatal(err)
	}
	_, tag, _ := strings.Cut(duplicatiPinned, ":")
	if !strings.Contains(string(example), "\nDUPLICATI_VERSION="+tag+"\n") {
		t.Errorf(".env.example does not name DUPLICATI_VERSION=%s", tag)
	}
	h := &Cmd{Homelab: &cli.Homelab{Root: clitest.RepoDir(), Catalog: c, EnvFile: filepath.Join(t.TempDir(), ".env")}}
	if got := h.duplicatiImage(); got != duplicatiPinned {
		t.Errorf("the rebuild's image is %q, want %q", got, duplicatiPinned)
	}
}
