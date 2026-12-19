package docker

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
)

// hashRunner answers Compose's config calls as Compose does for a service in
// another's network: from the files, "service:gluetun" gives one hash; with
// the overlay naming the container's ID, the hash it was made with. The rest
// goes to the FakeRunner (ps and inspect).
type hashRunner struct {
	*FakeRunner
	overlay  string // what the passing overlay said
	path     string // where it was
	asked    string // the call that read it
	failJSON bool
}

func (r *hashRunner) Output(ctx context.Context, bin string, args ...string) ([]byte, error) {
	all := strings.Join(args, " ")
	switch {
	case strings.HasSuffix(all, "config --format json"):
		if r.failJSON {
			return nil, os.ErrPermission
		}
		return []byte(`{"services":{"gluetun":{},"qbittorrent":{"network_mode":"service:gluetun"},"prowlarr":{"network_mode":"service:gluetun"},"radarr":{"network_mode":"bridge"},"orphan":{"network_mode":"service:gone"}}}`), nil
	case strings.HasSuffix(all, "config --hash *"):
		return []byte("gluetun g1\nqbittorrent from-files\nprowlarr from-files-too\nradarr r1\norphan o1\n"), nil
	case strings.Contains(all, "config --hash "):
		i := slices.Index(args, "-p")
		data, err := os.ReadFile(args[i-1]) // the overlay comes last among the -f files
		if err != nil {
			return nil, err
		}
		r.overlay, r.path, r.asked = string(data), args[i-1], all
		return []byte("prowlarr made-p\nqbittorrent made-q\n"), nil
	}
	return r.FakeRunner.Output(ctx, bin, args...)
}

func TestConfigHashesOfAServiceInAnothersNetwork(t *testing.T) {
	ctx := context.Background()
	fake := &FakeRunner{Containers: []FakeContainer{
		{Name: "homelab_media_automation-gluetun-1", Image: "qmcgaw/gluetun", Running: true, Project: "homelab_media_automation", Service: "gluetun"},
		{Name: "homelab_media_automation-qbittorrent-1", Image: "qbittorrent", Running: true, Project: "homelab_media_automation", Service: "qbittorrent", NetworkMode: "container:id0"},
		{Name: "other-gluetun-1", Image: "qmcgaw/gluetun", Running: true, Project: "other", Service: "gluetun"},
	}}
	r := &hashRunner{FakeRunner: fake}
	c := &Client{Runner: r, Bin: "docker"}
	p := Project{Dir: "/h", ComposeFile: "/h/media-automation.yaml", Overlays: []string{"/h/overlays/search-through-vpn.yaml"}, EnvFile: "/none", Name: "homelab_media_automation"}
	h, err := c.ConfigHashes(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if h["qbittorrent"] != "made-q" || h["prowlarr"] != "made-p" {
		t.Errorf("the services in Gluetun's network kept the files' hashes: %v", h)
	}
	if h["gluetun"] != "g1" || h["radarr"] != "r1" || h["orphan"] != "o1" {
		t.Errorf("the others changed: %v", h)
	}
	// This project's Gluetun (id0), never another project's, and never the
	// service whose network has no container.
	for _, want := range []string{"qbittorrent:\n    network_mode: \"container:id0\"", "prowlarr:\n    network_mode: \"container:id0\""} {
		if !strings.Contains(r.overlay, want) {
			t.Errorf("overlay without %q:\n%s", want, r.overlay)
		}
	}
	if strings.Contains(r.overlay, "orphan") || strings.Contains(r.overlay, "id2") {
		t.Errorf("overlay names what it shouldn't:\n%s", r.overlay)
	}
	// The search overlay still loaded, the passing one after it, for the two asked alone; gone afterwards.
	if !strings.Contains(r.asked, "-f /h/overlays/search-through-vpn.yaml -f "+r.path+" -p homelab_media_automation") || !strings.HasSuffix(r.asked, "config --hash prowlarr,qbittorrent") {
		t.Errorf("asked %q", r.asked)
	}
	if _, err := os.Stat(r.path); err == nil {
		t.Error("the passing overlay was left behind")
	}
	// Compose's JSON refused: the files' hashes, as before.
	r2 := &hashRunner{FakeRunner: fake, failJSON: true}
	if h, err := (&Client{Runner: r2, Bin: "docker"}).ConfigHashes(ctx, p); err != nil || h["qbittorrent"] != "from-files" {
		t.Errorf("without Compose's JSON: %v %v", h, err)
	}
}

// An old Gluetun left stopped beside the running one (a recreate that stopped
// half-way): the apps in its network are hashed with the running one's ID,
// so one still in the dead network reads as changed and Fix makes it again
// (the owner's Mac, Dec 19: Prowlarr answered 502 and Fix found nothing).
func TestConfigHashesUseTheRunningContainersNetwork(t *testing.T) {
	ctx := context.Background()
	fake := &FakeRunner{Containers: []FakeContainer{
		{Name: "homelab_media_automation-gluetun-1", Image: "qmcgaw/gluetun", Running: true, Project: "homelab_media_automation", Service: "gluetun"},
		{Name: "homelab_media_automation-qbittorrent-1", Image: "qbittorrent", Running: true, Project: "homelab_media_automation", Service: "qbittorrent", NetworkMode: "container:id2"},
		{Name: "id2_homelab_media_automation-gluetun-1", Image: "qmcgaw/gluetun", Running: false, Project: "homelab_media_automation", Service: "gluetun"},
	}}
	r := &hashRunner{FakeRunner: fake}
	c := &Client{Runner: r, Bin: "docker"}
	p := Project{Dir: "/h", ComposeFile: "/h/media-automation.yaml", EnvFile: "/none", Name: "homelab_media_automation"}
	if _, err := c.ConfigHashes(ctx, p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.overlay, "qbittorrent:\n    network_mode: \"container:id0\"") || strings.Contains(r.overlay, "id2") {
		t.Errorf("hashed with the stopped Gluetun, not the running one:\n%s", r.overlay)
	}
}
