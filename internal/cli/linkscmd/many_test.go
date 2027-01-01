package linkscmd

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/links"
)

// fill gives the library n films more, each of a release of its own, and the first to the player, as by hand.
func (h *oneHome) fill(n int) {
	h.t.Helper()
	delete(h.files, ronin)
	for i := range n {
		at, _ := links.Sign(fmt.Sprintf("http://links.example.org/stream/%040x/0000000000000001/Heat.mkv", i+1), h.secret)
		h.files[fmt.Sprintf("/movies/Film %03d/Film %03d.strm", i, i)] = at
	}
	if err := h.cmd.moveWith(h.t.Context(), h.mover(), "Heat (1995)", true); err != nil {
		h.t.Fatal(err)
	}
}

func (h *oneHome) gone() (n int) {
	for _, l := range h.files {
		if h.s.own.Has(l) {
			n++
		}
	}
	return n
}

// some is a round of it, after a while.
func (h *oneHome) some(m mover, after time.Duration) went {
	h.t.Helper()
	h.now = h.now.Add(after)
	did, err := m.some(h.t.Context(), h.now)
	if err != nil {
		h.t.Fatal(err)
	}
	return did
}

func (h *oneHome) start() {
	h.t.Helper()
	if err := h.cmd.allWith(h.t.Context(), h.mover(), true); err != nil {
		h.t.Fatal(err)
	}
}

// Ten go, a day passes, then the rest a few at a time while nothing plays; what is filed later follows; and all of them
// go back to the letter.
func TestAllLinksGoAndComeBack(t *testing.T) {
	h := newOneHome(t)
	was := maps.Clone(h.files)
	if err := h.cmd.allWith(t.Context(), h.mover(), true); err == nil || !strings.Contains(err.Error(), "one title first") {
		t.Fatalf("with none moved by hand: %v", err)
	}
	h.fill(25)
	was = maps.Clone(h.files)
	was[heat] = h.decypharrs("http://links.example.org")
	if err := h.cmd.allWith(t.Context(), h.mover(), false); !errors.Is(err, cli.ErrPreview) || loadMoving(h.s.root).On {
		t.Fatalf("a preview: %v", err)
	}
	if h.some(h.mover(), time.Hour); h.gone() != 1 {
		t.Fatal("links go though nobody said so")
	}
	h.start()

	h.playing = true
	if h.some(h.mover(), 0); h.gone() != 1 {
		t.Error("links go while something plays")
	}
	h.playing = false
	h.some(h.mover(), 0)
	if h.gone() != 11 {
		t.Fatalf("the first round: %d, want ten and the one by hand", h.gone())
	}
	if h.some(h.mover(), 23*time.Hour); h.gone() != 11 {
		t.Error("the rest don't wait a day")
	}
	if h.some(h.mover(), time.Hour); h.gone() != 21 {
		t.Errorf("a day on: %d", h.gone())
	}
	if h.some(h.mover(), time.Minute); h.gone() != 21 {
		t.Error("the next ten go at once")
	}
	if did := h.some(h.mover(), manyEvery); h.gone() != 26 || !did.Done || did.Stopped != "" {
		t.Errorf("the last: %d, %+v", h.gone(), did)
	}

	later, _ := links.Sign("http://links.example.org/stream/"+strings.Repeat("c", 40)+"/0000000000000001/Heat.mkv", h.secret)
	h.files["/movies/Later/Later.strm"], was["/movies/Later/Later.strm"] = later, later
	if did := h.some(h.mover(), manyNew); h.gone() != 27 || did.Done {
		t.Errorf("one filed later: %d, %+v", h.gone(), did)
	}
	for p, l := range h.files {
		if !h.plays(l) {
			t.Errorf("%s doesn't play", p)
		}
	}

	if err := h.cmd.backWith(t.Context(), h.mover(), "Later", true); err == nil || !strings.Contains(err.Error(), "--stop first") {
		t.Errorf("one back, to go again: %v", err)
	}
	if err := h.cmd.allBackWith(t.Context(), h.mover(), false); !errors.Is(err, cli.ErrPreview) || h.gone() != 27 {
		t.Errorf("a preview of going back: %v", err)
	}
	if err := h.cmd.allBackWith(t.Context(), h.mover(), true); err != nil || !maps.Equal(was, h.files) {
		t.Errorf("all back: %v\n%v\n%v", err, was, h.files)
	}
	if h.some(h.mover(), 48*time.Hour); h.gone() != 0 {
		t.Error("sent back, they go again")
	}
}

// With the record lost, all go back by Decypharr's own links, read once and not at each; one it has let go of stays.
func TestAllComeBackWithTheRecordLost(t *testing.T) {
	h := newOneHome(t)
	h.fill(30)
	was := maps.Clone(h.files)
	was[heat] = h.decypharrs("http://links.example.org")
	h.start()
	for range 4 {
		h.some(h.mover(), 25*time.Hour)
	}
	if h.gone() != len(was) {
		t.Fatalf("%d of %d went", h.gone(), len(was))
	}
	if err := os.Remove(playedPath(h.s.root)); err != nil {
		t.Fatal(err)
	}
	const let = "/movies/Film 007/Film 007.strm"
	kept := h.files[let]
	if kept == "" {
		t.Fatal("no such film")
	}
	h.theirs = maps.Clone(was)
	delete(h.theirs, let)
	m, reads := h.mover(), 0
	theirs := m.theirs
	m.theirs = once(func(ctx context.Context) (map[string]string, error) { reads++; return theirs(ctx) })
	err := h.cmd.allBackWith(t.Context(), m, true)
	if err == nil || !strings.Contains(err.Error(), "1 of ") || h.gone() != 1 || h.files[let] != kept || reads != 1 {
		t.Errorf("%v; %d still there, Decypharr's links read %d times", err, h.gone(), reads)
	}
}

// What can't go stays with Decypharr, is counted, and stops nothing; TorBox away stops nothing either.
func TestWhatCantGoStays(t *testing.T) {
	h := newOneHome(t)
	h.fill(8)
	h.start()
	m, asked, away := h.mover(), 0, true
	none := fmt.Sprintf("%040x", 3)
	m.files = func(_ context.Context, hash string) (map[string]int64, error) {
		asked++
		switch {
		case away:
			return nil, errors.New("TorBox isn't answering")
		case hash == none:
			return map[string]int64{"x/Other.mkv": 6}, nil
		}
		return h.has, nil
	}
	for range 5 {
		asked = 0
		if did := h.some(m, manyEvery); did.Stopped != "" || h.gone() != 1 || asked != 1 {
			t.Fatalf("TorBox away: %+v, %d gone, asked %d times", did, h.gone(), asked)
		}
	}
	away = false
	if did := h.some(m, manyEvery); !did.Done || h.gone() != 8 {
		t.Errorf("all but one: %+v, %d", did, h.gone())
	}
	if r := loadMoving(h.s.root); len(r.Stays) != 1 || !r.On {
		t.Errorf("what stays: %+v", r)
	}
	asked = 0
	if h.some(m, manyNew); asked != 0 {
		t.Error("what stays is asked for again within the day")
	}
	none = ""
	if h.some(m, manyAgain); h.gone() != 9 {
		t.Error("once it can go it doesn't")
	}
}

// It stops by itself when links don't open, and says so once.
func TestMovingStopsByItself(t *testing.T) {
	for why, c := range map[string]struct {
		not  func(h *oneHome)
		gone int
	}{
		stopFailed: {func(h *oneHome) { h.sent = "half" }, 1},
		stopFirst: {func(h *oneHome) {
			h.some(h.mover(), 0)
			h.now = h.now.Add(manyProve)
			h.sent = ""
			h.closed = true
		}, 11},
	} {
		t.Run(why, func(t *testing.T) {
			h := newOneHome(t)
			h.fill(25)
			h.start()
			c.not(h)
			if did := h.some(h.mover(), 0); did.Stopped != why || h.gone() != c.gone {
				t.Errorf("%+v, %d gone", did, h.gone())
			}
			if r := loadMoving(h.s.root); r.On || r.Why != why {
				t.Errorf("kept: %+v", r)
			}
			h.sent, h.closed = "a film", false
			if did := h.some(h.mover(), 48*time.Hour); did != (went{}) || h.gone() != c.gone {
				t.Errorf("it goes on by itself: %+v", did)
			}
		})
	}
}

// The drive away changes nothing, and neither --stop nor going back is undone by a round that was under way.
func TestMovingIsStoppedForGood(t *testing.T) {
	h := newOneHome(t)
	h.fill(25)
	h.start()
	h.away = true
	if _, err := h.mover().some(t.Context(), h.now); err == nil || h.gone() != 1 {
		t.Errorf("away: %v", err)
	}
	h.away = false
	all := h.files
	h.files = map[string]string{heat: all[heat]} // a part of it
	m := h.mover()
	m.expect = 26
	if _, err := m.some(t.Context(), h.now.Add(manyEvery)); err == nil || !strings.Contains(err.Error(), "not all of it") {
		t.Errorf("a part of the library: %v", err)
	}
	if err := h.cmd.allBackWith(t.Context(), m, true); err == nil || !loadMoving(h.s.root).On {
		t.Errorf("back, with a part of it: %v", err)
	}
	h.files = all

	m = h.mover()
	files := m.files
	m.files = func(ctx context.Context, hash string) (map[string]int64, error) {
		if loadMoving(h.s.root).On {
			if err := h.cmd.stopMoving(); err != nil {
				t.Error(err)
			}
		}
		return files(ctx, hash)
	}
	if h.some(m, 2*manyEvery); h.gone() != 1 || loadMoving(h.s.root).On {
		t.Errorf("stopped in the middle of a round: %d gone, on %v", h.gone(), loadMoving(h.s.root).On)
	}
}

// A link that can't be written is left for another day, and going back says how many stay.
func TestLinksThatCantBeWritten(t *testing.T) {
	h := newOneHome(t)
	h.fill(3)
	h.start()
	m := h.mover()
	m.write = func(context.Context, []links.Resign) error { return errors.New("Radarr couldn't write 3 of 3") }
	if _, err := m.some(t.Context(), h.now); err == nil || h.gone() != 1 || len(loadMoving(h.s.root).Stays) != 3 {
		t.Errorf("%v, %+v", err, loadMoving(h.s.root))
	}
	if h.some(h.mover(), manyAgain); h.gone() != 4 {
		t.Errorf("another day: %d", h.gone())
	}
	if err := os.Remove(playedPath(h.s.root)); err != nil {
		t.Fatal(err)
	}
	if err := h.cmd.allBackWith(t.Context(), h.mover(), true); err == nil || !strings.Contains(err.Error(), "4 of 4 stay") || h.gone() != 4 {
		t.Errorf("with no record of how they were: %v", err)
	}
}

// Films tried by hand while the rest are moving: every one's way back is kept. A record that can't be read is never
// written over.
func TestNoWayBackIsLostToAnother(t *testing.T) {
	root := t.TempDir()
	var all sync.WaitGroup
	for i := range 20 {
		all.Go(func() {
			if err := (played{fmt.Sprint("film ", i): "its address"}).keep(root); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if p, err := loadPlayed(root); err != nil || len(p) != 20 {
		t.Errorf("%d of 20 kept, %v", len(p), err)
	}
	if err := os.WriteFile(playedPath(root), []byte("{cut sho"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (played{"one more": "its address"}).keep(root); !errors.Is(err, errPlayed) {
		t.Error(err)
	}
	if b, _ := os.ReadFile(playedPath(root)); string(b) != "{cut sho" {
		t.Errorf("written over: %s", b)
	}
}

// duds has TorBox say another size for those films than the player sends: they never open there as they should.
func (h *oneHome) duds(m *mover, which func(hash string) bool) {
	has := m.files
	m.files = func(ctx context.Context, hash string) (map[string]int64, error) {
		if which(hash) {
			return map[string]int64{"Heat (1995)/Heat.mkv": 7}, nil
		}
		return has(ctx, hash)
	}
}

// One film that never opens is put aside for a day at a time, and stops nothing, however often it is tried. Three are,
// too, once each has been tried; three new ones in a row stop it, and asked for again it goes on past them.
func TestOneDudStopsNothing(t *testing.T) {
	h := newOneHome(t)
	h.fill(25)
	h.start()
	m := h.mover()
	dud := map[string]bool{fmt.Sprintf("%040x", 9): true}
	h.duds(&m, func(hash string) bool { return dud[hash] })
	for range 8 {
		if did := h.some(m, 25*time.Hour); did.Stopped != "" {
			t.Fatalf("one dud stopped it: %+v", did)
		}
	}
	if r := loadMoving(h.s.root); h.gone() != 25 || len(r.Stays) != 1 || !r.Done {
		t.Fatalf("%d went, %+v", h.gone(), r)
	}
	later := func(n int) {
		h.files[fmt.Sprintf("/movies/Later %d/Later.strm", n)], _ = links.Sign(fmt.Sprintf("http://links.example.org/stream/%040x/0000000000000001/Heat.mkv", 1000+n), h.secret)
	}
	later(0)
	if h.some(m, 25*time.Hour); h.gone() != 26 {
		t.Error("what is filed later doesn't follow")
	}
	for n := 1; n <= 2; n++ { // one more that doesn't open, and one that does, each time
		dud[fmt.Sprintf("%040x", 1000+10*n)] = true
		later(10 * n)
		h.some(m, 25*time.Hour)
		later(10*n + 1)
		h.some(m, 25*time.Hour)
	}
	for range 3 { // all three again, and nothing opens in between
		if did := h.some(m, 25*time.Hour); did.Stopped != "" || h.gone() != 28 || len(loadMoving(h.s.root).Stays) != 3 {
			t.Fatalf("three known ones: %+v, %d gone", did, h.gone())
		}
	}
	for n := 30; n < 33; n++ {
		dud[fmt.Sprintf("%040x", 1000+n)] = true
		later(n)
	}
	if did := h.some(m, 25*time.Hour); did.Stopped != stopFailed {
		t.Errorf("three new ones in a row: %+v", did)
	}
	later(40)
	h.start()
	if did := h.some(m, 0); did.Stopped != "" || h.gone() != 29 {
		t.Errorf("asked for again: %+v, %d gone", did, h.gone())
	}
}

// Many that can't go are looked at again after the ones never looked at, the longest ago first.
func TestTheNeverTriedGoFirst(t *testing.T) {
	h := newOneHome(t)
	h.fill(60)
	h.start()
	m := h.mover()
	m.files = func(_ context.Context, hash string) (map[string]int64, error) {
		if hash == fmt.Sprintf("%040x", 60) {
			return h.has, nil
		}
		return map[string]int64{"x/Other.mkv": 6}, nil
	}
	read := m.read
	m.read = func(ctx context.Context) ([]byte, error) { // in the library's order, as it is read for real
		out, err := read(ctx)
		lines := strings.SplitAfter(string(out), "\n")
		slices.Sort(lines)
		return []byte(strings.Join(lines, "")), err
	}
	for range 3 { // a day apart, so that every one looked at may be looked at again
		h.some(m, 25*time.Hour)
	}
	if h.gone() != 2 {
		t.Errorf("the one that can go is never reached: %d gone", h.gone())
	}
	h.some(m, 25*time.Hour)
	for p, at := range loadMoving(h.s.root).Stays {
		if h.now.Sub(at) > 80*time.Hour {
			t.Errorf("%s wasn't looked at for %v", p, h.now.Sub(at))
		}
	}
}

// Going back leaves none behind: neither those a round moved while the question was open, nor those a round is writing
// when the answer comes. Turned on again by neither.
func TestBackAllLeavesNoneBehind(t *testing.T) {
	t.Run("while it asks", func(t *testing.T) {
		h := newOneHome(t)
		h.fill(25)
		h.start()
		m, read, once := h.mover(), h.s.read, false
		m.read = func(ctx context.Context) ([]byte, error) {
			out, err := read(ctx)
			if !once {
				once = true
				h.some(h.mover(), 0)
			}
			return out, err
		}
		if err := h.cmd.allBackWith(t.Context(), m, true); err != nil || h.gone() != 0 || loadMoving(h.s.root).On {
			t.Errorf("%v, %d left behind", err, h.gone())
		}
	})
	t.Run("while a round writes", func(t *testing.T) {
		h := newOneHome(t)
		h.fill(25)
		h.start()
		var one sync.Mutex // the stand-in's files
		read, write := h.s.read, h.s.write
		h.s.read = func(ctx context.Context) ([]byte, error) { one.Lock(); defer one.Unlock(); return read(ctx) }
		h.s.write = func(ctx context.Context, some []links.Resign) error {
			one.Lock()
			defer one.Unlock()
			return write(ctx, some)
		}
		m, back := h.mover(), make(chan error, 1)
		other := h.mover()
		m.write = func(ctx context.Context, some []links.Resign) error {
			go func() { back <- h.cmd.allBackWith(t.Context(), other, true) }()
			for loadMoving(h.s.root).On {
				time.Sleep(5 * time.Millisecond)
			}
			select {
			case <-back:
				t.Error("it says they are all back while ten are on their way")
				back <- nil
			case <-time.After(500 * time.Millisecond):
			}
			return h.s.write(ctx, some)
		}
		h.some(m, 0)
		if err := <-back; err != nil || h.gone() != 0 || loadMoving(h.s.root).On {
			t.Errorf("%v, %d left behind, on %v", err, h.gone(), loadMoving(h.s.root).On)
		}
	})
}

// A round cut off while it wrote holds nothing up for good, and who waits for it can be stopped.
func TestACutOffRoundHoldsNothingUp(t *testing.T) {
	h := newOneHome(t)
	h.fill(2)
	busy := func(since time.Time) {
		if err := changeMoving(h.s.root, func(r *moving) bool { *r = moving{Busy: since}; return true }); err != nil {
			t.Fatal(err)
		}
	}
	busy(time.Now().Add(-2 * manyWrites))
	if err := h.cmd.settled(t.Context()); err != nil {
		t.Error(err)
	}
	busy(time.Now())
	ctx, stop := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer stop()
	if err := h.cmd.allBackWith(ctx, h.mover(), true); !errors.Is(err, context.DeadlineExceeded) || h.gone() != 1 {
		t.Errorf("%v, %d gone", err, h.gone())
	}
}

// What it says when it stops: the ones that went may not play only when it was one of them that didn't.
func TestStoppedSaysHowToGoBack(t *testing.T) {
	if s := stoppedWords(stopFirst); !strings.Contains(s, "may not play") || !strings.Contains(s, "--back-all") {
		t.Error(s)
	}
	if s := stoppedWords(stopFailed); strings.Contains(s, "may not play") {
		t.Error(s)
	}
}
