package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/host"
)

// DEV-12: every step is in one of Setup's three stages: readying this
// machine, connecting the phones, then the optional ones. The alerts and the
// password manager go to Home's card instead of the first run, and a backup
// step joins them once the first week is over and it is still not done.
func TestStages(t *testing.T) {
	env := map[string]string{"HOMELAB_DOMAIN": "example.com"}
	run := func(since time.Time) map[string]Step {
		out := map[string]Step{}
		for _, s := range Steps(context.Background(), Inputs{Env: env, Host: host.For("darwin"), Probe: fakeProbe{}, Since: since}) {
			if s.Stage < StageMachine || s.Stage > StageMore {
				t.Errorf("%s is in stage %d", s.ID, s.Stage)
			}
			out[s.ID] = s
		}
		return out
	}
	steps := run(time.Now().Add(-time.Hour)) // in the first week
	for id, want := range map[string]int{"runtime": 1, "started": 1, "domain": 1, "jobs": 1, "address": 2, "devices": 2,
		"vaultwarden": 3, "twofactor": 3, "tunnel": 3, "backups": 3, "duplicati": 3, "alerts": 3, "heartbeat": 3} {
		s, ok := steps[id]
		if !ok {
			t.Errorf("no %s step", id)
			continue
		}
		if s.Stage != want {
			t.Errorf("%s is in stage %d, want %d", id, s.Stage, want)
		}
	}
	for id, s := range steps {
		if s.Home != (id == "alerts" || id == "password-manager") {
			t.Errorf("in the first week, %s on Home's card: %v", id, s.Home)
		}
	}
	// After the first week, the backups not done join the card too.
	steps = run(time.Now().Add(-8 * 24 * time.Hour))
	if !steps["backups"].Home || steps["backups"].State == "done" {
		t.Errorf("a backup not done after a week is not on Home's card: %+v", steps["backups"])
	}
	if steps["runtime"].Home || steps["devices"].Home {
		t.Error("a step of the first two stages on Home's card")
	}
}

// A step no one placed counts as readying this machine, so it is never
// left out of what must be done.
func TestStagedDefault(t *testing.T) {
	s := staged([]Step{{ID: "something-new", State: "todo"}, {ID: "kopia", State: "done"}, {ID: "password-manager", State: "todo"}}, false, nil)
	if s[0].Stage != StageMachine || s[0].Home {
		t.Errorf("a new step: %+v", s[0])
	}
	if s[1].Stage != StageMore || s[1].Home {
		t.Errorf("a done backup step stays off Home's card: %+v", s[1])
	}
	if s[2].Stage != StageMore || !s[2].Home {
		t.Errorf("the password manager goes to Home's card, optional: %+v", s[2])
	}
}

// An optional step marked not needed: kept in data/setup.json, never .env; not counted, off Home's card; a step Setup
// needs can't be, and a done one isn't shown as skipped.
func TestSkipOptionalStep(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("TUNNEL_TOKEN=\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Skip(root, "runtime", true); !errors.Is(err, ErrNotOptional) {
		t.Fatalf("a needed step skipped: %v", err)
	}
	if err := Skip(root, "unknown-step", true); !errors.Is(err, ErrNotOptional) {
		t.Fatalf("an unknown step skipped: %v", err)
	}
	for _, id := range []string{"tunnel", "alerts", "backups"} {
		if err := Skip(root, id, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := Skip(root, "backups", false); err != nil {
		t.Fatal(err)
	}
	got := LoadSkipped(root)
	if !got["tunnel"] || !got["alerts"] || got["backups"] || len(got) != 2 {
		t.Fatalf("skipped = %v", got)
	}
	if env, _ := os.ReadFile(filepath.Join(root, ".env")); string(env) != "TUNNEL_TOKEN=\n" {
		t.Fatalf(".env changed: %q", env)
	}
	// Windows keeps no Unix mode; there the file need only exist, as the other 0600 files' tests have it.
	if fi, err := os.Stat(filepath.Join(root, "data", "setup.json")); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("data/setup.json: %v %v", fi, err)
	}
	steps := staged([]Step{{ID: "tunnel", State: "todo"}, {ID: "alerts", State: "todo"}, {ID: "kopia", State: "done"}, {ID: "runtime", State: "todo"}}, false,
		map[string]bool{"tunnel": true, "alerts": true, "kopia": true, "runtime": true})
	want := map[string]bool{"tunnel": true, "alerts": true}
	for _, s := range steps {
		if s.Skipped != want[s.ID] {
			t.Errorf("%s skipped = %v", s.ID, s.Skipped)
		}
		if s.ID == "alerts" && s.Home {
			t.Error("a step marked not needed is still on Home's card")
		}
		if s.ID == "tunnel" && s.State != "todo" {
			t.Errorf("skipping changed the tunnel's state to %s", s.State)
		}
	}
}

// The tunnel's step asks one thing at a time: Cloudflare's dashboard while there is no token, then Start the tunnel.
func TestTunnelOneThingAtATime(t *testing.T) {
	st := &api.Status{Apps: []api.AppStatus{{ID: "vaultwarden", State: "running"}}}
	for _, token := range []string{"", "eyJhIjoiYWNjdCJ9"} {
		env := map[string]string{"HOMELAB_DOMAIN": "example.com", "TUNNEL_TOKEN": token}
		var got *Step
		steps := Steps(context.Background(), Inputs{Env: env, Host: host.For("darwin"), Probe: fakeProbe{}, Status: st, Done: map[string]bool{"vaultwarden": true}})
		for i := range steps {
			if steps[i].ID == "tunnel" {
				got = &steps[i]
			}
		}
		if got == nil {
			t.Fatal("no tunnel step")
		}
		if token == "" && (got.Open == "" || len(got.Run) > 0) {
			t.Errorf("no token: open %q, run %v", got.Open, got.Run)
		}
		if token != "" && (got.Open != "" || got.RunLabel != "Start the tunnel") {
			t.Errorf("a token: open %q, run %q", got.Open, got.RunLabel)
		}
		if len(got.Settings) != 1 || got.Settings[0] != "TUNNEL_TOKEN" {
			t.Errorf("settings %v", got.Settings)
		}
	}
}
