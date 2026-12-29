package jobscmd

import (
	"context"
	"maps"
	"net"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/asleep"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli/mediacmd"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/wake"
)

// restsWithPage are the download apps Library rests (mediacmd's restArr) that have a port of their own. qBittorrent and
// Prowlarr may have Gluetun's.
var restsWithPage = []string{"sonarr", "radarr", "lidarr", "bazarr"}

// wakeByAddress answers for the apps asleep, and starts one that is opened by its own address (internal/wake).
func (a *agentRun) wakeByAddress() {
	defer a.wg.Done()
	s := &wake.Server{Root: a.h.Root, Asleep: a.h.Sleepers(), Say: a.h.UI.Info,
		Start: func(_ context.Context, id string) error { return a.here("wake", "start", "--ready", id) }}
	a.wg.Add(1)
	go a.wakeByDomain(a.h.Sleepers())
	if err := s.Run(a.ctx); err != nil {
		a.h.UI.Warn("agent: opening apps by their address: %v", err)
	}
}

// wakeByDomain has each app asleep wake from its address on the household's own domain too: there the proxy goes to the
// app itself, not the port answered on here (domaincmd.WakeRoutes). Once for each app and port while the agent runs.
func (a *agentRun) wakeByDomain(asleep func() []wake.App) {
	defer a.wg.Done()
	done := map[string]int{}
	failed := false
	for {
		ports := map[string]int{}
		for _, s := range asleep() {
			_, port, _ := net.SplitHostPort(s.Addr)
			if n, _ := strconv.Atoi(port); n > 0 && done[s.ID] != n {
				ports[s.ID] = n
			}
		}
		wait := 15 * time.Second
		if len(ports) > 0 {
			switch err := a.h.Domain().WakeRoutes(a.ctx, ports); {
			case err == nil:
				maps.Copy(done, ports)
				failed = false
			case !failed && a.ctx.Err() == nil:
				a.h.UI.Warn("agent: a sleeping app doesn't open by its own domain yet: %v", err)
				failed = true
				fallthrough
			default:
				wait = 5 * time.Minute
			}
		}
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// Sleepers says which apps are asleep and where each one's page is, read again only as data/stopped.json changes, or
// each half minute, as .env may have.
func (h *Cmd) Sleepers() func() []wake.App {
	path := stopped.Path(h.Root)
	var was []wake.App
	var changed, read time.Time
	return func() []wake.App {
		var at time.Time
		if fi, err := os.Stat(path); err == nil {
			at = fi.ModTime()
		}
		if at.Equal(changed) && time.Since(read) < 30*time.Second {
			return was
		}
		changed, read, was = at, time.Now(), nil
		env := h.EnvMap()
		lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
		for id, s := range stopped.Load(path) {
			if _, may := asleep.Get(id); !(may && s.Why == asleep.Why || slices.Contains(restsWithPage, id) && s.Why == mediacmd.WhyTidy) {
				continue
			}
			if app, ok := h.Catalog.Get(id); ok {
				if addr := pageAddr(app, lookup); addr != "" {
					was = append(was, wake.App{ID: id, Name: app.Name(), Addr: addr})
				}
			}
		}
		return was
	}
}

// pageAddr is where Docker puts app's page on this computer; "" without one.
func pageAddr(app *catalog.App, lookup func(string) (string, bool)) string {
	web := app.WebContainerPort(lookup)
	for _, p := range app.Ports {
		if r, err := p.Resolve(lookup); err == nil && r.Protocol == "tcp" && r.Container == web && r.HostPort > 0 {
			return net.JoinHostPort(r.HostIP, strconv.Itoa(r.HostPort))
		}
	}
	return ""
}
