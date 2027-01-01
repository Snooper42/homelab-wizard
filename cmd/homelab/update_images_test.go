package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/cli/appscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// The owner, Dec 21: 13 apps read "not known", their images naming no
// version. The registry's digest against the one here tells each: a pull
// brings another image, or the same; an image built here goes by its own
// version; a registry that doesn't answer says nothing.
func TestUpdatePlanAsksTheRegistries(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "tdarr", Image: "docker.io/haveagitgat/tdarr:latest", ImageID: "sha256:t1", Running: true, Project: "homelab_media_automation", Service: "tdarr"},
		{Name: "gluetun", Image: "qmcgaw/gluetun:latest", ImageID: "sha256:g1", Running: true, Project: "homelab_media_automation", Service: "gluetun"},
		{Name: "ntfy", Image: "binwiederhier/ntfy:latest", ImageID: "sha256:n1", Running: true, Project: "homelab_security", Service: "ntfy"},
		{Name: "npm", Image: "homelab/nginx-proxy-manager-crowdsec:2.16.0", ImageID: "sha256:p1", Running: true, Project: "homelab_network", Service: "nginx-proxy-manager"},
	})
	dir := filepath.Dir(calls)
	write := func(name string, v any) {
		t.Helper()
		data, _ := json.Marshal(v)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("digests.json", map[string][]string{
		"sha256:t1": {"haveagitgat/tdarr@sha256:old"},
		"sha256:g1": {"qmcgaw/gluetun@sha256:same"},
		"sha256:n1": {"binwiederhier/ntfy@sha256:n"},
	})
	registry := map[string]string{"docker.io/haveagitgat/tdarr:latest": "sha256:new", "qmcgaw/gluetun:latest": "sha256:same"}
	write("registry.json", registry)
	root, _ := clitest.RepoCopy(t)

	plan := func(args ...string) map[string]api.UpdateApp {
		t.Helper()
		if len(args) == 0 {
			args = []string{"--all"}
		}
		out, code := homelabCmd(t, root, "", append([]string{"--json", "update"}, args...)...)
		if code != 0 {
			t.Fatalf("exit %d:\n%s", code, out)
		}
		byID := map[string]api.UpdateApp{}
		for _, line := range strings.Split(out, "\n") {
			var l struct {
				Type string         `json:"type"`
				Data api.UpdatePlan `json:"data"`
			}
			if json.Unmarshal([]byte(line), &l) == nil && l.Type == "update-plan" {
				for _, a := range l.Data.Apps {
					byID[a.ID] = a
				}
			}
		}
		return byID
	}
	check := func(got map[string]api.UpdateApp, want map[string]string) {
		t.Helper()
		for id, image := range want {
			if a, ok := got[id]; !ok || a.Image != image {
				t.Errorf("%s: %+v (listed %v), want image %q", id, a, ok, image)
			}
		}
	}
	// Tdarr's update closes a critical hole, by the daily image check; Gluetun, up to date, is said nothing of.
	old := appscmd.ImageCheck
	t.Cleanup(func() { appscmd.ImageCheck = old })
	at := time.Now().UTC().Format(time.RFC3339)
	holed := func(image, was, newest string) string {
		return fmt.Sprintf(`{"image":%q,"platforms":{%q:{"newest":%q,"builds":[
			{"index":%q,"digest":%q,"checkedAt":%q,"critical":0},{"index":%q,"digest":%q,"checkedAt":%q,"critical":2,"fixedByUpdate":["CVE-1","CVE-2"]}]}}}`,
			image, runtime.GOARCH, newest, newest, newest, at, was, was, at)
	}
	appscmd.ImageCheck = func(context.Context) ([]byte, error) {
		return []byte(`{"version":1,"madeAt":"` + at + `","images":[` + holed("docker.io/haveagitgat/tdarr:latest", "sha256:old", "sha256:new") + "," +
			holed("docker.io/qmcgaw/gluetun:latest", "sha256:same", "sha256:newer") + "]}"), nil
	}
	if p := plan(); strings.Join(p["tdarr"].Fixes, " ") != "CVE-1 CVE-2" || len(p["gluetun"].Fixes) != 0 || len(p["ntfy"].Fixes) != 0 {
		t.Errorf("the holes updates close: Tdarr %v, Gluetun %v, ntfy %v", p["tdarr"].Fixes, p["gluetun"].Fixes, p["ntfy"].Fixes)
	}
	if err := os.Remove(filepath.Join(root, "data", "digests.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(calls, 0); err != nil {
		t.Fatal(err)
	}
	check(plan(), map[string]string{"tdarr": api.ImageReady, "gluetun": api.ImageCurrent, "ntfy": "", "nginx-proxy-manager": api.ImageCurrent})
	if c := clitest.ReadCalls(t, calls); strings.Contains(c, "pull") {
		t.Errorf("pulled only to look:\n%s", c)
	}

	// Looked again: Gluetun's answer is kept, Tdarr's, which said ready, is
	// asked anew, so a pull since then isn't told from an old answer.
	asked := func(ref string) int {
		return strings.Count(clitest.ReadCalls(t, calls), "imagetools inspect --format {{json .Manifest}} "+ref)
	}
	write("digests.json", map[string][]string{"sha256:t1": {"haveagitgat/tdarr@sha256:newer"}, "sha256:g1": {"qmcgaw/gluetun@sha256:same"}})
	registry["docker.io/haveagitgat/tdarr:latest"] = "sha256:newer"
	write("registry.json", registry)
	check(plan(), map[string]string{"tdarr": api.ImageCurrent, "gluetun": api.ImageCurrent})
	if g, td := asked("qmcgaw/gluetun:latest"), asked("docker.io/haveagitgat/tdarr:latest"); g != 1 || td != 2 {
		t.Errorf("asked Gluetun's registry %d times (want 1), Tdarr's %d (want 2)", g, td)
	}
	// One app's own (its page's Check for an update): that app alone, and in words without --json.
	registry["docker.io/haveagitgat/tdarr:latest"] = "sha256:newest"
	write("registry.json", registry)
	if one := plan("tdarr", "--check"); len(one) != 1 || one["tdarr"].Image != api.ImageReady {
		t.Errorf("update tdarr --check: %+v", one)
	}
	if out, code := homelabCmd(t, root, "", "update", "tdarr", "gluetun", "ntfy", "--check"); code != 0 ||
		!strings.Contains(out, "Tdarr: an update is ready") || !strings.Contains(out, "Gluetun: up to date") || !strings.Contains(out, "ntfy: couldn't be checked") {
		t.Errorf("--check in words, exit %d:\n%s", code, out)
	}
}

// The image built here moves when its version is set to another.
func TestUpdatePlanOfABuiltImage(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "npm", Image: "homelab/nginx-proxy-manager-crowdsec:2.15.1", ImageID: "sha256:p1", Running: true, Project: "homelab_network", Service: "nginx-proxy-manager"},
	})
	root, _ := clitest.RepoCopy(t)
	out, code := homelabCmd(t, root, "", "--json", "update", "--all")
	if code != 0 || !strings.Contains(out, `"image":"ready"`) {
		t.Errorf("exit %d, not ready:\n%s", code, out)
	}
}

// Update all pulls what Update apps says has an update, and the ones it can't
// check, never the apps already on their newest image: 3 with an update took
// every app through a pull and Nginx Proxy Manager through a build (the
// owner, Dec 21). The nightly run still rebuilds what is built here.
func TestUpdateAllLeavesTheAppsOnTheirNewestAlone(t *testing.T) {
	run := func(digests, registry any, args ...string) (out, log string) {
		t.Helper()
		calls := clitest.FakeDocker(t, []docker.FakeContainer{
			{Name: "tdarr", Image: "docker.io/haveagitgat/tdarr:latest", ImageID: "sha256:t1", Running: true, Project: "homelab_media_automation", Service: "tdarr"},
			{Name: "gluetun", Image: "qmcgaw/gluetun:latest", ImageID: "sha256:g1", Running: true, Project: "homelab_media_automation", Service: "gluetun"},
			{Name: "ntfy", Image: "binwiederhier/ntfy:latest", ImageID: "sha256:n1", Running: true, Project: "homelab_security", Service: "ntfy"},
			{Name: "npm", Image: "homelab/nginx-proxy-manager-crowdsec:2.16.0", ImageID: "sha256:p1", Running: true, Project: "homelab_network", Service: "nginx-proxy-manager"},
		})
		for name, v := range map[string]any{"digests.json": digests, "registry.json": registry} {
			data, _ := json.Marshal(v)
			if err := os.WriteFile(filepath.Join(filepath.Dir(calls), name), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		root, _ := clitest.RepoCopy(t)
		out, _ = homelabCmd(t, root, "", append([]string{"update", "--all"}, args...)...)
		for _, line := range strings.Split(clitest.ReadCalls(t, calls), "\n") {
			if strings.Contains(line, "pull --ignore-buildable") || strings.Contains(line, "build --pull") {
				log += line + "\n"
			}
		}
		return out, log
	}
	here := map[string][]string{"sha256:t1": {"haveagitgat/tdarr@sha256:old"}, "sha256:g1": {"qmcgaw/gluetun@sha256:same"}}
	registry := map[string]string{"docker.io/haveagitgat/tdarr:latest": "sha256:new", "qmcgaw/gluetun:latest": "sha256:same"}

	out, log := run(here, registry, "--apply")
	if !strings.Contains(log, "tdarr") || !strings.Contains(log, "ntfy") {
		t.Errorf("want Tdarr (an update) and ntfy (can't be told) pulled:\n%s\n%s", log, out)
	}
	if strings.Contains(log, "gluetun") || strings.Contains(log, "nginx-proxy-manager") {
		t.Errorf("an app on its newest image was pulled or built:\n%s", log)
	}
	if strings.Contains(out, "Gluetun") {
		t.Errorf("Gluetun is named as if it had an update:\n%s", out)
	}

	if _, log = run(here, registry, "--apply", "--nightly"); strings.Contains(log, "gluetun") || !strings.Contains(log, "nginx-proxy-manager") {
		t.Errorf("the nightly run rebuilds what is built here, and pulls no app on its newest:\n%s", log)
	}

	here["sha256:t1"], here["sha256:n1"] = []string{"haveagitgat/tdarr@sha256:new"}, []string{"binwiederhier/ntfy@sha256:n"}
	registry["binwiederhier/ntfy:latest"] = "sha256:n"
	for _, args := range [][]string{nil, {"--apply"}} {
		if out, log = run(here, registry, args...); log != "" || !strings.Contains(out, "No new images: every app already runs its newest.") {
			t.Errorf("%v: nothing to update, yet:\n%s\n%s", args, log, out)
		}
	}
}

// While Gluetun is unhealthy, an app behind it can't start again on a new
// image: it is left running as it is, said by name, and the rest go on (the
// owner, Dec 27: qBittorrent's update said only "Something went wrong").
func TestUpdateLeavesAnAppAloneWhileItsVPNIsDown(t *testing.T) {
	run := func(health string) (string, string) {
		calls := clitest.FakeDocker(t, []docker.FakeContainer{
			{Name: "gluetun", Image: "qmcgaw/gluetun:latest", ImageID: "sha256:g1", Running: true, Health: health, Project: "homelab_media_automation", Service: "gluetun"},
			{Name: "qbittorrent", Image: "x", ImageID: "sha256:q1", Running: true, Project: "homelab_media_automation", Service: "qbittorrent"},
			{Name: "tdarr", Image: "x", ImageID: "sha256:t1", Running: true, Project: "homelab_media_automation", Service: "tdarr"},
		})
		root, _ := clitest.RepoCopy(t)
		out, _ := homelabCmd(t, root, "", "update", "qbittorrent", "tdarr", "--apply")
		var ups string
		for _, l := range strings.Split(clitest.ReadCalls(t, calls), "\n") {
			if strings.Contains(l, " up ") || strings.Contains(l, " stop ") {
				ups += l + "\n"
			}
		}
		return out, ups
	}
	out, ups := run("unhealthy")
	if strings.Contains(ups, "qbittorrent") || !strings.Contains(ups, "tdarr") {
		t.Errorf("it was stopped or started, or Tdarr wasn't:\n%s", ups)
	}
	if !strings.Contains(out, "qbittorrent: Gluetun isn't connected") {
		t.Errorf("not said:\n%s", out)
	}
	if out, ups := run("healthy"); !strings.Contains(ups, "qbittorrent") {
		t.Errorf("with the VPN up it wasn't updated:\n%s\n%s", ups, out)
	}
}
