package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
)

// A homelab from before the agent ran the nightly updates still has
// Watchtower's container: up removes it, and its image.
func TestUpRemovesWatchtower(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_system-watchtower-1", Image: "nickfedor/watchtower:1.23.2", Running: true, Project: "homelab_system", Service: "watchtower"},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "up", "--apply")
	if code != 0 || !strings.Contains(out, "removed homelab_system-watchtower-1: the background agent runs the nightly updates now") {
		t.Fatalf("up (exit %d):\n%s", code, out)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "rm --force id0") || !strings.Contains(log, "image rm nickfedor/watchtower:1.23.2") {
		t.Errorf("docker calls:\n%s", log)
	}
	// A preview removes nothing.
	calls = clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_system-watchtower-1", Image: "nickfedor/watchtower:1.23.2", Running: true, Project: "homelab_system", Service: "watchtower"},
	})
	homelabCmd(t, root, "", "up")
	if strings.Contains(clitest.ReadCalls(t, calls), "rm --force") {
		t.Error("a preview removed Watchtower")
	}
}

func TestUpStartsTheBaselineAcrossProjects(t *testing.T) {
	calls := clitest.FakeDocker(t, nil)
	root, media := clitest.RepoCopy(t)

	out, code := homelabCmd(t, root, "", "up")
	if code != 0 || !strings.Contains(out, "Preview only") {
		t.Fatalf("up without --apply outside a terminal must only preview (exit %d):\n%s", code, out)
	}
	if strings.Contains(clitest.ReadCalls(t, calls), "compose --project-directory") {
		t.Fatal("a preview must not start anything")
	}

	out, code = homelabCmd(t, root, "", "up", "--apply")
	if code != 0 {
		t.Fatalf("up exit %d:\n%s", code, out)
	}
	if !strings.Contains(out, "cloudflared") || !strings.Contains(out, "set TUNNEL_TOKEN in .env first") {
		t.Errorf("the tunnel should wait for its token:\n%s", out)
	}
	log := clitest.ReadCalls(t, calls)
	for _, want := range []string{
		"network create homelab",
		"-p homelab_network --env-file " + filepath.Join(root, ".env") + " up --detach --no-recreate nginx-proxy-manager adguard-home",
		"-p homelab_security --env-file " + filepath.Join(root, ".env") + " up --detach --no-recreate crowdsec vaultwarden uptime-kuma ntfy",
		"-p homelab_media --env-file " + filepath.Join(root, ".env") + " up --detach --no-recreate navidrome feishin audiobookshelf calibre-web komga",
		"-p homelab_budget_tracker",
		"-p homelab_immich",
		"-p homelab_paperless",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in docker calls:\n%s", want, log)
		}
	}
	if strings.Contains(log, "homelab_cloudflare") || strings.Contains(log, "--profile optional") {
		t.Errorf("only the baseline should start:\n%s", log)
	}
	for _, dir := range []string{filepath.Join(root, "data", "appdata", "vaultwarden"), filepath.Join(root, "appdata", "paperless", "consume"), filepath.Join(media, "music")} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("%s was not created", dir)
		}
	}
	env, _ := envfile.Load(filepath.Join(root, ".env"))
	if v, _ := env.Get("PAPERLESS_SECRET_KEY"); envfile.Placeholder.MatchString(v) || len(v) != 64 {
		t.Fatalf("secrets should be generated, got %q", v)
	}
}

func TestInstallSkipsRunningApps(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-sonarr-1", Image: "lscr.io/linuxserver/sonarr", Running: true, Project: "homelab_media_automation", Service: "sonarr"},
		{Name: "radarr", Image: "hotio/radarr", Running: true},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "install", "sonarr", "radarr", "overseerr", "lidarr", "--apply")
	if code != 0 {
		t.Fatalf("install exit %d:\n%s", code, out)
	}
	for _, want := range []string{"overseerr is provided by seerr", "already running", `already running as container "radarr"`} {
		if !strings.Contains(out, want) {
			t.Errorf("output is missing %q:\n%s", want, out)
		}
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "--profile optional up --detach --no-recreate lidarr seerr") {
		t.Fatalf("compose was not called as expected:\n%s", log)
	}
}

func TestJSONInstallWithFormSettings(t *testing.T) {
	calls := clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "# from the form\nPROTONVPN_WIREGUARD_PRIVATE_KEY=s3cret\n", "--json", "install", "qbittorrent", "--set-stdin", "--apply")
	if code != 0 {
		t.Fatalf("install exit %d:\n%s", code, out)
	}
	if strings.Contains(out, "s3cret") {
		t.Fatalf("output echoes the secret:\n%s", out)
	}
	var types []string
	var plan struct {
		Data struct {
			Start []string `json:"start"`
			Added map[string]string
			Env   []struct{ Key, Value string }
		}
	}
	steps := 0
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var msg struct {
			Type string
			Data json.RawMessage
		}
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("not JSON: %q", line)
		}
		types = append(types, msg.Type)
		switch msg.Type {
		case "plan":
			_ = json.Unmarshal([]byte(line), &plan)
		case "progress":
			steps++
		}
	}
	if types[0] != "plan" || types[len(types)-1] != "done" || steps != 8 {
		t.Fatalf("message types %v", types)
	}
	if strings.Join(plan.Data.Start, ",") != "gluetun,qbittorrent" || plan.Data.Added["gluetun"] != "qbittorrent" {
		t.Fatalf("plan %+v", plan.Data)
	}
	env, _ := os.ReadFile(filepath.Join(root, ".env"))
	if !strings.Contains(string(env), "PROTONVPN_WIREGUARD_PRIVATE_KEY=s3cret") {
		t.Fatalf(".env is missing the setting:\n%s", env)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "up --detach --no-recreate gluetun qbittorrent") {
		t.Fatalf("compose was not called as expected:\n%s", log)
	}

	out, code = homelabCmd(t, root, "", "--json", "apps")
	if code != 0 || !strings.Contains(out, `"token":"stack:immich"`) || !strings.Contains(out, `"token":"@arr"`) {
		t.Fatalf("apps exit %d, presets missing:\n%.400s", code, out)
	}
	out, code = homelabCmd(t, root, "", "--json", "install", "stack:paperless")
	if code != 0 || !strings.HasSuffix(strings.TrimSpace(out), `{"schema":1,"type":"preview"}`) || !strings.Contains(out, `"requested":["paperless"`) {
		t.Fatalf("install without --apply exit %d:\n%s", code, out)
	}
}
