package mediacmd

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// What Best versions says of the next look while the apps rest: the night's, today or tomorrow, or now when it is due.
func TestNightLook(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	day := func(d, hour int) time.Time { return time.Date(2026, 10, d, hour, 0, 0, 0, time.Local) }
	if _, resting := h.NightLook(day(6, 12)); resting {
		t.Fatal("they rest, never having been stopped")
	}
	for _, c := range []struct{ rested, now, want time.Time }{
		{day(6, 10), day(6, 12), day(7, nightStart)},
		{day(5, 23), day(6, 0), day(6, nightStart)},
		{day(5, 23), day(6, 2), day(6, 2)},
		{day(6, 2), day(6, 3), day(7, nightStart)},
	} {
		if err := (media.Record{ArrResting: true, ArrStopped: []string{"sonarr"}, ArrRested: c.rested}).Save(root); err != nil {
			t.Fatal(err)
		}
		if at, resting := h.NightLook(c.now); !resting || !at.Equal(c.want) {
			t.Errorf("rested %v, at %v: %v, %v", c.rested, c.now, at, resting)
		}
	}
}

// The owner's Mac, Dec 2026: they rested 90 minutes after the last request with episodes missing. They stay up while
// Best versions can still find something, and no longer; turned off, or with its rounds stopped, it doesn't count.
func TestArrStaysUpWhileBestSeeks(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	asked := time.Date(2026, 10, 6, 9, 0, 0, 0, time.Local)
	was := arrPendingNow
	arrPendingNow = func(context.Context, map[string]wiring.App, map[string]string) arrNow {
		return arrNow{Pending: true, Waits: true, Requests: true, Asked: asked, Queue: "radarr 1 stuck", Up: media.UpDownload}
	}
	t.Cleanup(func() { arrPendingNow = was })
	rests := func(at, seeking time.Time, on bool) bool {
		t.Helper()
		b := wiring.LoadBest(wiring.BestPath(root))
		b.On, b.Seeking = on, seeking
		if err := wiring.SaveBest(wiring.BestPath(root), b); err != nil {
			t.Fatal(err)
		}
		calls := clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_media_automation-radarr-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "radarr"}})
		h.restArr(context.Background(), h.EnvMap(), at)
		return strings.Contains(clitest.ReadCalls(t, calls), "stop radarr")
	}
	at := asked
	for ; at.Before(asked.Add(5 * time.Hour)); at = at.Add(20 * time.Minute) {
		if rests(at, at, true) {
			t.Fatalf("rested after %v with a look still to come", at.Sub(asked))
		}
	}
	if rec := media.LoadRecord(root); rec.ArrWhy != media.UpRequest || !rec.ArrMoved.Equal(asked) {
		t.Fatalf("up for %q, the queue still since %v", rec.ArrWhy, rec.ArrMoved)
	}
	// Nothing left to find: the queue has stood still all along, so they rest at once.
	if !rests(at, time.Time{}, true) {
		t.Fatal("kept up with nothing left to find")
	}
	for name, c := range map[string]struct {
		seeking time.Time
		on      bool
	}{"its rounds stopped": {at.Add(-time.Hour), true}, "turned off": {at, false}} {
		rec := media.LoadRecord(root)
		rec.ArrResting, rec.ArrStopped, rec.ArrBusy = false, nil, time.Time{}
		if err := rec.Save(root); err != nil {
			t.Fatal(err)
		}
		_ = stopped.Update(stopped.Path(root), func(r stopped.Record) bool { clear(r); return true })
		if !rests(at, c.seeking, c.on) {
			t.Errorf("%s: kept up", name)
		}
	}
}
