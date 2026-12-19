package api

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

type fakeHasher struct {
	asked  int
	bySvc  map[string]string
	failed bool
}

func (f *fakeHasher) ConfigHashes(_ context.Context, p docker.Project) (map[string]string, error) {
	f.asked++
	if f.failed {
		return nil, context.DeadlineExceeded
	}
	return f.bySvc, nil
}

func TestChanged(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	c, err := catalog.Load(filepath.Join(filepath.Dir(file), "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	ctr := func(project, svc, hash string) docker.Container {
		return docker.Container{Name: project + "-" + svc + "-1", Image: "x", State: "running", Running: true, Labels: map[string]string{
			"com.docker.compose.project": project, "com.docker.compose.service": svc, docker.ConfigHashLabel: hash}}
	}
	containers := []docker.Container{
		ctr("homelab_security", "ntfy", "old"),
		ctr("homelab_security", "vaultwarden", "same"),
		ctr("homelab_security", "uptime-kuma", ""), // made before the label, or by hand
		ctr("someone_else", "crowdsec", "other"),   // not the homelab's project
	}
	f := &fakeHasher{bySvc: map[string]string{"ntfy": "new", "vaultwarden": "same", "uptime-kuma": "x", "crowdsec": "y"}}
	env := filepath.Join(t.TempDir(), ".env")
	got := Changed(context.Background(), c, f, env, containers)
	if len(got) != 1 || !got["ntfy"] {
		t.Errorf("changed = %v", got)
	}
	if f.asked != 1 {
		t.Errorf("asked Compose %d times for one project", f.asked)
	}
	Changed(context.Background(), c, f, env, containers)
	if f.asked != 1 {
		t.Error("asked again with the files unchanged")
	}
	// The same compose file with another .env (another homelab folder) is asked for afresh.
	Changed(context.Background(), c, f, filepath.Join(t.TempDir(), ".env"), containers)
	if f.asked != 2 {
		t.Errorf("asked Compose %d times in all: another .env got the first one's hashes", f.asked)
	}
	st := Status{Apps: []AppStatus{{ID: "ntfy"}, {ID: "vaultwarden"}}}
	st.MarkChanged(got)
	if !st.Apps[0].SettingsChanged || st.Apps[1].SettingsChanged {
		t.Errorf("marked %+v", st.Apps)
	}
}

func TestChangedWithoutCompose(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	c, err := catalog.Load(filepath.Join(filepath.Dir(file), "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	containers := []docker.Container{{Name: "n", Image: "x", State: "running", Running: true, Labels: map[string]string{
		"com.docker.compose.project": "homelab_media", "com.docker.compose.service": "navidrome", docker.ConfigHashLabel: "h"}}}
	if got := Changed(context.Background(), c, &fakeHasher{failed: true}, filepath.Join(t.TempDir(), ".env"), containers); len(got) != 0 {
		t.Errorf("a project Compose could not read: %v", got)
	}
}

// A container of the project made again (Gluetun after an update, and the
// apps in its network with it) asks Compose afresh: a service in another's
// network is hashed with that container's ID, so hashes kept from before
// said qBittorrent's settings had changed while `homelab fix`, asking
// afresh, found nothing to fix (the owner's Mac, Dec 19).
func TestChangedAsksAgainWhenAContainerIsMadeAgain(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	c, err := catalog.Load(filepath.Join(filepath.Dir(file), "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	ctr := func(id, svc, hash string) docker.Container {
		return docker.Container{ID: id, Name: "homelab_security-" + svc + "-1", Image: "x", State: "running", Running: true, Labels: map[string]string{
			"com.docker.compose.project": "homelab_security", "com.docker.compose.service": svc, docker.ConfigHashLabel: hash}}
	}
	env := filepath.Join(t.TempDir(), ".env")
	f := &fakeHasher{bySvc: map[string]string{"ntfy": "with-old-id"}}
	before := []docker.Container{ctr("a1", "ntfy", "with-old-id"), ctr("b1", "vaultwarden", "")}
	if got := Changed(context.Background(), c, f, env, before); len(got) != 0 {
		t.Fatalf("changed before = %v", got)
	}
	// Made again: new IDs, and Compose now gives the hash with the new one.
	f.bySvc = map[string]string{"ntfy": "with-new-id"}
	after := []docker.Container{ctr("a2", "ntfy", "with-new-id"), ctr("b2", "vaultwarden", "")}
	if got := Changed(context.Background(), c, f, env, after); len(got) != 0 {
		t.Errorf("changed after its containers were made again = %v: the hashes kept from before were used", got)
	}
	if f.asked != 2 {
		t.Errorf("asked Compose %d times, want 2", f.asked)
	}
	// The same containers again: the kept hashes, Compose not asked.
	Changed(context.Background(), c, f, env, after)
	if f.asked != 2 {
		t.Errorf("asked Compose again with nothing changed (%d)", f.asked)
	}
}
