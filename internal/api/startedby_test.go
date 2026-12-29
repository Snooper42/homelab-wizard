package api

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/started"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

func TestStartedBy(t *testing.T) {
	at := time.Date(2026, 11, 4, 3, 15, 0, 0, time.UTC)
	why := started.Record{"immich": {At: at.Add(30 * time.Second), Why: started.Battery}}
	hist := updates.History{Apps: map[string]*updates.Record{"sonarr": {Updated: at.Add(10 * time.Minute)}, "radarr": {Updated: at.Add(-3 * time.Hour)}}}
	for _, tc := range []struct {
		name, id string
		c        docker.Container
		want     string
	}{
		{"the homelab noted it", "immich", docker.Container{StartedAt: at, Restarts: 2}, started.Battery},
		{"noted, but it started again since: Docker, after it stopped on its own", "immich", docker.Container{StartedAt: at.Add(2 * time.Hour), Restarts: 2}, DockerRestart},
		{"an update noticed just after it started", "sonarr", docker.Container{StartedAt: at}, Updated},
		{"an update long before this start", "radarr", docker.Container{StartedAt: at}, ""},
		{"nothing says", "vikunja", docker.Container{StartedAt: at}, ""},
		{"no start time", "sonarr", docker.Container{}, ""},
	} {
		if got := startedBy(why, hist, tc.id, tc.c); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A running download app says what it is up for; one at rest, or another app, says nothing.
func TestStatusSaysWhatADownloadAppIsUpFor(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	c, err := catalog.Load(filepath.Join(filepath.Dir(file), "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	c.Root = t.TempDir()
	ctr := func(id, project, state string) docker.Container {
		return docker.Container{Name: project + "-" + id + "-1", State: state, Running: state == "running", Labels: map[string]string{"com.docker.compose.project": project, "com.docker.compose.service": id}}
	}
	says := func(rec media.Record) map[string]string {
		if err := rec.Save(c.Root); err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, a := range StatusRemembered(context.Background(), c, []docker.Container{ctr("radarr", "homelab_media_automation", "running"), ctr("sonarr", "homelab_media_automation", "exited"), ctr("navidrome", "homelab_media", "running")}, nil, false).Apps {
			if a.UpFor != "" {
				out[a.ID] = a.UpFor
			}
		}
		return out
	}
	if got := says(media.Record{ArrWhy: media.UpRequest}); len(got) != 1 || got["radarr"] != media.UpRequest {
		t.Errorf("up for %v", got)
	}
	if got := says(media.Record{ArrWhy: media.UpRequest, ArrResting: true}); len(got) != 0 {
		t.Errorf("at rest, yet up for %v", got)
	}
}
