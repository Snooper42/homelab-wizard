package api

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// An app's page shows the version it runs (UI PR 3): the image its container was made from, and the image's ID,
// short, running or stopped; nothing for an app not installed.
func TestStatusSaysWhatImageAnAppRuns(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	c, err := catalog.Load(filepath.Join(filepath.Dir(file), "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	ctr := func(svc, image, id, state string) docker.Container {
		return docker.Container{Name: "homelab_security-" + svc + "-1", Image: image, ImageID: id, State: state, Running: state == "running",
			Labels: map[string]string{"com.docker.compose.project": "homelab_security", "com.docker.compose.service": svc}}
	}
	containers := []docker.Container{
		ctr("vaultwarden", "vaultwarden/server:1.34.3", "sha256:3f2a91c0d8e4b7a6c5d4e3f2a1b0c9d8e7f6a5b4c3d2e1f0a9b8c7d6e5f4a3b2", "running"),
		ctr("ntfy", "binwiederhier/ntfy:latest", "sha256:0123456789ab", "exited"),
	}
	got := map[string]AppStatus{}
	for _, a := range StatusOf(context.Background(), c, containers, map[string]string{}, true).Apps {
		got[a.ID] = a
	}
	if a := got["vaultwarden"]; a.Image != "vaultwarden/server:1.34.3" || a.ImageID != "3f2a91c0d8e4" {
		t.Errorf("vaultwarden, running: image %q, id %q", a.Image, a.ImageID)
	}
	if a := got["ntfy"]; a.State != "stopped" || a.Image != "binwiederhier/ntfy:latest" || a.ImageID != "0123456789ab" {
		t.Errorf("ntfy, stopped: %+v", a)
	}
	for id, a := range got {
		if a.State == "missing" && (a.Image != "" || a.ImageID != "") {
			t.Errorf("%s, not installed, says an image: %q %q", id, a.Image, a.ImageID)
		}
	}
}

func TestShortImageID(t *testing.T) {
	for in, want := range map[string]string{"sha256:3f2a91c0d8e4b7a6": "3f2a91c0d8e4", "3f2a91c0d8e4b7a6": "3f2a91c0d8e4", "sha256:abc": "abc", "": ""} {
		if got := shortImageID(in); got != want {
			t.Errorf("shortImageID(%q) = %q, want %q", in, got, want)
		}
	}
}
