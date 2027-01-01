package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/battery"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/mediacmd"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/secondcopy"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestWatchdogChecksEveryApp(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "unhealthy", Project: "homelab_security", Service: "vaultwarden"},
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "ntfy"},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, code := homelabCmd(t, root, "", "watchdog")
	if code == 0 {
		t.Fatalf("watchdog passed with failures:\n%s", out)
	}
	for _, want := range []string{"vaultwarden: container unhealthy", "nginx-proxy-manager: not running", "✓ ntfy"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"watchtower", "cloudflared", "sonarr", "moneymatter-db"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("%s should not be checked:\n%s", unwanted, out)
		}
	}
}

// The apps without a container are checked too, by whether they answer: the phone
// companion's page offers "Tell me if it stops", and nothing looked. One that
// didn't run this week (the jobs never turned on) is left alone.
func TestWatchdogChecksAppsWithoutAContainer(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	if l, err := net.Listen("tcp", "127.0.0.1:8099"); err != nil {
		t.Skip("something answers at the companion's port here")
	} else {
		l.Close()
	}
	if out, _ := homelabCmd(t, root, "", "watchdog"); strings.Contains(out, "homelab-companion") {
		t.Errorf("one that never ran is checked:\n%s", out)
	}
	if err := health.UpdateState(health.StatePath(root), func(s *health.State) {
		if s.Days == nil {
			s.Days = map[string]map[string][2]int{}
		}
		s.Days["homelab-companion"] = map[string][2]int{time.Now().Format("2006-01-02"): {3, 3}}
	}); err != nil {
		t.Fatal(err)
	}
	if out, _ := homelabCmd(t, root, "", "watchdog"); !strings.Contains(out, "homelab-companion: not running") {
		t.Errorf("it stopped, and nothing says so:\n%s", out)
	}
	l, err := net.Listen("tcp", "127.0.0.1:8099")
	if err != nil {
		t.Fatal(err)
	}
	answers := &http.Server{Handler: http.NotFoundHandler(), ReadHeaderTimeout: time.Second}
	go func() { _ = answers.Serve(l) }()
	defer answers.Close()
	if out, _ := homelabCmd(t, root, "", "watchdog"); !strings.Contains(out, "✓ homelab-companion") {
		t.Errorf("it answers, and isn't checked:\n%s", out)
	}
}

// An app that stopped by itself (out of memory here) is a failing check,
// with why, so the household hears of it and Status's watchdog line counts
// it; before, every stopped app was skipped as stopped by hand. It is not
// restarted. One stopped cleanly, or stopped on purpose, is still left.
func TestWatchdogSaysWhenAnAppStoppedByItself(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Project: "homelab_security", Service: "vaultwarden", ExitCode: 137, OOMKilled: true},
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Project: "homelab_security", Service: "ntfy", ExitCode: 143},
		{Name: "homelab_household-mealie-1", Image: "mealie", Project: "homelab_household", Service: "mealie", ExitCode: 1},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	if err := (stopped.Record{"mealie": {Since: time.Now()}}).Save(stopped.Path(root)); err != nil {
		t.Fatal(err)
	}
	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, "vaultwarden: stopped: it ran out of memory") {
		t.Errorf("an app out of memory isn't a failing check:\n%s", out)
	}
	for _, unwanted := range []string{"ntfy: stopped", "mealie", "restarted Vaultwarden"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("%q:\n%s", unwanted, out)
		}
	}
}

// A second copy that hasn't been made for a week is a failing check, and one
// that is off says nothing.
func TestWatchdogWatchesTheSecondCopy(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	if out, _ := homelabCmd(t, root, "", "watchdog"); strings.Contains(out, "second copy") {
		t.Errorf("one that is off:\n%s", out)
	}
	if err := secondcopy.Change(root, func(s *secondcopy.State) {
		*s = secondcopy.State{To: filepath.Join(root, "gone"), ID: "x", Folders: []string{"music"}, Since: time.Now().Add(-9 * 24 * time.Hour)}
	}); err != nil {
		t.Fatal(err)
	}
	if out, _ := homelabCmd(t, root, "", "watchdog"); !strings.Contains(out, "second copy") {
		t.Errorf("one not made for nine days isn't a failing check:\n%s", out)
	}
}

// An app stopped cleanly by nothing the homelab did is a failing check
// after strayGrace (the owner's Dec 2 drill: AdGuard Home stopped, every
// device lost DNS, and the watchdog said nothing). One stopped with homelab
// stop, paused by the battery saver, or stopped moments ago is left; none
// is restarted.
func TestWatchdogSaysWhenAnAppWasStoppedOutsideTheHomelab(t *testing.T) {
	hourAgo, justNow := time.Now().Add(-time.Hour), time.Now().Add(-2*time.Minute)
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_network-adguard-home-1", Image: "adguard/adguardhome:latest", Project: "homelab_network", Service: "adguard-home", FinishedAt: hourAgo},
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Project: "homelab_security", Service: "vaultwarden", ExitCode: 143, FinishedAt: hourAgo},
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Project: "homelab_security", Service: "ntfy", ExitCode: 143, FinishedAt: justNow},
		{Name: "homelab_household-mealie-1", Image: "mealie", Project: "homelab_household", Service: "mealie", FinishedAt: hourAgo},
		{Name: "homelab_media_automation-sonarr-1", Image: "lscr.io/linuxserver/sonarr:latest", Project: "homelab_media_automation", Service: "sonarr", FinishedAt: hourAgo},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	// Vaultwarden by homelab stop, Sonarr resting for Library.
	if err := (stopped.Record{"vaultwarden": {Since: hourAgo}, "sonarr": {Since: hourAgo, Why: mediacmd.WhyTidy}}).Save(stopped.Path(root)); err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, root, "", "watchdog")
	if code == 0 {
		t.Fatalf("watchdog passed with AdGuard Home stopped:\n%s", out)
	}
	for _, want := range []string{
		"adguard-home: stopped at " + hourAgo.Local().Format("3:04 PM") + ", not by the homelab: every device using it has no DNS (homelab start adguard-home starts it)",
		"mealie: stopped at " + hourAgo.Local().Format("3:04 PM") + ", not by the homelab (homelab start mealie starts it",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"vaultwarden: stopped", "ntfy: stopped", "sonarr: stopped", "Started", "restarted"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("%q:\n%s", unwanted, out)
		}
	}
}

// strayStops leaves an app the battery saver paused, any app after homelab
// quit, one waiting for its drive, one that stopped by itself (that is its
// own check), and one whose stop time Docker doesn't know.
func TestStrayStopsLeavesTheHomelabsOwnStops(t *testing.T) {
	root := t.TempDir()
	h := &homelab{Homelab: &cli.Homelab{Root: root, EnvFile: filepath.Join(root, ".env"), UI: &ui.UI{Out: io.Discard}, Catalog: clitest.CatalogOf(t)}}
	long := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	app := func(id string) api.AppStatus { return api.AppStatus{ID: id, State: "stopped", StoppedAt: long} }
	if !h.JobsCmd().StrayStops()(app("mealie")) {
		t.Fatal("an app stopped an hour ago by nothing the homelab did should count")
	}
	if err := (battery.State{Paused: []string{"tdarr"}}).Save(battery.Path(root)); err != nil {
		t.Fatal(err)
	}
	stray := h.JobsCmd().StrayStops()
	drive, crashed, unknown := app("immich-server"), app("paperless"), app("mealie")
	drive.WaitingFor, crashed.StoppedWhy, unknown.StoppedAt = "/Volumes/Photos", "it quit with an error", ""
	for name, s := range map[string]api.AppStatus{"paused by the battery saver": app("tdarr"), "waiting for its drive": drive, "stopped by itself": crashed, "no stop time": unknown} {
		if stray(s) {
			t.Errorf("%s counted as stopped outside the homelab", name)
		}
	}
	if err := os.MkdirAll(h.LogsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := h.JobsCmd().SaveStopped(jobscmd.StoppedApps{At: time.Now(), Containers: []string{"homelab_household-mealie-1"}}); err != nil {
		t.Fatal(err)
	}
	if !h.JobsCmd().Quitted() {
		t.Fatal("homelab quit's record isn't read as a quit")
	}
	if h.JobsCmd().StrayStops()(app("mealie")) {
		t.Error("after homelab quit, a stopped app counted as stopped outside the homelab")
	}
}

// An app whose alerts are off (homelab notify off) is still checked and
// shown, but left out of the watchdog's alerts.
func TestWatchdogLeavesQuietAppsOutOfItsAlerts(t *testing.T) {
	var bodies []string
	saved := cli.DesktopNotify
	cli.DesktopNotify = func(_ context.Context, title, body string) error {
		bodies = append(bodies, title+": "+body)
		return nil
	}
	t.Cleanup(func() { cli.DesktopNotify = saved })
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "unhealthy", Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "AUTO_HEAL=false")
	if out, code := homelabCmd(t, root, "", "notify", "off", "vaultwarden"); code != 0 || !strings.Contains(out, "no longer alerts about Vaultwarden") {
		t.Fatalf("notify off (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "notify", "off", "nothing-like-it"); code == 0 {
		t.Fatalf("notify off of an unknown app passed:\n%s", out)
	}
	for range 3 { // a failure is confirmed on a later check
		out, _ := homelabCmd(t, root, "", "watchdog")
		if !strings.Contains(out, "vaultwarden: container unhealthy") {
			t.Fatalf("a quiet app was not checked:\n%s", out)
		}
	}
	all := strings.Join(bodies, "\n")
	if !strings.Contains(all, "something is down") || !strings.Contains(all, "nginx-proxy-manager") {
		t.Fatalf("no alert for the other apps: %q", all)
	}
	if strings.Contains(all, "vaultwarden") {
		t.Errorf("the quiet app was alerted about: %q", all)
	}
	// On again: alerted about.
	if _, code := homelabCmd(t, root, "", "notify", "on", "vaultwarden"); code != 0 {
		t.Fatal("notify on failed")
	}
	if env, _ := envfile.Load(filepath.Join(root, ".env")); env.Map()["ALERTS_OFF"] != "" {
		t.Errorf("ALERTS_OFF=%q after notify on", env.Map()["ALERTS_OFF"])
	}
	// Kept in data/, not in .env.
	if quiet := notify.LoadQuiet(root, nil); len(quiet) != 0 {
		t.Errorf("still quiet after notify on: %v", quiet)
	}
	if _, code := homelabCmd(t, root, "", "notify", "off", "vaultwarden"); code != 0 {
		t.Fatal("notify off failed")
	}
	if env, _ := envfile.Load(filepath.Join(root, ".env")); env.Map()["ALERTS_OFF"] != "" {
		t.Errorf("notify off wrote .env: ALERTS_OFF=%q", env.Map()["ALERTS_OFF"])
	}
	if quiet := notify.LoadQuiet(root, nil); len(quiet) != 1 || quiet[0] != "vaultwarden" {
		t.Errorf("data/alerts-off.json: %v", quiet)
	}
}

func TestWatchdogNoticesACrashLoop(t *testing.T) {
	// Docker reports a container waiting to be restarted as running; its
	// health check may still say starting.
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Status: "restarting", Health: "starting", Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, "vaultwarden: keeps restarting (homelab logs vaultwarden says why)") {
		t.Errorf("the crash loop was not reported:\n%s", out)
	}
}

func TestWatchdogNoticesStaleBouncer(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_network-nginx-proxy-manager-1", Image: "homelab/nginx-proxy-manager-crowdsec:2.16.0", Running: true, Health: "healthy", Project: "homelab_network", Service: "nginx-proxy-manager"},
		{Name: "homelab_security-crowdsec-1", Image: "crowdsecurity/crowdsec:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "crowdsec"},
	})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, "crowdsec bouncer: the proxy's bouncer last pulled CrowdSec's decisions") {
		t.Errorf("stale bouncer not reported:\n%s", out)
	}
}

func TestWatchdogNoticesALowDisk(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	var asked []diskspace.Location
	cli.CheckDisks = func(locs []diskspace.Location) []diskspace.Volume {
		asked = locs
		return []diskspace.Volume{
			{Names: []string{"homelab folder", "backups"}, Path: root, Free: 6_000_000_000, Total: 494_000_000_000},
			{Names: []string{"photos", "media"}, Path: "/Volumes/Media", Free: 900 << 30, Total: 4000 << 30},
		}
	}
	t.Cleanup(func() { cli.CheckDisks = diskspace.Check })
	out, code := homelabCmd(t, root, "", "watchdog")
	if code == 0 || !strings.Contains(out, "disk space (homelab folder): "+root+" holds homelab folder, backups, 6.0 GB free of 494 GB (1%)") {
		t.Errorf("the low disk was not reported (exit %d):\n%s", code, out)
	}
	if !strings.Contains(out, "docker image prune -a would free 12.3GB of unused images") {
		t.Errorf("the low disk's alert should say what pruning images frees:\n%s", out)
	}
	if !strings.Contains(out, "✓ disk space (photos)") {
		t.Errorf("the roomy disk should pass:\n%s", out)
	}
	if len(asked) == 0 || asked[0] != (diskspace.Location{Name: "homelab folder", Path: root}) {
		t.Errorf("asked about %+v", asked)
	}
}

// A disk's row on Home names the drive, not the first folder on it (the
// owner's drive Hobbies was "photos"); the check keeps its name, so one that
// was failing before the update neither alerts again nor recovers.
func TestWatchdogNamesTheDrive(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	cli.CheckDisks = func([]diskspace.Location) []diskspace.Volume {
		return []diskspace.Volume{
			{Names: []string{"homelab folder"}, Path: root, Free: 400_000_000_000, Total: 494_000_000_000},
			{Names: []string{"photos", "media"}, Path: "/Volumes/Hobbies/Photos", Free: 6_000_000_000, Total: 4_000_000_000_000},
			{Names: []string{"backups"}, Path: "/mnt/Hobbies/Backups", Free: 6_000_000_000, Total: 4_000_000_000_000},
		}
	}
	t.Cleanup(func() { cli.CheckDisks = diskspace.Check })
	path, since := health.StatePath(root), time.Now().Add(-48*time.Hour).UTC().Truncate(time.Second)
	before := health.State{LastRun: time.Now().Add(-15 * time.Minute), Failing: map[string]time.Time{"disk space (photos)": since}}
	if err := before.Save(path); err != nil {
		t.Fatal(err)
	}
	homelabCmd(t, root, "", "watchdog")
	st := health.LoadState(path)
	if !st.Failing["disk space (photos)"].Equal(since) || st.Pending["disk space (photos)"] != 0 {
		t.Errorf("a disk failing before the update began again: %v %v", st.Failing, st.Pending)
	}
	if st.Pending["disk space (backups)"] != 1 {
		t.Errorf("another drive of the same name shares its check: %v", st.Pending)
	}
	for _, f := range st.Summary().Failing {
		if f.Name == "disk space (photos)" && f.Shown != "Hobbies" {
			t.Errorf("shown as %q", f.Shown)
		}
	}
	if got := st.Summary().Shown; got["disk runway (photos)"] != "Hobbies" || !strings.HasSuffix(got["disk space (homelab folder)"], "'s disk") || !strings.HasPrefix(got["disk space (homelab folder)"], "This ") {
		t.Errorf("shown: %v", got)
	}
}
