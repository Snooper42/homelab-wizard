package mediacmd

import (
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/requests"
)

func TestListHeld(t *testing.T) {
	const gb = 1 << 30
	now := time.Now()
	env := map[string]string{"IMPORT_MIN_FREE_GB": "50"}
	for _, c := range []struct {
		what         string
		links, known bool
		free         uint64
		rest         time.Time
		want         string
	}{
		{"links, room for them", true, true, 60 * gb, time.Time{}, ""},
		{"links, less than the apps leave free", true, true, 49 * gb, time.Time{}, requests.HeldRoom},
		{"whole files, the same drive", false, true, 60 * gb, time.Time{}, requests.HeldRoom},
		{"whole files, room for them", false, true, 151 * gb, now.Add(time.Hour), ""},
		{"the drive away", true, false, 0, time.Time{}, requests.HeldDrive},
		{"TorBox rests", true, true, 60 * gb, now.Add(time.Hour), requests.HeldTorBox},
		{"TorBox rested", true, true, 60 * gb, now.Add(-time.Hour), ""},
	} {
		got, until := listHeld(env, c.links, c.known, c.free, c.rest, now)
		if got != c.want || (got == requests.HeldTorBox) != until.Equal(c.rest) && !c.rest.IsZero() {
			t.Errorf("%s: %q until %v, want %q", c.what, got, until, c.want)
		}
	}
}

// The agent's minute asks for the first of a list, and for none while the drive is full.
func TestTheAgentFeedsAList(t *testing.T) {
	now := time.Now()
	h, _, minute := requestsHome(t, now)
	was, free := cli.CheckDisks, uint64(1<<30)
	cli.CheckDisks = func([]diskspace.Location) []diskspace.Volume {
		return []diskspace.Volume{{Free: free, Total: 4 << 40}}
	}
	t.Cleanup(func() { cli.CheckDisks = was })
	if err := requests.AddList(h.Root, "Films", []requests.Title{{Kind: requests.Film, ID: 1, Title: "One"}, {Kind: requests.Film, ID: 2, Title: "Two"}}, "iPhone", now); err != nil {
		t.Fatal(err)
	}
	minute(true, now)
	if b := requests.Kept(h.Root).Lists[0]; b.Held != requests.HeldRoom || b.Done != 0 {
		t.Errorf("a full drive: %+v", b)
	}
	free = 2 << 40
	minute(true, now)
	l := requests.Kept(h.Root)
	if b := l.Lists[0]; b.Held != "" || b.Done != 1 || len(l.Rows) != 1 || l.Rows[0].By != "iPhone" {
		t.Errorf("%+v", l)
	}
	if requests.Waiting(h.Root) {
		t.Error("asked for, and not handed to Seerr")
	}
}
