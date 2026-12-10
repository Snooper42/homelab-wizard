package mediacmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// TestSonarrKeyForTV: TV's missing episodes ask a running Sonarr with the key
// in its config.xml (its /config folder); none where it rests or isn't
// installed. Only a copy of the environment carries it.
func TestSonarrKeyForTV(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	appdata := t.TempDir()
	if err := os.MkdirAll(filepath.Join(appdata, "sonarr"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appdata, "sonarr", "config.xml"), []byte("<Config><ApiKey> sonarr-key-1 </ApiKey></Config>"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := h.EnvMap()
	env["APPDATA_ROOT"] = appdata
	sonarr := func(running bool) []docker.FakeContainer {
		return []docker.FakeContainer{{Name: "homelab_media_automation-sonarr-1", Image: "x", Running: running, Health: "healthy",
			Project: "homelab_media_automation", Service: "sonarr"}}
	}
	clitest.FakeDocker(t, sonarr(true))
	if key := h.sonarrKey(context.Background(), env); key != "sonarr-key-1" {
		t.Fatalf("Sonarr's key: %q", key)
	}
	// Resting (stopped while nothing is pending): no key, and it isn't started; TV reads the file names.
	clitest.FakeDocker(t, sonarr(false))
	if key := h.sonarrKey(context.Background(), env); key != "" {
		t.Errorf("a resting Sonarr's key: %q", key)
	}
	got := withSonarrKey(env, "sonarr-key-1")
	if got["SONARR_API_KEY"] != "sonarr-key-1" {
		t.Errorf("the job's environment: %v", got["SONARR_API_KEY"])
	}
	if _, ok := env["SONARR_API_KEY"]; ok {
		t.Error("the shared environment was changed, not copied")
	}
	if out := withSonarrKey(env, ""); len(out) != len(env) {
		t.Error("no key, nothing added")
	}

	clitest.FakeDocker(t, nil)
	if key := h.sonarrKey(context.Background(), env); key != "" {
		t.Errorf("no Sonarr, yet a key: %q", key)
	}
}
