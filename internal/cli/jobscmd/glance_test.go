package jobscmd

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestLooksInARow(t *testing.T) {
	at := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	bad, good := []health.Result{{Name: "a", Err: errors.New("no answer")}}, []health.Result{{Name: "a", Status: 200}}
	var l looks
	say := func(n int, r []health.Result) (int, int) {
		down, back := l.step(r, at.Add(time.Duration(n)*time.Minute))
		return len(down), len(back)
	}
	for n, c := range []struct {
		r          []health.Result
		down, back int
	}{{bad, 0, 0}, {bad, 0, 0}, {good, 0, 0}, {bad, 0, 0}, {bad, 0, 0}, {bad, 1, 0}, {good, 0, 0}, {good, 0, 1}, {bad, 0, 0}, {nil, 0, 0}, {bad, 0, 0}, {bad, 0, 0}} {
		if down, back := say(n, c.r); down != c.down || back != c.back {
			t.Errorf("look %d: %d down, %d back", n, down, back)
		}
	}
	// After a night asleep it starts over: the network is often a minute late.
	if down, _ := say(600, bad); down != 0 {
		t.Error("counted the look before the night")
	}
}

// An app that goes unwell is alerted about on the third look, restarted by
// none, and said to be back.
func TestGlanceAlertsAndRestartsNothing(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	app := func(state string) []docker.FakeContainer {
		return []docker.FakeContainer{{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server", Running: true, Health: state, Project: "homelab_security", Service: "vaultwarden"}}
	}
	at := time.Now()
	// What only the watchdog looks at stays as it is.
	if err := health.UpdateState(health.StatePath(root), func(s *health.State) { s.Failing["disk"] = at }); err != nil {
		t.Fatal(err)
	}
	history.RecordAlert(root, history.Alert{At: at, Title: "Homelab: something is down", Body: "disk: low", Checks: []string{"disk"}})
	var l looks
	n := 0
	look := func(state string) health.State {
		t.Helper()
		log := clitest.FakeDocker(t, app(state))
		n++
		h.glance(t.Context(), &l, at.Add(time.Duration(n)*time.Minute))
		if c, _ := os.ReadFile(log); strings.Contains(string(c), "restart") || strings.Contains(string(c), " up ") {
			t.Errorf("look %d changed something: %s", n, c)
		}
		return health.LoadState(health.StatePath(root))
	}
	for range 2 {
		if s := look("unhealthy"); s.Confirmed("vaultwarden") {
			t.Fatal("said before the third look")
		}
	}
	if s := look("unhealthy"); !s.Confirmed("vaultwarden") || s.Settled("vaultwarden") || !s.LastRun.IsZero() {
		t.Fatalf("third look: %+v", s)
	}
	look("healthy")
	if s := look("healthy"); s.Confirmed("vaultwarden") {
		t.Error("still down after two good looks")
	}
	alerts, err := history.AlertsIn(root, 20)
	if err != nil {
		t.Fatal(err)
	}
	var bodies []string
	for _, a := range alerts {
		if a.Body == "disk: low" && a.ClearedAt != nil {
			t.Error("cleared an alert about a check it doesn't make")
		}
		bodies = append(bodies, a.Body)
	}
	if !slices.ContainsFunc(bodies, func(b string) bool { return strings.Contains(b, "container unhealthy") }) || !slices.ContainsFunc(bodies, func(b string) bool { return strings.Contains(b, "vaultwarden answering again") }) {
		t.Errorf("alerts: %q", bodies)
	}
}
