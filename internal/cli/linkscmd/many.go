package linkscmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// All links go to the homelab's own player a few at a time: ten, and once those have played for a day the rest, while
// nothing plays. What is filed later follows the same way.
const (
	manyFirst  = 10               // so many, and then a day's wait
	manyProve  = 24 * time.Hour   // that day
	manyAtOnce = 10               // in one round
	manyLook   = 2 * manyAtOnce   // and no more looked at for it
	manyEvery  = 30 * time.Minute // from one round to the next
	manyAgain  = 24 * time.Hour   // one that can't go is looked at again
	manyNew    = 4 * time.Hour    // all there: how often for new ones
	manyFails  = 3                // one after the other, and it stops
	backAtOnce = 25
	manyWrites = 5 * time.Minute // a round that has been writing for longer was cut off
)

// Why it stopped by itself.
const (
	stopFailed = "3 in a row didn’t open at the homelab’s player"
	stopFirst  = "one of the first ten no longer opens"
)

// moving is kept in data/links-moving.json: how far all links are, and never a link.
type moving struct {
	On    bool                 `json:"on"`
	Tried time.Time            `json:"tried,omitzero"`
	Moved int                  `json:"moved,omitempty"` // since it was asked for
	First []string             `json:"first,omitempty"` // the first ten: proven before the rest
	Ten   time.Time            `json:"ten,omitzero"`    // when they were all there
	Went  bool                 `json:"went,omitempty"`  // and that they were
	Fails int                  `json:"fails,omitempty"` // one after the other
	Why   string               `json:"why,omitempty"`   // it stopped by itself
	Done  bool                 `json:"done,omitempty"`  // every one that can go is there
	Stays map[string]time.Time `json:"stays,omitempty"` // those that can't go, and when that was seen
	Busy  time.Time            `json:"busy,omitzero"`   // a round is writing its links, since then
}

func movingPath(root string) string { return filepath.Join(root, "data", "links-moving.json") }

// loadMoving is off where there is no record, or none that can be read.
func loadMoving(root string) moving {
	b, err := lockedfile.Read(movingPath(root))
	if err != nil {
		return moving{}
	}
	return readMoving(b)
}

func readMoving(b []byte) (r moving) {
	if json.Unmarshal(b, &r) != nil {
		return moving{}
	}
	return r
}

// changeMoving changes the record as it is now, with nobody else changing it meanwhile. One that can't be read is
// as none.
func changeMoving(root string, change func(r *moving) bool) error {
	return lockedfile.Update(movingPath(root), 0o600, func(old []byte) ([]byte, bool) {
		r := readMoving(old)
		if !change(&r) {
			return nil, false
		}
		data, _ := json.Marshal(r)
		return append(data, '\n'), true
	})
}

// keep saves what a round knows, if the record is still the one it began with (was: when the round before it was).
// Stopped or asked for anew meanwhile, it isn't put back: only that the round writes no more is.
func (r moving) keep(root string, was time.Time) (kept bool, err error) {
	err = changeMoving(root, func(cur *moving) bool {
		if !cur.Tried.Equal(was) {
			return false
		}
		if kept = cur.On; kept {
			*cur = r
		} else {
			cur.Busy = time.Time{}
		}
		return true
	})
	return kept && err == nil, err
}

func (r moving) due(now time.Time) bool {
	every := manyEvery
	if r.Done {
		every = manyNew
	}
	gap := now.Sub(r.Tried)
	return r.On && (gap < 0 || gap >= every) && (r.Ten.IsZero() || r.Went || now.Sub(r.Ten) >= manyProve || now.Before(r.Ten))
}

// went is what a round did.
type went struct {
	Done    bool   // the last one that can go went
	Stopped string // it stopped by itself, and why
}

// library is each link's first line by its path, in the library's order. Far fewer than the last check found is a drive
// that is away.
func (m mover) library(ctx context.Context) (found []links.LinkFile, line map[string]string, err error) {
	out, err := m.read(ctx)
	if err != nil {
		return nil, nil, err
	}
	found, line = links.ParseLibrary(out), map[string]string{}
	if len(found) < m.expect-m.expect/10 {
		return nil, nil, errors.New("the library can't be read, or not all of it")
	}
	for l := range strings.Lines(string(out)) {
		if p, body, ok := strings.Cut(strings.TrimSuffix(l, "\n"), "\t"); ok {
			line[p] = body
		}
	}
	return found, line, nil
}

// some moves a few more, when it is time.
func (m mover) some(ctx context.Context, now time.Time) (did went, err error) {
	rec := loadMoving(m.root)
	if !rec.due(now) || !m.calm(ctx) {
		return did, nil
	}
	was := rec.Tried
	rec.Tried = now
	if kept, err := rec.keep(m.root, was); !kept {
		return did, err // not kept, it would be done every minute
	}
	stop := func(why string) (went, error) {
		rec.On, rec.Why = false, why
		kept, err := rec.keep(m.root, now)
		if kept {
			did.Stopped = why
		}
		return did, err
	}
	found, line, err := m.library(ctx)
	if err != nil {
		return did, err
	}
	if !rec.Ten.IsZero() && !rec.Went {
		for _, p := range rec.First {
			if l := line[p]; m.own.Has(l) && !m.opens(ctx, l) {
				if ctx.Err() != nil {
					return did, ctx.Err()
				}
				return stop(stopFirst)
			}
		}
		rec.Went, rec.First = true, nil
	}
	room := manyAtOnce
	if !rec.Went {
		room = min(room, manyFirst-rec.Moved)
	}
	// Those never looked at first, then the ones looked at longest ago: many that can't go keep none waiting.
	slices.SortStableFunc(found, func(a, b links.LinkFile) int { return rec.Stays[a.Path].Compare(rec.Stays[b.Path]) })
	var going []links.Resign
	left, away, looked := false, false, 0
	stays := map[string]time.Time{}
	for _, l := range found {
		if m.own.Has(line[l.Path]) {
			continue
		}
		at, before := rec.Stays[l.Path]
		if gap := now.Sub(at); before && gap >= 0 && gap < manyAgain {
			stays[l.Path] = at
			continue
		}
		// later leaves it for another round.
		later := func() {
			if before {
				stays[l.Path] = at
			} else {
				left = true
			}
		}
		if len(going) >= room || looked >= manyLook || away || rec.Fails >= manyFails {
			later()
			continue
		}
		looked++
		r, err := m.there(ctx, l, line[l.Path])
		switch {
		case ctx.Err() != nil:
			return did, ctx.Err()
		case err == nil:
			going, rec.Fails = append(going, r), 0
		case errors.Is(err, errStays):
			stays[l.Path] = now
		case errors.Is(err, errShut):
			stays[l.Path] = now
			if !before { // the same one again says nothing new of the player
				rec.Fails++
			}
		default: // TorBox can't be asked, or a setting read: no fault of the link's
			away = true
			later()
		}
	}
	rec.Stays = stays
	var werr error
	if len(going) > 0 {
		rec.Busy = time.Now() // who stops it, or sends them back, waits for these
		if kept, err := rec.keep(m.root, now); !kept {
			return did, err
		}
		var done []string
		done, werr = m.give(ctx, going)
		rec.Busy = time.Time{}
		for _, r := range going {
			if !slices.Contains(done, r.Path) {
				stays[r.Path] = now // it couldn't be written
			}
		}
		rec.Moved += len(done)
		if !rec.Went {
			rec.First = append(rec.First, done...)
			if rec.Moved >= manyFirst {
				rec.Ten = now
			}
		}
	}
	if rec.Fails >= manyFails {
		did, err := stop(stopFailed)
		return did, errors.Join(werr, err)
	}
	first := !left && !rec.Done
	rec.Done = !left
	kept, err := rec.keep(m.root, now)
	did.Done = first && kept
	return did, errors.Join(werr, err)
}

// opens is whether a link of the homelab's own plays at the household's address.
func (m mover) opens(ctx context.Context, line string) bool {
	v, err := links.Probe(ctx, nil, m.own.Address, line)
	return err == nil && v.Size > 0
}

// give writes those links for the homelab's own player, each one's way back first, and is which now read so.
func (m mover) give(ctx context.Context, some []links.Resign) ([]string, error) {
	if len(some) == 0 {
		return nil, nil
	}
	kept := played{}
	for _, r := range some {
		kept[playsKey(r.Now)] = strings.TrimSpace(links.Unsigned(r.Was))
	}
	if err := kept.keep(m.root); err != nil {
		return nil, err
	}
	return m.change(ctx, some)
}

// moveLinks is a round of it for this homelab, beside the looks at Decypharr's links.
func (h *Cmd) moveLinks(ctx context.Context, w *wiring.Wirer, now time.Time) error {
	env := h.EnvMap()
	a, ok := w.Apps["decypharr"]
	if !ok || a.ConfigDir == "" || h.JobRunning() || !StreamOn(env) || !loadMoving(h.Root).due(now) {
		return nil
	}
	p, err := h.player(env)
	if err != nil {
		return err
	}
	if answers(ctx, p.here, 3*time.Second) != nil {
		return nil // the watchdog says so
	}
	did, err := h.moverFor(a, env, now).some(ctx, now)
	return errors.Join(err, h.sayMoved(ctx, did))
}

func (h *Cmd) sayMoved(ctx context.Context, did went) error {
	if did.Done {
		h.Record("settings", "decypharr", history.ThisComputer, "Every link that can plays without Decypharr")
	}
	if did.Stopped != "" {
		h.Record("settings", "decypharr", history.ThisComputer, "Moving links stopped: "+did.Stopped)
		h.Alert(ctx, cli.DigestTopic, notify.Message{Kind: notify.KindLibrary, Title: "Homelab: moving links stopped", Body: stoppedWords(did.Stopped), Priority: 4, Tags: []string{"link"}})
	}
	return nil
}

// stoppedWords is why it stopped, and what that means for the ones that went.
func stoppedWords(why string) string {
	s := "It stopped by itself: " + why + ". The rest still play through Decypharr."
	if why == stopFirst {
		s += " The ones that moved may not play. To send them back: homelab links stream --back-all --apply"
	}
	return s
}

// moveAll is homelab links stream --move-all.
func (h *Cmd) moveAll(ctx context.Context, apply bool) error {
	if !StreamOn(h.EnvMap()) {
		return errOff
	}
	m, err := h.mover(ctx)
	if err != nil {
		return err
	}
	return h.allWith(ctx, m, apply)
}

func (h *Cmd) allWith(ctx context.Context, m mover, apply bool) error {
	if loadMoving(m.root).On {
		h.UI.Info("They are moving already")
		return nil
	}
	found, line, err := m.library(ctx)
	if err != nil {
		return err
	}
	own := 0
	for _, l := range found {
		if m.own.Signed(line[l.Path]) {
			own++
		}
	}
	if own == 0 {
		return errors.New(`move one title first, and watch it on each device: homelab links stream --move "part of a title" --apply`)
	}
	h.UI.Info("%d links still play through Decypharr. Ten go first; if those still open a day later, the rest follow, a few at a time while nothing plays.", len(found)-own)
	h.UI.Info("It stops by itself if three in a row don't open. To stop it: homelab links stream --stop")
	if err := h.GoAhead(apply, "\nMove them?"); err != nil {
		return err
	}
	// Those that couldn't go stay put aside: asked for again after a stop, it goes on past them.
	if err := changeMoving(m.root, func(r *moving) bool {
		*r = moving{On: true, Stays: r.Stays, Busy: r.Busy}
		return true
	}); err != nil {
		return err
	}
	h.Record("settings", "decypharr", h.Who(), "Links started to move from Decypharr")
	h.UI.OK("They start to move within half an hour")
	return nil
}

// stopMoving is homelab links stream --stop: what has moved stays, and nothing more goes.
func (h *Cmd) stopMoving() error {
	if !loadMoving(h.Root).On {
		h.UI.Info("Nothing is moving")
		return nil
	}
	if err := h.noMore(); err != nil {
		return err
	}
	h.Record("settings", "decypharr", h.Who(), "Moving links stopped")
	h.UI.OK("Stopped. What has moved stays; homelab links stream --back-all returns it")
	return nil
}

// noMore is that no round begins. One under way may still be writing its last few: see settled.
func (h *Cmd) noMore() error {
	return changeMoving(h.Root, func(r *moving) bool {
		on := r.On
		r.On = false
		return on
	})
}

// settled waits for a round that is writing its links, so that a look after it sees them all.
func (h *Cmd) settled(ctx context.Context) error {
	for {
		busy := loadMoving(h.Root).Busy
		if gap := time.Since(busy); busy.IsZero() || gap < 0 || gap > manyWrites {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// backAll is homelab links stream --back-all.
func (h *Cmd) backAll(ctx context.Context, apply bool) error {
	m, err := h.mover(ctx)
	if err != nil {
		return err
	}
	return h.allBackWith(ctx, m, apply)
}

// allBackWith returns every link to Decypharr, now and not by and by: it is for when something is wrong. Cut short, it
// goes on where it was when it is asked again.
func (h *Cmd) allBackWith(ctx context.Context, m mover, apply bool) error {
	look := func() (its []links.LinkFile, line map[string]string, err error) {
		found, line, err := m.library(ctx)
		for _, l := range found {
			if m.own.Has(line[l.Path]) {
				its = append(its, l)
			}
		}
		return its, line, err
	}
	its, _, err := look()
	if err != nil {
		return err
	}
	if rec := loadMoving(h.Root); len(its) == 0 && !rec.On && rec.Busy.IsZero() {
		h.UI.Info("Decypharr plays them all")
		return h.forgetMoving()
	}
	h.UI.Info("%d links go back to Decypharr, each once it opens there.", len(its))
	if err := h.GoAhead(apply, "\nGo back?"); err != nil {
		return err
	}
	// More may have gone since that look, and a round may be writing some now. None begins after this.
	if err := errors.Join(h.noMore(), h.settled(ctx)); err != nil {
		return err
	}
	n, tried := 0, map[string]bool{}
	var errs error
	for {
		var line map[string]string
		if its, line, err = look(); err != nil {
			return errors.Join(errs, err)
		}
		var next []links.LinkFile
		for _, l := range its {
			if !tried[l.Path] {
				next = append(next, l)
				tried[l.Path] = true
			}
		}
		if len(next) == 0 {
			break // a fresh look, and nothing in it that can go back
		}
		all := n + len(its)
		for part := range slices.Chunk(next, backAtOnce) {
			var some []links.Resign
			for _, l := range part {
				if r, err := m.back(ctx, l, line[l.Path]); err == nil {
					some = append(some, r)
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
			}
			done, err := m.change(ctx, some)
			n += len(done)
			errs = errors.Join(errs, err)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			h.UI.Info("%d of %d", n, all)
		}
	}
	h.Record("settings", "decypharr", h.Who(), fmt.Sprintf("%d links play through Decypharr again", n))
	if err := h.forgetMoving(); err != nil {
		return err
	}
	if len(its) > 0 {
		return errors.Join(fmt.Errorf("%d of %d stay with the homelab's player: Decypharr doesn't play them any more, or they couldn't be written", len(its), n+len(its)), errs)
	}
	h.UI.OK("Decypharr plays them all again")
	return nil
}

func (h *Cmd) forgetMoving() error {
	if err := os.Remove(movingPath(h.Root)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
