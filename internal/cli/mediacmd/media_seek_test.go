package mediacmd

import (
	"bytes"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/ui"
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
