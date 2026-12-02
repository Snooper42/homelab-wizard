//go:build realdocker

package realdocker

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	dk "github.com/Snooper42/homelab-wizard/internal/docker"
)

// TestASharedNetworkIsNotChangedSettings: a service in another's network
// (qBittorrent, SABnzbd and Prowlarr in Gluetun's) read as settings changed
// forever, as Compose keeps the hash of its settings with that container's
// ID in place of the service's name, and Apply restarted them again each
// time (the owner's Mac, Dec 1 and 2). ConfigHashes now gives the hash each
// container was made with, and a different one once the container whose
// network it shares is made again (when it should be remade too).
func TestASharedNetworkIsNotChangedSettings(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "compose.yaml")
	const yml = `services:
  vpn:
    image: busybox:1.36
    command: sleep 600
  app:
    image: busybox:1.36
    command: sleep 600
    network_mode: service:vpn
  plain:
    image: busybox:1.36
    command: sleep 600
`
	if err := os.WriteFile(file, []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	p := dk.Project{Dir: dir, ComposeFile: file, EnvFile: filepath.Join(dir, ".env"), Name: "homelab_sharednet"}
	compose := func(args ...string) {
		t.Helper()
		out, err := exec.Command("docker", append(p.ComposeArgs(nil), args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("docker compose %v: %v\n%s", args, err, out)
		}
	}
	t.Cleanup(func() { _ = exec.Command("docker", append(p.ComposeArgs(nil), "down", "--timeout", "1")...).Run() })
	compose("up", "--detach")
	ctx := context.Background()
	c, err := dk.New()
	if err != nil {
		t.Fatal(err)
	}
	made := func() map[string]string {
		cs, err := c.Containers(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, ct := range cs {
			if ct.Project() == p.Name {
				out[ct.Service()] = ct.Labels[dk.ConfigHashLabel]
			}
		}
		return out
	}
	want, err := c.ConfigHashes(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	have := made()
	for _, svc := range []string{"vpn", "app", "plain"} {
		if have[svc] == "" || want[svc] != have[svc] {
			t.Errorf("%s: made with %q, the files give %q: it would read as settings changed", svc, have[svc], want[svc])
		}
	}
	// The VPN made again: the app in its network is on the old container's,
	// so it reads as changed, as it must be remade.
	compose("up", "--detach", "--force-recreate", "--no-deps", "vpn")
	if want, err = c.ConfigHashes(ctx, p); err != nil {
		t.Fatal(err)
	}
	if have = made(); want["app"] == have["app"] {
		t.Error("the app still on the old VPN container's network reads as unchanged")
	}
	if want["plain"] != have["plain"] {
		t.Error("a service in no one's network reads as changed")
	}
}
