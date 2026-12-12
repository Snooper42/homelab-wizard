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

// TestArrKeysByKind: TV's missing episodes ask a running Sonarr, and the
// inbox asks Radarr and Sonarr, with the key in each one's config.xml (its
// /config folder); none where an app rests or isn't installed. Only a copy of
// the environment carries them.
func TestArrKeysByKind(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	appdata := t.TempDir()
	for app, key := range map[string]string{"sonarr": "sonarr-key-1", "radarr": "radarr-key-2"} {
		if err := os.MkdirAll(filepath.Join(appdata, app), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(appdata, app, "config.xml"), []byte("<Config><ApiKey> "+key+" </ApiKey></Config>"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env := h.EnvMap()
	env["APPDATA_ROOT"] = appdata
	arr := func(sonarr, radarr bool) []docker.FakeContainer {
		return []docker.FakeContainer{
			{Name: "homelab_media_automation-sonarr-1", Image: "x", Running: sonarr, Health: "healthy",
				Project: "homelab_media_automation", Service: "sonarr"},
			{Name: "homelab_media_automation-radarr-1", Image: "x", Running: radarr, Health: "healthy",
				Project: "homelab_media_automation", Service: "radarr"}}
	}
	ctx := context.Background()
	clitest.FakeDocker(t, arr(true, true))
	if got := h.arrKeys(ctx, env, "tv"); len(got) != 1 || got["SONARR_API_KEY"] != "sonarr-key-1" {
		t.Fatalf("TV's keys: %v", got)
	}
	if got := h.arrKeys(ctx, env, "movies"); len(got) != 1 || got["RADARR_API_KEY"] != "radarr-key-2" {
		t.Errorf("Movies' keys: %v", got)
	}
	if got := h.arrKeys(ctx, env, "inbox"); len(got) != 2 || got["SONARR_API_KEY"] != "sonarr-key-1" || got["RADARR_API_KEY"] != "radarr-key-2" {
		t.Errorf("the inbox's keys: %v", got)
	}
	if got := h.arrKeys(ctx, env, "music"); len(got) != 0 {
		t.Errorf("music asks no Arr app, yet: %v", got)
	}
	// Radarr resting (stopped while nothing is pending): only Sonarr's key, and Radarr isn't started; the inbox
	// files films from their names.
	clitest.FakeDocker(t, arr(true, false))
	if got := h.arrKeys(ctx, env, "inbox"); len(got) != 1 || got["SONARR_API_KEY"] != "sonarr-key-1" {
		t.Errorf("Radarr resting, the inbox's keys: %v", got)
	}
	clitest.FakeDocker(t, arr(false, false))
	if got := h.arrKeys(ctx, env, "tv"); len(got) != 0 {
		t.Errorf("a resting Sonarr's key: %v", got)
	}
	got := withArrKeys(env, map[string]string{"SONARR_API_KEY": "sonarr-key-1", "RADARR_API_KEY": "radarr-key-2"})
	if got["SONARR_API_KEY"] != "sonarr-key-1" || got["RADARR_API_KEY"] != "radarr-key-2" {
		t.Errorf("the job's environment: %v %v", got["SONARR_API_KEY"], got["RADARR_API_KEY"])
	}
	if _, ok := env["RADARR_API_KEY"]; ok {
		t.Error("the shared environment was changed, not copied")
	}
	if out := withArrKeys(env, nil); len(out) != len(env) {
		t.Error("no key, nothing added")
	}

	clitest.FakeDocker(t, nil)
	if got := h.arrKeys(ctx, env, "inbox"); len(got) != 0 {
		t.Errorf("no Sonarr or Radarr, yet keys: %v", got)
	}
}
