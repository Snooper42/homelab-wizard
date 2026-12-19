package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/releases"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

func TestUpdatesNotes(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:v2.32.0", Running: true, Project: "homelab_security", Service: "ntfy"}})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/binwiederhier/ntfy/releases" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"tag_name": "v2.33.0", "html_url": "https://github.com/binwiederhier/ntfy/releases/tag/v2.33.0", "body": "## Features\r\n* Templates for **webhooks**"},
			{"tag_name": "v2.32.0"},
		})
	}))
	defer srv.Close()
	releases.API = srv.URL
	defer func() { releases.API = "http://127.0.0.1:1" }()

	root, _ := clitest.RepoCopy(t)
	out := &bytes.Buffer{}
	h, err := newHomelab(&ui.UI{Out: out}, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.careCmd().Updates(context.Background(), []string{"notes", "ntfy"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ntfy: v2.32.0 → v2.33.0", "Features\n  - Templates for webhooks", "releases/tag/v2.33.0", "All releases: https://github.com/binwiederhier/ntfy/releases"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	out.Reset()
	h.whatsNew(context.Background(), []string{"ntfy", "memos"})
	if got := out.String(); !strings.Contains(got, "ntfy: v2.32.0 → v2.33.0") || strings.Contains(got, "Memos") {
		t.Errorf("whatsNew:\n%s", got)
	}
	if err := h.careCmd().Updates(context.Background(), []string{"notes", "memos"}); err == nil || !strings.Contains(err.Error(), "not running") {
		t.Errorf("an app that is not running: %v", err)
	}
}

// Update apps' sheet reads homelab update --all --json (api.UpdatePlan): one entry per app it would update, with
// what its releases say (ntfy has a newer one, Paperless's releases don't answer here), the held apps apart, and
// nothing pulled.
func TestUpdatePlanJSON(t *testing.T) {
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:v2.32.0", ImageID: "sha256:n1", Running: true, Project: "homelab_security", Service: "ntfy"},
		{Name: "paperless", Image: "ghcr.io/paperless-ngx/paperless-ngx:latest", ImageID: "sha256:p1", Running: true, Project: "homelab_paperless", Service: "paperless"},
		{Name: "paperless-db", Image: "postgres:16", ImageID: "sha256:d1", Running: true, Project: "homelab_paperless", Service: "paperless-db"},
		sonarr("sha256:s1", ""),
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/binwiederhier/ntfy/releases" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{{"tag_name": "v2.34.0"}, {"tag_name": "v2.33.0"}, {"tag_name": "v2.32.0"}})
	}))
	defer srv.Close()
	releases.API = srv.URL
	defer func() { releases.API = "http://127.0.0.1:1" }()
	root, _ := clitest.RepoCopy(t)
	env, _ := envfile.Load(filepath.Join(root, ".env"))
	env.Set(updates.HeldKey, "sonarr")
	if err := env.Save(); err != nil {
		t.Fatal(err)
	}

	out, code := homelabCmd(t, root, "", "--json", "update", "--all")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	var plan *api.UpdatePlan
	for _, line := range strings.Split(out, "\n") {
		var l struct {
			Type string         `json:"type"`
			Data api.UpdatePlan `json:"data"`
		}
		if json.Unmarshal([]byte(line), &l) == nil && l.Type == "update-plan" {
			plan = &l.Data
		}
	}
	if plan == nil {
		t.Fatalf("no update-plan line:\n%s", out)
	}
	byID := map[string]api.UpdateApp{}
	for _, a := range plan.Apps {
		byID[a.ID] = a
	}
	if n := byID["ntfy"]; n.Name != "ntfy" || n.News != "new" || n.Running != "v2.32.0" || n.Newest != "v2.34.0" || n.Releases != 2 {
		t.Errorf("ntfy: %+v", n)
	}
	if p, ok := byID["paperless"]; !ok || p.News != "" || p.Name != "Paperless-ngx" {
		t.Errorf("Paperless, whose releases didn't answer, is listed with nothing known: %+v (listed %v)", p, ok)
	}
	if _, ok := byID["paperless-db"]; ok {
		t.Error("the database is not an app update --all updates")
	}
	if _, ok := byID["sonarr"]; ok || len(plan.Held) != 1 || plan.Held[0].ID != "sonarr" || plan.Held[0].Name != "Sonarr" {
		t.Errorf("held Sonarr apart: apps %v, held %+v", plan.Apps, plan.Held)
	}
	if strings.Contains(out, "These ") || strings.Contains(clitest.ReadCalls(t, calls), " pull ") {
		t.Errorf("the plan as data only, nothing pulled:\n%s\n%s", out, clitest.ReadCalls(t, calls))
	}
}
