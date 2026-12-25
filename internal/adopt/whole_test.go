package adopt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

func whole(t *testing.T) *catalog.Catalog {
	t.Helper()
	c, err := catalog.Load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestADatabaseIsFoundByWhatItIs(t *testing.T) {
	c := whole(t)
	db, _ := c.Get("immich-database")
	ctr := func(name, image, project string) docker.Container {
		return docker.Container{Name: name, Image: image, Labels: map[string]string{"com.docker.compose.project": project}}
	}
	main := ctr("photos-app", "ghcr.io/immich-app/immich-server:v2", "photos")
	ours := func(p string) bool { return strings.HasPrefix(p, "homelab_") }
	pg := ctr("photos-pg", "tensorchord/pgvecto-rs:pg14-v0.2.0", "photos")
	other := ctr("wiki-pg", "postgres:14", "wiki")
	if got, ok := Helper(db, main, []docker.Container{main, other, pg, ctr("photos-exp", "prometheuscommunity/postgres-exporter", "photos")}, ours); !ok || got.Name != "photos-pg" {
		t.Errorf("got %q %v", got.Name, ok)
	}
	if got, ok := Helper(db, main, []docker.Container{pg, ctr("photos-pg2", "postgres:14", "photos")}, ours); ok {
		t.Errorf("two of them, and it took %s", got.Name)
	}
	if _, ok := Helper(db, main, []docker.Container{other, ctr("immich-database", "postgres:14", "homelab_immich")}, ours); ok {
		t.Error("it took another project's")
	}
	if redis, _ := c.Get("immich-redis"); !Database(db) || Database(redis) {
		t.Error("a cache isn't data, a database is")
	}
}

func TestPostgresVersionsItCannotTellAreRefused(t *testing.T) {
	const ours = "ghcr.io/immich-app/postgres:14-vectorchord0.4.3"
	for old, ok := range map[string]bool{"tensorchord/pgvecto-rs:pg14-v0.2.0": true, "postgres:14-alpine": true, "postgres:16": false, "postgres:latest": false, "postgres": false} {
		if err := samePostgres(ours, old); (err == nil) != ok {
			t.Errorf("%s: %v", old, err)
		}
	}
}

func TestAnOlderDatabaseKeepsItsVersion(t *testing.T) {
	c := whole(t)
	db, _ := c.Get("docmost-db")
	s, err := Plan(c, db, Old{Image: "postgres:15-alpine", Env: map[string]string{"PGDATA": "/var/lib/postgresql/data"}}, nil, nil, "/")
	if err != nil || s.Settings["DOCMOST_DB_VERSION"] != "15" || len(s.Left(nil, "/")) != 0 {
		t.Errorf("%v %v %v", s.Settings, s.Left(nil, "/"), err)
	}
	for _, image := range []string{"postgres:9.6", "postgres:latest"} {
		if _, err := Plan(c, db, Old{Image: image}, nil, nil, "/"); err == nil {
			t.Errorf("%s went through", image)
		}
	}
	s, _ = Plan(c, db, Old{Image: "postgres:17", Env: map[string]string{"PGDATA": "/pg/mine"}}, nil, nil, "/")
	if got := s.Left(nil, "/"); len(got) != 1 || !strings.Contains(got[0], "/pg/mine") {
		t.Errorf("a folder of its own: %v", got)
	}
	immich, _ := c.Get("immich-database") // its version isn't a setting
	if _, err := Plan(c, immich, Old{Image: "postgres:16"}, nil, nil, "/"); err == nil {
		t.Error("Immich's went across versions")
	}
}

func TestLeftSaysWhatWouldNotComeAlong(t *testing.T) {
	c := whole(t)
	media := t.TempDir()
	env := map[string]string{"MEDIA_ROOT": media}
	left := func(id string, old Old) string {
		t.Helper()
		a, ok := c.Get(id)
		if !ok {
			t.Fatal(id)
		}
		s, err := Plan(c, a, old, env, nil, "/home/me")
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(s.Left(env, "/home/me"), "; ")
	}
	bind := func(from, to string) Mount { return Mount{Type: "bind", Source: from, Destination: to} }
	junk := Mount{Type: "volume", Name: strings.Repeat("ab", 32), Destination: "/somewhere"}
	whole := Old{Mounts: []Mount{bind("/srv/vw", "/data"), bind("/etc/timezone", "/etc/timezone"), junk}, Env: map[string]string{"SIGNUPS_ALLOWED": "true"}}
	if got := left("vaultwarden", whole); got != "" {
		t.Errorf("it comes whole, but: %s", got)
	}
	whole.Env = map[string]string{"DATABASE_URL": "postgresql://me:hunter2@db/vw"}
	if got := left("vaultwarden", whole); !strings.Contains(got, "a database of its own (DATABASE_URL)") || strings.Contains(got, "hunter2") {
		t.Errorf("a database elsewhere: %s", got)
	}
	if got := left("docmost-db", Old{Env: map[string]string{"POSTGRES_USER": "wiki", "POSTGRES_DB": "docmost"}}); got != "its database is named differently (POSTGRES_USER)" {
		t.Errorf("another user: %s", got)
	}
	// The media drive, where Settings says and where it doesn't.
	sonarr, _ := c.Get("sonarr")
	for _, v := range sonarr.Volumes {
		r, err := v.Resolve(func(k string) (string, bool) { x, ok := env[k]; return x, ok }, sonarr.File.Dir, "/home/me")
		if err != nil || !r.Bind || !strings.HasPrefix(r.Source, media) {
			continue
		}
		_ = os.MkdirAll(r.Source, 0o755)
		if got := left("sonarr", Old{Mounts: []Mount{bind(r.Source, v.Target)}}); got != "" {
			t.Errorf("the same folder: %s", got)
		}
		if got := left("sonarr", Old{Mounts: []Mount{bind("/mnt/other", v.Target)}}); !strings.Contains(got, "is /mnt/other, but Settings says") {
			t.Errorf("another folder: %s", got)
		}
		return
	}
	t.Error("Sonarr has no media folder to try")
}
