package requests

import (
	"slices"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

func (h *home) gaps(best wiring.Best) {
	h.Helper()
	best.Round = 1
	if err := wiring.SaveBest(wiring.BestPath(h.root), best); err != nil {
		h.Fatal(err)
	}
}

func lacks(name string, season int, ids ...int) wiring.BestTry {
	return wiring.BestTry{App: "sonarr", Name: name, Season: season, Missing: ids, Why: wiring.WhyNone, Next: time.Now().Add(time.Hour)}
}

// Every show with a gap is there, whoever asked for it, but for the seasons a request above it already stands for.
func TestMissing(t *testing.T) {
	h := newHome(t)
	h.ask("tv", 7, 2, 3, 50) // asked for, and Seerr gave it to Sonarr as 7
	k := load(h.root)
	bluey := lacks("bluey", 3, 9)
	bluey.Sent = []string{"abc"}
	best := wiring.Best{On: true, Titles: map[string]wiring.BestTry{
		"season-4-6": lacks("The Office", 6, 1, 2, 3), "season-4-0": lacks("The Office", 0, 4),
		"season-5-3": bluey, "season-6-1": {App: "sonarr", Name: "Nothing", Season: 1}, "film-9": {App: "radarr", Name: "Heat", Missing: []int{9}},
		"season-7-1": lacks("Asked", 1, 11), "season-7-2": lacks("Asked", 2, 12),
	}}
	k.Seen = []seen{{Kind: Show, ID: 70, Arr: 7, Seasons: []int{1}}}
	k.Titles["tv-70"] = Title{Kind: Show, ID: 70, Title: "Asked", Poster: "/a.jpg"}
	got := missing(k, best, []string{"season-4-6"}, []Row{{Title: Title{Kind: Show, ID: 70}, State: Looking}})
	if len(got) != 3 || got[0].Title != "Asked" || got[1].Title != "bluey" || got[2].Title != "The Office" {
		t.Fatalf("%+v", got)
	}
	if a := got[0]; len(a.Seasons) != 1 || a.Seasons[0].Season != 2 || a.Poster != "/a.jpg" {
		t.Errorf("season 1 is in Waiting for a copy already: %+v", a)
	}
	if !got[1].Seasons[0].Coming {
		t.Errorf("%+v", got[1])
	}
	if s := got[2].Seasons; len(s) != 2 || s[0].Season != 0 || s[0].Look || s[1].Episodes != 3 || !s[1].Look || s[1].Why != wiring.WhyNone {
		t.Errorf("%+v", s)
	}
	if got := missing(k, best, nil, []Row{{Title: Title{Kind: Show, ID: 70}, State: Arrived}}); len(got[0].Seasons) != 2 {
		t.Errorf("it arrived with a gap, and nothing says so: %+v", got[0])
	}
	best.On = false
	if got := missing(k, best, nil, nil); got != nil {
		t.Errorf("old counts are shown: %+v", got)
	}
}

func TestLookMissing(t *testing.T) {
	h := newHome(t)
	h.gaps(wiring.Best{On: true, Titles: map[string]wiring.BestTry{"season-4-6": lacks("The Office", 6, 1), "season-4-7": lacks("The Office", 7, 2), "season-44-1": lacks("Other", 1, 3)}})
	before := Kept(h.root).Version
	if err := LookMissing(h.root, 4); err != nil {
		t.Fatal(err)
	}
	if got := wiring.AskedFor(wiring.BestPath(h.root)); !slices.Equal(got, []string{"season-4-6", "season-4-7"}) {
		t.Errorf("%v", got)
	}
	l := Kept(h.root)
	if l.Version == before || !l.Missing[1].Seasons[0].Look || l.Missing[0].Seasons[0].Look {
		t.Errorf("%+v", l.Missing)
	}
	if LookMissing(h.root, 9) == nil {
		t.Error("a show with nothing missing is looked for")
	}
}

// Look for all goes a season at a time, once however often it is pressed, and pauses and stops as a list does.
func TestLookForAll(t *testing.T) {
	h, now := newHome(t), time.Now()
	if LookForAll(h.root, "", now) == nil {
		t.Error("nothing is missing, and it is looked for")
	}
	coming := lacks("Bluey", 3, 9)
	coming.Sent = []string{"abc"}
	h.gaps(wiring.Best{On: true, Titles: map[string]wiring.BestTry{"season-4-6": lacks("The Office", 6, 1), "season-4-7": lacks("The Office", 7, 2), "season-5-3": coming}})
	for range 2 {
		if err := LookForAll(h.root, "iPhone", now); err != nil {
			t.Fatal(err)
		}
	}
	if l := Kept(h.root).Lists; len(l) != 1 || !l[0].Look || l[0].Of != 2 || l[0].Left != 4 || l[0].Kind != Show {
		t.Fatalf("%+v", l)
	}
	asked := func() int { return len(wiring.AskedFor(wiring.BestPath(h.root))) }
	h.minute(HeldTorBox, now)
	if asked() != 0 {
		t.Error("looked for while TorBox takes nothing")
	}
	h.minute("", now)
	h.minute("", now.Add(time.Minute))
	if asked() != 1 || Kept(h.root).Lists[0].Done != 1 {
		t.Errorf("%d after a minute", asked())
	}
	h.minute("", now.Add(2*time.Minute))
	if asked() != 2 || len(Kept(h.root).Lists) != 0 {
		t.Errorf("%d, and %+v", asked(), Kept(h.root).Lists)
	}
	if h.handed() != 0 {
		t.Error("something was requested")
	}
}
