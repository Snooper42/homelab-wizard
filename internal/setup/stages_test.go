package setup

import (
	"context"
	"testing"
	"time"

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
	s := staged([]Step{{ID: "something-new", State: "todo"}, {ID: "kopia", State: "done"}, {ID: "password-manager", State: "todo"}}, false)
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
