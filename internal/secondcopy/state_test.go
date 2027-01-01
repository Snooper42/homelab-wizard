package secondcopy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDueOnceANight(t *testing.T) {
	at := func(d, h int) time.Time { return time.Date(2027, 1, d, h, 0, 0, 0, time.Local) }
	on := State{To: "/x", Since: at(1, 12)}
	with := func(tried time.Time, kind string) State {
		s := on
		s.Tried, s.Kind, s.Problem = tried, kind, kind
		return s
	}
	for name, c := range map[string]struct {
		s    State
		now  time.Time
		want bool
	}{
		"off":                     {State{}, at(2, 6), false},
		"never, by day":           {on, at(2, 6), true},
		"made tonight":            {with(at(2, 5), ""), at(2, 23), false},
		"made tonight, past 12":   {with(at(2, 5), ""), at(3, 2), false},
		"the next night":          {with(at(2, 5), ""), at(3, 5), true},
		"before 5, made late":     {with(at(2, 4), ""), at(3, 2), false},
		"drive away, same hour":   {with(at(2, 5), Away), at(2, 5), false},
		"drive away, an hour on":  {with(at(2, 5), Away), at(2, 6), true},
		"no room, an hour on":     {with(at(2, 5), Room), at(2, 6), false},
		"no room, six hours on":   {with(at(2, 5), Room), at(2, 11), true},
		"stopped by hand":         {with(at(2, 5), Stopped), at(2, 20), false},
		"stopped, the next night": {with(at(2, 5), Stopped), at(3, 5), true},
	} {
		if got := c.s.Due(c.now); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestMakeKeepsHowItWent(t *testing.T) {
	h := newHome(t)
	root := t.TempDir()
	run := func() error {
		_, err := Make(context.Background(), root, h.j.From, false, nil)
		return err
	}
	if err := run(); !errors.Is(err, ErrOff) {
		t.Errorf("off: %v", err)
	}
	if err := Change(root, func(s *State) { s.To, s.ID, s.Folders = h.j.To, h.j.ID, []string{"music"} }); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if s := Load(root); s.Last == nil || s.Last.Copied != 2 || s.Problem != "" || s.Doing != nil || s.Tried.IsZero() {
		t.Errorf("%+v", s)
	}
	// One at a time; one that died is taken over.
	_ = Change(root, func(s *State) { s.Doing = &Doing{Beat: time.Now()} })
	if err := run(); !errors.Is(err, ErrRunning) {
		t.Errorf("twice: %v", err)
	}
	_ = Change(root, func(s *State) { s.Doing = &Doing{Beat: time.Now().Add(-time.Hour)} })
	if err := run(); err != nil {
		t.Errorf("after one that died: %v", err)
	}
	if err := os.Remove(filepath.Join(h.j.To, marker)); err != nil {
		t.Fatal(err)
	}
	if err := run(); !errors.Is(err, ErrNotThere) {
		t.Errorf("unplugged: %v", err)
	}
	if s := Load(root); s.Kind != Away || s.Last == nil || s.Last.Files != 2 {
		t.Errorf("the last good run is kept: %+v", s)
	}
}

func TestStopStopsARunOfAnotherProcess(t *testing.T) {
	was := beat
	beat = 5 * time.Millisecond
	defer func() { beat = was }()
	h := newHome(t)
	root := t.TempDir()
	_ = Change(root, func(s *State) { s.To, s.ID, s.Folders = h.j.To, h.j.ID, []string{"music"} })
	asked := false
	_, err := Make(context.Background(), root, h.j.From, false, func(string) (uint64, error) {
		if !asked { // in the middle of it
			asked = true
			if err := Stop(root); err != nil {
				return 0, err
			}
			for range 400 {
				time.Sleep(5 * time.Millisecond)
				if s := Load(root); s.Doing != nil && s.Doing.Stop && !s.Doing.Beat.IsZero() {
					break
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		return 1 << 50, nil
	})
	if s := Load(root); !errors.Is(err, context.Canceled) || s.Kind != Stopped || s.Doing != nil {
		t.Errorf("%v: %+v", err, s)
	}
}

func TestAlertsOnlyWhenItMatters(t *testing.T) {
	now := night
	ok := &Result{At: now.Add(-24 * time.Hour)}
	old := &Result{At: now.Add(-8 * 24 * time.Hour)}
	for name, c := range map[string]struct {
		s    State
		want string
	}{
		"off":              {State{Kind: Room}, ""},
		"fine":             {State{To: "/x", Last: ok}, ""},
		"away since today": {State{To: "/x", Last: ok, Kind: Away, Problem: "x"}, ""},
		"away for a week":  {State{To: "/x", Last: old, Kind: Away, Problem: "the drive isn't connected"}, "over a week: the drive isn't connected"},
		"never made":       {State{To: "/x", Since: now.Add(-9 * 24 * time.Hour)}, "over a week"},
		"just set up":      {State{To: "/x", Since: now}, ""},
		"full":             {State{To: "/x", Last: ok, Kind: Room, Problem: "x"}, "too full"},
		"many gone":        {State{To: "/x", Last: &Result{At: now, Held: []Gone{{"music", 300}}}}, "300 files are gone from music"},
		"being made":       {State{To: "/x", Last: old, Doing: &Doing{Beat: now}}, ""},
	} {
		if got := c.s.Trouble(now); got != c.want && (c.want == "" || !strings.Contains(got, c.want)) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestFoldersToPick(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"music", "comics", "downloads", ".Trashes"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := Folders(dir, func(p string) bool { return filepath.Base(p) == "downloads" })
	if strings.Join(got, " ") != "comics music" {
		t.Errorf("%q", got)
	}
}
