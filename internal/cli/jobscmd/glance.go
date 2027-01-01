package jobscmd

import (
	"context"
	"errors"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/outside"
	"github.com/Snooper42/homelab-wizard/internal/turn"
)

// The watchdog confirms a failure on its second run, up to half an hour
// after an app stopped. Between its runs the agent looks each minute at what
// costs little: the containers' states, in one question to the runtime, and
// the watched addresses. What fails glanceDown looks in a row is alerted
// about at once. It only tells: restarts and rollbacks stay the watchdog's,
// at its own pace, so an app slow to start is never cut off sooner.
const (
	glanceDown = 3
	glanceUp   = 2
	glanceWait = 45 * time.Second
)

// looks counts each check's looks in a row.
type looks struct {
	last     time.Time
	down, up map[string]int
	since    map[string]time.Time
}

func (l *looks) reset() {
	l.down, l.up, l.since = map[string]int{}, map[string]int{}, map[string]time.Time{}
}

// step takes in one look, and says what is surely down and surely back.
func (l *looks) step(results []health.Result, now time.Time) (down []health.Result, back []string) {
	// The wall clock: after a night asleep, a look is not the one after the last.
	if l.down == nil || now.Round(0).Sub(l.last.Round(0)) > sleptAfter {
		l.reset()
	}
	l.last = now
	seen := map[string]bool{}
	for _, r := range results {
		seen[r.Name] = true
		if r.OK() {
			delete(l.down, r.Name)
			delete(l.since, r.Name)
			if l.up[r.Name]++; l.up[r.Name] >= glanceUp {
				back = append(back, r.Name)
			}
			continue
		}
		delete(l.up, r.Name)
		if l.down[r.Name]++; l.down[r.Name] == 1 {
			l.since[r.Name] = now
		}
		if l.down[r.Name] >= glanceDown {
			down = append(down, r)
		}
	}
	for name := range l.down {
		if !seen[name] {
			delete(l.down, name)
			delete(l.since, name)
		}
	}
	return down, back
}

func (a *agentRun) glance(now time.Time) {
	if a.glancing.CompareAndSwap(false, true) {
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			defer a.glancing.Store(false)
			a.h.glance(a.ctx, &a.looks, now)
		}()
	}
}

// glance is one look. None while a job has the turn, which stops and starts
// apps itself, nor after homelab quit.
func (h *Cmd) glance(ctx context.Context, l *looks, now time.Time) {
	if _, busy := turn.First(h.Root); busy || h.Quitted() {
		l.reset()
		return
	}
	look, cancel := context.WithTimeout(ctx, glanceWait)
	defer cancel()
	w := &watchRun{h: h, env: h.EnvMap(), now: now, glance: true}
	was := health.LoadState(health.StatePath(h.Root))
	var err error
	var theirs []health.Result // someone else's text, bound for an alert (outsideChecks)
	if w.client, err = h.Docker(look); err == nil {
		var containers []docker.Container
		if containers, err = w.client.Containers(look); err == nil {
			w.engineUp = true
			w.results, _, _ = h.appChecks(look, containers, w.env, was, false)
			theirs = outside.Watched(h.Root, containers)
		}
	}
	// The runtime not answering is the watchdog's to say, not every app's.
	theirs = append(theirs, outside.CheckAddresses(look, h.Root, "", now)...)
	if look.Err() != nil {
		return
	}
	if _, busy := turn.First(h.Root); busy { // one began meanwhile
		l.reset()
		return
	}
	for i, r := range theirs {
		if r.Err != nil {
			theirs[i].Err = errors.New(h.Serve().PhoneLog(r.Err.Error()))
		}
	}
	w.results = append(w.results, theirs...)
	down, back := l.step(w.results, now)
	news := false
	for _, r := range down {
		news = news || !was.Confirmed(r.Name)
	}
	for _, name := range back {
		news = news || was.Confirmed(name)
	}
	if !news {
		return
	}
	if err := health.UpdateState(health.StatePath(h.Root), func(s *health.State) {
		w.failed, w.recovered = s.Glance(down, l.since, back, now)
		w.state = *s
	}); err != nil {
		h.UI.Warn("could not save watchdog state: %v", err)
	}
	w.alertChanges(ctx)
}
