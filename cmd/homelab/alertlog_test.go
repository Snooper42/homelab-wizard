package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/servecmd"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// Every alert is kept in the computer's record (internal/history), phone
// alerts set up or not; one that can carry money is kept only as its
// plain line, never its amount.
func TestAlertIsKept(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "NTFY_PUBLISH_TOKEN=")
	h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: io.Discard}, Catalog: clitest.CatalogOf(t)}}
	ctx := context.Background()
	h.Alert(ctx, "watchtower", notify.Message{Title: "Homelab: Radarr rolled back", Body: "It runs the version from before.", Priority: 4})
	h.Alert(ctx, cli.DigestTopic, servecmd.ReminderAlert(finance.Reminder{Title: "2 payments due tomorrow, $1,234.56", Body: "Rent, Car."}))
	h.Alert(ctx, cli.DigestTopic, jobscmd.WeeklyAlert(h.jobsCmd(), "This week: $9,876.54 out", "Spent $9,876.54"))
	got, err := history.AlertsIn(root, 0)
	if err != nil || len(got) != 3 {
		t.Fatalf("three kept without ntfy's token: %+v %v", got, err)
	}
	if got[2].Topic != "watchtower" || got[2].Title != "Homelab: Radarr rolled back" || got[2].Priority != 4 {
		t.Fatalf("the rollback: %+v", got[2])
	}
	if got[1].Title != "A Finances reminder" || got[1].Body != "" || got[0].Title != "The weekly summary" || got[0].Body != "" {
		t.Fatalf("Finances' reminder and the weekly summary, by their plain lines: %+v %+v", got[1], got[0])
	}
	for _, name := range []string{"homelab.db", "homelab.db-wal"} {
		data, _ := os.ReadFile(filepath.Join(root, "data", name))
		for _, money := range []string{"1,234.56", "9,876.54", "Rent, Car"} {
			if bytes.Contains(data, []byte(money)) {
				t.Errorf("%s holds %q", name, money)
			}
		}
	}
}

// ntfy restarting as an app goes down: the watchdog says that once, so the
// phone hears it from the next run, and before what came after it.
func TestAnAlertNtfyMissedReachesThePhone(t *testing.T) {
	quietDesktop(t)
	clitest.FakeDocker(t, vaultwarden("unhealthy"))
	down := true
	var heard []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if r.Method == http.MethodPost {
			heard = append(heard, r.Header.Get("Title"))
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	root, _ := clitest.RepoCopy(t, "NTFY_PORT="+u.Port(), "NTFY_PUBLISH_TOKEN=tk_pub", "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "AUTO_HEAL=false", "QUIET_HOURS=off")
	for range 2 { // confirmed on its second failing run
		homelabCmd(t, root, "", "watchdog")
	}
	down = false
	clitest.FakeDocker(t, vaultwarden("healthy"))
	homelabCmd(t, root, "", "watchdog", "--now")
	if slices.Contains(heard, core.DownTitle) {
		t.Errorf("Check now sent it: %q", heard)
	}
	homelabCmd(t, root, "", "watchdog")
	if i := slices.Index(heard, core.DownTitle); i < 0 {
		t.Fatalf("the phone never heard it: %q", heard)
	}
	n := len(heard)
	homelabCmd(t, root, "", "watchdog")
	if slices.Contains(heard[n:], core.DownTitle) {
		t.Errorf("heard twice: %q", heard)
	}
}

// The watchdog's down alert is kept with the checks it's about, and is
// marked cleared once none of them fails.
func TestWatchdogAlertKeptAndCleared(t *testing.T) {
	saved := cli.DesktopNotify
	cli.DesktopNotify = func(context.Context, string, string) error { return nil }
	t.Cleanup(func() { cli.DesktopNotify = saved })
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "unhealthy", Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "AUTO_HEAL=false")
	for range 3 { // a failure is confirmed on a later check
		homelabCmd(t, root, "", "watchdog")
	}
	got, _ := history.AlertsIn(root, 0)
	i := slices.IndexFunc(got, func(a history.Alert) bool { return slices.Contains(a.Checks, "vaultwarden") })
	if i < 0 || got[i].ClearedAt != nil || got[i].Topic != "tunnel-watchdog" {
		t.Fatalf("the down alert with its checks, open: %+v", got)
	}
	h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: io.Discard}, Catalog: clitest.CatalogOf(t)}}
	results := []health.Result{{Name: "vaultwarden", Status: 200}}
	for _, c := range got[i].Checks {
		if c != "vaultwarden" {
			results = append(results, health.Result{Name: c, Err: errors.New("down")})
		}
	}
	h.jobsCmd().ClearAlerts(results, time.Now())
	if again, _ := history.AlertsIn(root, 0); again[i].ClearedAt != nil && len(results) > 1 {
		t.Fatalf("cleared while its other checks still fail: %+v", again[i])
	}
	h.jobsCmd().ClearAlerts([]health.Result{{Name: "vaultwarden", Status: 200}}, time.Now())
	if again, _ := history.AlertsIn(root, 0); again[i].ClearedAt == nil {
		t.Fatalf("not cleared once none fails: %+v", again[i])
	}
}

// The whole homelab stopped is the one thing that must be said, and ntfy stopped with it: the alert shows on this
// machine once it is confirmed, once, and reaches ntfy when it is back, followed by the recovery. A Docker that is
// open and never answers holds nothing up, and says so; one homelab quit stopped is no news.
func TestDockerDownIsSaid(t *testing.T) {
	savedDesktop, savedWait := cli.DesktopNotify, docker.AnswerWait
	t.Cleanup(func() { cli.DesktopNotify, docker.AnswerWait = savedDesktop, savedWait })
	var shown []string
	cli.DesktopNotify = func(_ context.Context, title, body string) error {
		shown = append(shown, title+"\n"+body)
		return nil
	}
	var up bool
	var heard []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up {
			w.WriteHeader(http.StatusBadGateway)
		} else if r.Method == http.MethodPost {
			heard = append(heard, r.Header.Get("Title"))
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	name := host.Current().Runtime
	for _, c := range []struct{ file, body, want string }{
		{"down", "", name + " is not running, so no app works"},
		{"frozen", "info", name + " doesn't answer, so no app works"},
		{"frozen", "ps", name + " doesn't answer, so no app works"},
	} {
		t.Run(c.file+c.body, func(t *testing.T) {
			shown, heard, up = nil, nil, false
			docker.AnswerWait = time.Second
			clitest.FakeDocker(t, vaultwarden("healthy"))
			flag := filepath.Join(os.Getenv(clitest.FakeBinDir), c.file)
			if err := os.WriteFile(flag, []byte(c.body), 0o644); err != nil {
				t.Fatal(err)
			}
			root, _ := clitest.RepoCopy(t, "NTFY_PORT="+u.Port(), "NTFY_PUBLISH_TOKEN=tk_pub", "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "QUIET_HOURS=off")
			quit := filepath.Join(root, "scripts", "logs", "stopped.json")
			said := func() (n int) {
				for _, s := range shown {
					if strings.Contains(s, c.want) {
						n++
					}
				}
				return n
			}
			homelabCmd(t, root, "", "watchdog")
			if said() != 0 {
				t.Fatalf("said at the first miss: %q", shown)
			}
			for range 2 {
				homelabCmd(t, root, "", "watchdog")
			}
			if said() != 1 {
				t.Fatalf("said %d times, want once: %q", said(), shown)
			}
			if err := os.Remove(flag); err != nil {
				t.Fatal(err)
			}
			up, docker.AnswerWait = true, time.Minute
			homelabCmd(t, root, "", "watchdog")
			if down, back := slices.Index(heard, core.DownTitle), slices.Index(heard, "Homelab: recovered"); down < 0 || back < down {
				t.Errorf("the phone, once ntfy is back: %q", heard)
			}
			got, _ := history.AlertsIn(root, 0)
			if i := slices.IndexFunc(got, func(a history.Alert) bool { return slices.Contains(a.Checks, "docker engine") }); i < 0 || got[i].Priority != notify.Serious {
				t.Errorf("kept, as serious: %+v", got)
			}
			if c.file != "down" {
				return
			}
			// Quit on purpose.
			shown = nil
			for _, f := range []string{flag, quit} {
				if err := os.WriteFile(f, []byte(c.body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 {
				homelabCmd(t, root, "", "watchdog")
			}
			if said() != 0 {
				t.Errorf("said after homelab quit: %q", shown)
			}
		})
	}
}

// A phone reads the record with AlertLog: a read, the household's; a
// snooze from a phone says which phone, and a wall screen isn't shown who.
func TestAlertLogFromAPhone(t *testing.T) {
	clitest.FakeDocker(t, nil)
	t.Setenv(asCLI, "1")
	root, _ := clitest.RepoCopy(t, "DUPLICATI_PASSWORD=quinceS3cretValue9")
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	history.RecordAlert(root, history.Alert{Topic: "tunnel-watchdog", Title: "Homelab: something is down", Body: "jellyfin: not answering (login quinceS3cretValue9 refused)", Checks: []string{"jellyfin"}})
	m := h.serveCmd().PhoneMethods()["AlertLog"]
	if m.Call == nil || m.Change || m.Member {
		t.Fatalf("AlertLog is a read, the owner's phones' only: %+v", m)
	}
	phone := companion.WithCaller(context.Background(), companion.Device{ID: "a1", Name: "Sam's iPhone", CanChange: true})
	failing(t, root, "jellyfin")
	if _, _, err := h.serveCmd().PhoneMethods()["SnoozeCheck"].Call(phone, []json.RawMessage{json.RawMessage(`"jellyfin"`), json.RawMessage(`1`)}); err != nil {
		t.Fatal(err)
	}
	v, _, err := m.Call(phone, nil)
	list, _ := v.([]history.Alert)
	if err != nil || len(list) != 1 || list[0].SnoozedBy != "Sam's iPhone" || list[0].SnoozedUntil == nil {
		t.Fatalf("the alert, snoozed by the phone: %+v %v", list, err)
	}
	if strings.Contains(list[0].Body, "quinceS3cretValue9") || !strings.Contains(list[0].Body, "jellyfin: not answering") {
		t.Fatalf("a secret of .env reached the phone: %q", list[0].Body)
	}
	wall := companion.WithCaller(context.Background(), companion.Device{ID: "w1", Name: "Hall screen", Kiosk: true})
	v, _, _ = m.Call(wall, nil)
	if list, _ := v.([]history.Alert); len(list) != 1 || list[0].SnoozedBy != "" || list[0].SnoozedUntil == nil {
		t.Fatalf("a wall screen sees it snoozed, not by whom: %+v", list)
	}
}
