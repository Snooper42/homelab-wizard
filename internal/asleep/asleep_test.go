package asleep

import (
	"slices"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// What a monitor and the watchdog ask for all day isn't someone using it; a page someone reads is.
func TestLookTellsAPersonFromAMonitor(t *testing.T) {
	at := time.Now()
	u := Use{}
	net := int64(5000)
	look := func(moved int64, cpu float64) bool {
		at = at.Add(15 * time.Minute)
		net += moved
		u = u.Look(net, cpu, at)
		return u.Used.Equal(at.UTC())
	}
	if !look(0, 0) {
		t.Error("the first look: nobody can say it's idle yet")
	}
	for i := range 5 {
		if look(60_000+int64(i)*3000, 0.4) {
			t.Fatalf("a monitor's %d. visit read as a person", i+1)
		}
	}
	if !look(900_000, 0.4) {
		t.Error("someone reading a comic read as nobody")
	}
	if look(62_000, 0.4) {
		t.Error("still in use after they left")
	}
	if !look(1000, 60) {
		t.Error("asleep while it reads its library")
	}
	net = 0
	if !look(100, 0) {
		t.Error("just started again, and taken for idle")
	}
	if u = u.Look(-1, 0, at.Add(time.Minute)); !u.Used.Equal(at.Add(time.Minute).UTC()) {
		t.Error("what can't be read read as idle")
	}
}

// One in use from the first look on has no quiet moment to compare with: a lot moving is still use.
func TestLookOfOneNeverQuiet(t *testing.T) {
	at, u := time.Now(), Use{}
	for i := range 6 {
		at = at.Add(15 * time.Minute)
		u = u.Look(int64(i+1)*5_000_000, 0, at)
		if !u.Used.Equal(at.UTC()) {
			t.Fatalf("look %d: streaming read as idle", i)
		}
	}
}

func TestWholeWakesWhatSleepsWithIt(t *testing.T) {
	r := stopped.Record{"moneymatter-backend": {Why: Why}, "moneymatter-rates": {}}
	// The rates a person stopped stay stopped.
	if got := Whole([]string{"moneymatter-frontend", "komga"}, r); !slices.Equal(got, []string{"moneymatter-frontend", "komga", "moneymatter-backend"}) {
		t.Errorf("%v", got)
	}
}

func TestStateIsKept(t *testing.T) {
	root := t.TempDir()
	if s := Load(root); len(s) != 0 {
		t.Fatalf("%v", s)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err := (State{"komga": {Net: 7, Quiet: 3, Used: now, Seen: now}}).Save(root); err != nil {
		t.Fatal(err)
	}
	if u := Load(root)["komga"]; u.Net != 7 || !u.Used.Equal(now) {
		t.Errorf("%+v", u)
	}
}
