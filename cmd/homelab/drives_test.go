package main

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/battery"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/diskhealth"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestExternalDrive(t *testing.T) {
	for in, want := range map[string]string{
		"/Volumes/Hobbies/Books": "/Volumes/Hobbies",
		"/Volumes/Media":         "/Volumes/Media",
		"/Users/you/Homelab":     "",
		"./data/appdata":         "",
	} {
		if got := jobscmd.ExternalDrive(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

func TestFailedToStart(t *testing.T) {
	base := docker.Container{Labels: map[string]string{"com.docker.compose.project": "homelab_media"}, RestartPolicy: "unless-stopped", StartedAt: time.Now()}
	missing := base
	missing.Error = "invalid mount config: bind source path does not exist: /Volumes/Hobbies/Books"
	byHand := base
	crashed := base
	crashed.ExitCode = 1
	never := base
	never.StartedAt = time.Time{}
	other := missing
	other.Labels = map[string]string{"com.docker.compose.project": "something_else"}
	for name, c := range map[string]struct {
		c             docker.Container
		loose, strict bool
	}{
		"missing drive":   {missing, true, true},
		"stopped by hand": {byHand, false, false},
		"crashed":         {crashed, true, false},
		"never started":   {never, false, false},
		"not the homelab": {other, false, false},
	} {
		if got := jobscmd.FailedToStart(c.c, false); got != c.loose {
			t.Errorf("%s: loose %v", name, got)
		}
		if got := jobscmd.FailedToStart(c.c, true); got != c.strict {
			t.Errorf("%s: strict %v", name, got)
		}
	}
}

// noGrace has the saver pause at once, for the tests of what pausing does
// (TestBatterySaverWaitsOutAShortWalk tests the grace itself).
func noGrace(t *testing.T) {
	t.Helper()
	saved := battery.Grace
	battery.Grace = 0
	t.Cleanup(func() { battery.Grace = saved })
}

func TestBatterySaver(t *testing.T) {
	noGrace(t)
	on := true
	battery.Power = func() (bool, bool) { return on, true }
	t.Cleanup(func() { battery.Power = func() (bool, bool) { return false, false } })
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-sonarr-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "sonarr"},
		{Name: "homelab_security-vaultwarden-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	client, err := h.Docker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	containers, _ := client.Containers(context.Background())
	h.jobsCmd().BatterySaver(context.Background(), client, containers)
	if st := battery.Load(battery.Path(root)); strings.Join(st.Paused, ",") != "sonarr" {
		t.Fatalf("paused %v", st.Paused)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "stop sonarr") || strings.Contains(log, "stop vaultwarden") {
		t.Fatalf("calls:\n%s", log)
	}
	on = false
	// Plugged in, with sonarr stopped as the saver left it.
	calls = clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-sonarr-1", Image: "x", Project: "homelab_media_automation", Service: "sonarr"},
		{Name: "homelab_security-vaultwarden-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_security", Service: "vaultwarden"},
	})
	stopped, _ := client.Containers(context.Background())
	h.jobsCmd().BatterySaver(context.Background(), client, stopped)
	if st := battery.Load(battery.Path(root)); len(st.Paused) != 0 {
		t.Fatalf("still paused %v", st.Paused)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "start sonarr") {
		t.Fatalf("calls:\n%s", log)
	}
}

// The owner (Dec 21): "Sometimes I want to walk to the living room for 15
// minutes with my computer unplugged but I don't want everything to shut
// off." Unplugged for less than battery.Grace, nothing stops; plugged in
// again, the time unplugged is forgotten; on battery past it, the heavy apps
// pause.
func TestBatterySaverWaitsOutAShortWalk(t *testing.T) {
	on := true
	battery.Power = func() (bool, bool) { return on, true }
	t.Cleanup(func() { battery.Power = func() (bool, bool) { return false, false } })
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	saver := func() string {
		t.Helper()
		calls := clitest.FakeDocker(t, []docker.FakeContainer{
			{Name: "homelab_media_automation-sonarr-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "sonarr"},
		})
		client, err := h.Docker(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		containers, _ := client.Containers(context.Background())
		h.jobsCmd().BatterySaver(context.Background(), client, containers)
		return clitest.ReadCalls(t, calls)
	}
	path := battery.Path(root)
	if log := saver(); strings.Contains(log, "stop") {
		t.Fatalf("just unplugged, it stopped something:\n%s", log)
	}
	st := battery.Load(path)
	if st.Unplugged.IsZero() || len(st.Paused) != 0 {
		t.Fatalf("just unplugged: %+v", st)
	}
	on = false
	saver()
	if st := battery.Load(path); !st.Unplugged.IsZero() {
		t.Fatalf("plugged in, the time unplugged is kept: %+v", st)
	}
	on = true
	if err := battery.Update(path, func(s *battery.State) bool { s.Unplugged = time.Now().Add(-battery.Grace - time.Minute); return true }); err != nil {
		t.Fatal(err)
	}
	if log := saver(); !strings.Contains(log, "stop sonarr") {
		t.Fatalf("on battery past the grace, nothing stopped:\n%s", log)
	}
	if st := battery.Load(path); strings.Join(st.Paused, ",") != "sonarr" {
		t.Fatalf("paused %v", st.Paused)
	}
}

// Plugged in again, one paused app that will not start never holds back
// the rest: they start, it alone stays paused for the next run, and an app
// started by hand meanwhile is left alone.
func TestBatterySaverResumesPastOneThatFails(t *testing.T) {
	noGrace(t)
	battery.Power = func() (bool, bool) { return false, true }
	t.Cleanup(func() { battery.Power = func() (bool, bool) { return false, false } })
	t.Setenv("FAKE_START_FAILS", "radarr")
	ctrs := []docker.FakeContainer{
		{Name: "homelab_media_automation-sonarr-1", Image: "x", Project: "homelab_media_automation", Service: "sonarr"},
		{Name: "homelab_media_automation-radarr-1", Image: "x", Project: "homelab_media_automation", Service: "radarr"},
		{Name: "homelab_media_automation-lidarr-1", Image: "x", Project: "homelab_media_automation", Service: "lidarr"},
		{Name: "homelab_media_automation-bazarr-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "bazarr"},
	}
	calls := clitest.FakeDocker(t, ctrs)
	root, _ := clitest.RepoCopy(t)
	if err := (battery.State{Paused: []string{"bazarr", "lidarr", "radarr", "sonarr"}, Since: time.Now()}).Save(battery.Path(root)); err != nil {
		t.Fatal(err)
	}
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	client, err := h.Docker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	containers, _ := client.Containers(context.Background())
	h.jobsCmd().BatterySaver(context.Background(), client, containers)
	if st := battery.Load(battery.Path(root)); strings.Join(st.Paused, ",") != "radarr" {
		t.Fatalf("paused %v, want only radarr", st.Paused)
	}
	log := clitest.ReadCalls(t, calls)
	for _, want := range []string{"start sonarr", "start lidarr"} {
		if !strings.Contains(log, want) {
			t.Errorf("no %q in:\n%s", want, log)
		}
	}
	if strings.Contains(log, "start bazarr") || strings.Contains(log, " bazarr ") {
		t.Errorf("bazarr was running already, yet:\n%s", log)
	}
}

// The awake job starts what was paused within its minute of looking, once
// the machine is plugged in, without waiting for the watchdog.
func TestResumeOnPower(t *testing.T) {
	battery.Power = func() (bool, bool) { return false, true }
	t.Cleanup(func() { battery.Power = func() (bool, bool) { return false, false } })
	was := jobscmd.PowerEvery
	jobscmd.PowerEvery = 10 * time.Millisecond
	t.Cleanup(func() { jobscmd.PowerEvery = was })
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-sonarr-1", Image: "x", Project: "homelab_media_automation", Service: "sonarr"},
	})
	root, _ := clitest.RepoCopy(t)
	if err := (battery.State{Paused: []string{"sonarr"}, Since: time.Now()}).Save(battery.Path(root)); err != nil {
		t.Fatal(err)
	}
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() { h.jobsCmd().ResumeOnPower(ctx); close(done) }()
	for len(battery.Load(battery.Path(root)).Paused) > 0 {
		if ctx.Err() != nil {
			t.Fatal("still paused after 20s")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "start sonarr") {
		t.Fatalf("calls:\n%s", log)
	}
}

// On battery, the awake job notes when it was unplugged and pauses the
// heavy apps within its minute of battery.Grace running out, without waiting
// for the watchdog's next run; before that it stops nothing.
func TestResumeOnPowerPausesOncePastTheGrace(t *testing.T) {
	battery.Power = func() (bool, bool) { return true, true }
	t.Cleanup(func() { battery.Power = func() (bool, bool) { return false, false } })
	was, grace := jobscmd.PowerEvery, battery.Grace
	jobscmd.PowerEvery, battery.Grace = 10*time.Millisecond, 300*time.Millisecond
	t.Cleanup(func() { jobscmd.PowerEvery, battery.Grace = was, grace })
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-sonarr-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "sonarr"},
	})
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	done := make(chan struct{})
	start := time.Now()
	go func() { h.jobsCmd().ResumeOnPower(ctx); close(done) }()
	// In the record first, then stopped: both have to come.
	for len(battery.Load(battery.Path(root)).Paused) == 0 || !strings.Contains(clitest.ReadCalls(t, calls), "stop sonarr") {
		if ctx.Err() != nil {
			t.Fatal("nothing paused after 20s on battery")
		}
		time.Sleep(10 * time.Millisecond)
	}
	took := time.Since(start)
	cancel()
	<-done
	if took < battery.Grace {
		t.Errorf("paused after %s, inside the %s grace", took, battery.Grace)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "stop sonarr") {
		t.Fatalf("calls:\n%s", log)
	}
}

// The drives the apps wait for: only containers Docker could not start for
// a missing folder, each drive once; and whether one is back.
func TestDrivesWaitedFor(t *testing.T) {
	base := docker.Container{Labels: map[string]string{"com.docker.compose.project": "homelab_media"}, RestartPolicy: "unless-stopped", StartedAt: time.Now()}
	books := base
	books.Error, books.Binds = "bind source path does not exist: /Volumes/Hobbies/Books", []string{"/Volumes/Hobbies/Books"}
	films := base
	films.Error, films.Binds = "bind source path does not exist: /Volumes/Hobbies/movies", []string{"/Users/you/Homelab/data", "/Volumes/Hobbies/movies"}
	photos := base
	photos.Error, photos.Binds = "bind source path does not exist: /Volumes/Photos/library", []string{"/Volumes/Photos/library"}
	byHand := base
	byHand.Binds = []string{"/Volumes/Archive/x"}
	running := base
	running.Running, running.Binds = true, []string{"/Volumes/Music/x"}
	unplugged := map[string]bool{"/Volumes/Hobbies": true, "/Volumes/Photos": true, "/Volumes/Archive": true}
	missing := func(paths []string) string {
		for _, p := range paths {
			for d := range unplugged {
				if strings.HasPrefix(p, d+"/") {
					return d
				}
			}
		}
		return ""
	}
	got := jobscmd.DrivesWaitedFor([]docker.Container{books, films, photos, byHand, running}, missing)
	if strings.Join(got, ",") != "/Volumes/Hobbies,/Volumes/Photos" {
		t.Fatalf("waited for: %v", got)
	}
	mounted := func(d string) bool { return d == "/Volumes/Photos" }
	if !jobscmd.DriveBack(got, mounted) {
		t.Error("Photos is back, but not seen")
	}
	if jobscmd.DriveBack([]string{"/Volumes/Hobbies"}, mounted) || jobscmd.DriveBack(nil, mounted) {
		t.Error("a drive still away seen as back")
	}
}

func TestDriveHealth(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	saved := jobscmd.CheckDrives
	jobscmd.CheckDrives = func(context.Context) ([]diskhealth.Disk, error) {
		return []diskhealth.Disk{
			{Device: "/dev/disk0", Model: "APPLE SSD", Readable: true, Passed: true, TempC: 38},
			{Device: "/dev/disk4", Model: "WDC WD40EFRX", Readable: true, Passed: false},
			{Device: "/dev/disk5", Why: "Unknown USB bridge"},
		}, nil
	}
	t.Cleanup(func() { jobscmd.CheckDrives = saved })
	out, code := homelabCmd(t, root, "", "watchdog")
	if code == 0 || !strings.Contains(out, "drive health (WDC WD40EFRX): WDC WD40EFRX (/dev/disk4) FAILING") || !strings.Contains(out, "✓ drive health (APPLE SSD)") || strings.Contains(out, "disk5") {
		t.Errorf("watchdog (exit %d):\n%s", code, out)
	}
	out, _ = homelabCmd(t, root, "", "doctor")
	if !strings.Contains(out, "WDC WD40EFRX (/dev/disk4): FAILING") || !strings.Contains(out, "/dev/disk5): no health report: Unknown USB bridge") {
		t.Errorf("doctor:\n%s", out)
	}
	jobscmd.CheckDrives = func(context.Context) ([]diskhealth.Disk, error) { return nil, diskhealth.ErrNoSmartctl }
	if out, _ := homelabCmd(t, root, "", "doctor"); !strings.Contains(out, diskhealth.Install(runtime.GOOS, false)) {
		t.Errorf("doctor without smartctl:\n%s", out)
	}
}
