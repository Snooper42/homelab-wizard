package main

import (
	"bytes"
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/battery"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// Nov 8, the owner: 81 GB of half-made copies in Tdarr's cache, each left
// when the battery saver stopped Tdarr in the middle of a video. Unplugged
// while Tdarr converts one, the other heavy apps pause at once, but Tdarr
// takes no new file (its workers held at nought) and finishes the one it
// has; once it's idle it pauses too; plugged in again, it starts and gets
// its workers back. A Tdarr that doesn't answer is stopped as before.
func TestBatterySaverLetsTdarrFinishItsVideo(t *testing.T) {
	noGrace(t)
	on := true
	battery.Power = func() (bool, bool) { return on, true }
	t.Cleanup(func() { battery.Power = func() (bool, bool) { return false, false } })
	td := &clitest.FakeTdarr{Limit: 2, Working: true}
	root, _ := clitest.RepoCopy(t, "TDARR_PORT="+td.Serve(t), "TDARR_API_KEY=tdarr-key")
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	saver := func(sonarr, tdarr bool) string {
		t.Helper()
		calls := clitest.FakeDocker(t, []docker.FakeContainer{
			{Name: "homelab_media_automation-sonarr-1", Image: "x", Running: sonarr, Health: "healthy", Project: "homelab_media_automation", Service: "sonarr"},
			{Name: "homelab_media_automation-tdarr-1", Image: "x", Running: tdarr, Health: "healthy", Project: "homelab_media_automation", Service: "tdarr"},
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

	// Unplugged mid-video: Sonarr stops, Tdarr finishes.
	log := saver(true, true)
	if !strings.Contains(log, "stop sonarr") || strings.Contains(log, "tdarr") {
		t.Fatalf("unplugged mid-video:\n%s", log)
	}
	st := battery.Load(path)
	if !slices.Equal(st.Paused, []string{"sonarr"}) || !slices.Equal(st.Finishing, []string{"tdarr"}) || st.Held["n1/transcodecpu"] != 2 || td.Limit != 0 {
		t.Fatalf("after unplugging: %+v, Tdarr's limit %d", st, td.Limit)
	}

	// Still on the video: left alone.
	if log := saver(false, true); strings.Contains(log, "stop") {
		t.Fatalf("stopped mid-video:\n%s", log)
	}

	// Done with it: paused too.
	td.Working = false
	if log := saver(false, true); !strings.Contains(log, "stop tdarr") {
		t.Fatalf("idle Tdarr not paused:\n%s", log)
	}
	if st := battery.Load(path); !slices.Equal(st.Paused, []string{"sonarr", "tdarr"}) || len(st.Finishing) != 0 || st.Held["n1/transcodecpu"] != 2 {
		t.Fatalf("after it finished: %+v", st)
	}

	// Plugged in: both start, Tdarr's two workers come back.
	on = false
	if log := saver(false, false); !strings.Contains(log, "start") || !strings.Contains(log, "sonarr") || !strings.Contains(log, "tdarr") {
		t.Fatalf("plugged in:\n%s", log)
	}
	if td.Limit != 2 || !slices.Equal(td.Changes, []string{"decrease", "decrease", "increase", "increase"}) {
		t.Errorf("Tdarr's workers: limit %d, changes %v", td.Limit, td.Changes)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("nothing left to undo, yet the record stayed: %+v", battery.Load(path))
	}

	// A Tdarr that doesn't answer can't be converting: stopped at once, as before.
	on, td.Down, td.Working = true, true, true
	if log := saver(true, true); !strings.Contains(log, "tdarr") || !strings.Contains(log, "sonarr") {
		t.Fatalf("unanswering Tdarr:\n%s", log)
	}
	if st := battery.Load(path); !slices.Equal(st.Paused, []string{"sonarr", "tdarr"}) || len(st.Finishing) != 0 || st.Held != nil {
		t.Errorf("unanswering Tdarr: %+v", st)
	}
}

// A stop that fails partway leaves no app stopped that nothing starts again:
// the project's apps are then tried one by one, those that stopped are the
// saver's to start on power, and one that would not stop is not said to be
// paused.
func TestBatterySaverRemembersWhatAFailedStopStopped(t *testing.T) {
	noGrace(t)
	battery.Power = func() (bool, bool) { return true, true }
	t.Cleanup(func() { battery.Power = func() (bool, bool) { return false, false } })
	root, _ := clitest.RepoCopy(t)
	out := &bytes.Buffer{}
	h, err := newHomelab(&ui.UI{Out: out}, root)
	if err != nil {
		t.Fatal(err)
	}
	calls := clitest.FakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-sonarr-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "sonarr"},
		{Name: "homelab_media_automation-radarr-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "radarr"},
	})
	client, err := h.Docker(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	containers, _ := client.Containers(context.Background())
	// Cut off as it stops them (the agent quitting): all stay its to start.
	over, cancel := context.WithCancel(context.Background())
	cancel()
	h.jobsCmd().BatterySaver(over, client, containers)
	if st := battery.Load(battery.Path(root)); !slices.Equal(st.Paused, []string{"radarr", "sonarr"}) {
		t.Errorf("cut off, paused: %v", st.Paused)
	}
	if err := battery.Resume(battery.Path(root), []string{"radarr", "sonarr"}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_FAILS", "radarr")
	h.jobsCmd().BatterySaver(context.Background(), client, containers)
	log := clitest.ReadCalls(t, calls)
	if !strings.Contains(log, "stop radarr sonarr") && !strings.Contains(log, "stop sonarr radarr") {
		t.Fatalf("not stopped together first:\n%s", log)
	}
	if st := battery.Load(battery.Path(root)); !slices.Equal(st.Paused, []string{"sonarr"}) {
		t.Errorf("paused: %v\n%s", st.Paused, log)
	}
	if s := out.String(); !strings.Contains(s, "paused Sonarr until") || !strings.Contains(s, "stop radarr") {
		t.Errorf("said:\n%s", s)
	}
}
