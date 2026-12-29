package maccheck

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/crowdsec"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/started"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// proxyGuards is whether the proxy, built on this machine, runs and takes CrowdSec's bans.
func proxyGuards(ctx context.Context, m *Machine) Result {
	if _, up := m.App(crowdsec.Proxy); !up {
		return notInstalled
	}
	c, up := m.App(crowdsec.App)
	if !up {
		return cantTell("the proxy runs; CrowdSec doesn't")
	}
	out, err := m.Exec(ctx, c.Name, crowdsec.ListCommand...)
	if err != nil {
		return cantTell("the proxy runs; CrowdSec didn't list it")
	}
	if fine, _ := crowdsec.Verdict(out, m.Now); !fine {
		return no("the proxy runs, and doesn't take CrowdSec's bans")
	}
	return ok("the proxy runs and takes CrowdSec's bans")
}

// pythonInside is whether the app's own Python is there and starts.
func pythonInside(ctx context.Context, m *Machine) Result {
	path := m.Python()
	if path == "" {
		return cantTell("this copy of the app brings no Python")
	}
	out, err := m.Run(ctx, path, "--version")
	v := regexp.MustCompile(`^Python (\d+\.\d+)`).FindSubmatch(out)
	if err != nil || v == nil {
		return no("the app's own Python doesn't start")
	}
	return ok("the app's own Python %s starts", v[1])
}

// drivesRead is whether every running app that uses an external drive still reads it. An app that can't be asked has
// lost nothing as far as anyone can tell, so what is said is how many lost it, not how many read it.
func drivesRead(ctx context.Context, m *Machine) Result {
	if !m.Up {
		return noDocker
	}
	use, lost := 0, 0
	for _, c := range m.Containers {
		uses, gone := m.Drive(ctx, c)
		if ctx.Err() != nil {
			return cantTell("the apps' drive took too long to read")
		}
		if uses {
			use++
		}
		if gone {
			lost++
		}
	}
	switch {
	case use == 0:
		return cantTell("no running app uses an external drive that is here")
	case lost > 0:
		return no("%d of %d apps lost their drive", lost, use)
	}
	return ok("none of %d apps lost its drive", use)
}

// removedGone is whether a removed app's helpers went with it.
func removedGone(_ context.Context, m *Machine) Result {
	if !m.Up {
		return noDocker
	}
	removed := applist.Removed.Load(m.Root, nil)
	if len(removed) == 0 {
		return cantTell("no app was removed")
	}
	var here []string
	for _, c := range m.Containers {
		if strings.HasPrefix(c.Project(), "homelab") {
			here = append(here, c.Service())
		}
	}
	left := len(m.Helpers(removed, here))
	for _, id := range removed {
		if slices.Contains(here, id) {
			left++
		}
	}
	if left > 0 {
		return no("%d containers of a removed app are left", left)
	}
	return ok("%d apps removed, no container of theirs left", len(removed))
}

// vpnAppsBack is whether what shares Gluetun's network came back after homelab last restarted it.
func vpnAppsBack(_ context.Context, m *Machine) Result {
	vpn, up := m.App("gluetun")
	if !up {
		return notInstalled
	}
	inside, back := 0, 0
	for _, c := range m.Containers {
		if shares, _ := c.SharesWith(m.Containers); !shares {
			continue
		}
		inside++
		if c.Running && c.StartedAt.After(vpn.StartedAt) {
			back++
		}
	}
	switch why := started.Load(started.Path(m.Root)).Why("gluetun", vpn.StartedAt); {
	case inside == 0:
		return cantTell("no app uses the VPN's network now")
	case why == "":
		return cantTell("Gluetun wasn't restarted by homelab since this computer started")
	case back < inside:
		// One at rest, or stopped by a person, is meant to be down.
		held := stopped.Load(stopped.Path(m.Root))
		for _, c := range m.Containers {
			if shares, _ := c.SharesWith(m.Containers); shares && !c.Running && held.Has(c.Service()) {
				inside--
			}
		}
		if inside == 0 {
			return cantTell("the VPN's apps are all at rest")
		}
		if back < inside {
			return no("%d of %d apps came back after Gluetun's restart", back, inside)
		}
	}
	return ok("%d of %d apps came back after Gluetun's restart, %d hours ago", back, inside, m.hours(vpn.StartedAt))
}

var bootSec = regexp.MustCompile(`\bsec = (\d+)`)

// oneAtLogin is whether Login Items has Homelab Wizard alone and that carried through a restart of the machine.
func oneAtLogin(ctx context.Context, m *Machine) Result {
	r := loginItem(ctx, m)
	if r.State != OK {
		return r
	}
	var note struct {
		Result string    `json:"result"`
		At     time.Time `json:"at"`
	}
	if !jsonFile(loginNote(m), &note) || note.Result != "registered" || note.At.IsZero() {
		return cantTell("%s; when it moved there isn't noted", r.Words)
	}
	out, err := m.Run(ctx, "sysctl", "-n", "kern.boottime")
	sec := bootSec.FindSubmatch(out)
	if err != nil || sec == nil {
		return cantTell("%s; the last restart couldn't be read", r.Words)
	}
	n, _ := strconv.ParseInt(string(sec[1]), 10, 64)
	boot := time.Unix(n, 0)
	if boot.Before(note.At) {
		return cantTell("%s; not restarted since", r.Words)
	}
	return ok("%s, and does after a restart %d hours ago", r.Words, m.hours(boot))
}

// nightLook is the hour the download apps look for new things by themselves (mediacmd).
const nightLook = 1

// restAfterRequest is whether the download apps ran for the newest request and went back to rest that same day, before
// their look at night, which would have started them anyway.
func restAfterRequest(ctx context.Context, m *Machine) Result {
	c, up := m.App("seerr")
	if !up {
		return notInstalled
	}
	rec := media.LoadRecord(m.Root)
	if !rec.ArrResting || rec.ArrRested.IsZero() {
		return cantTell("the download apps run now")
	}
	var newest struct {
		Results []struct {
			Created time.Time `json:"createdAt"`
		} `json:"results"`
	}
	if !m.seerr(ctx, c, "/request?take=1&sort=added", &newest) {
		return cantTell("they rest; Seerr didn't say when it was last asked")
	}
	if len(newest.Results) == 0 {
		return cantTell("they rest; nothing was asked for")
	}
	asked := newest.Results[0].Created.In(m.Now.Location())
	night := time.Date(asked.Year(), asked.Month(), asked.Day(), nightLook, 0, 0, 0, asked.Location())
	if !night.After(asked) {
		night = night.AddDate(0, 0, 1)
	}
	switch rested := rec.ArrRested; {
	case rested.Before(asked):
		return cantTell("they rest, and didn't run since the newest request %d hours ago", m.hours(asked))
	case rested.After(night):
		return cantTell("they rest; the last time they ran was at night, not for a request")
	}
	return ok("they ran for a request %d hours ago, and rest again", m.hours(asked))
}

// openedByAddress is whether apps asleep started when their address was opened, by the agent's log.
func openedByAddress(_ context.Context, m *Machine) Result {
	opened, failed, read := 0, 0, false
	for _, f := range []string{"agent.1.log", "agent.log"} {
		b, err := os.ReadFile(filepath.Join(m.Root, "scripts", "logs", f)) // #nosec G304 -- the homelab's own log
		if err != nil {
			continue
		}
		read = true
		var waits [][]byte // the names of those starting now
		for _, line := range bytes.Split(b, []byte("\n")) {
			if name, _, is := bytes.Cut(line, []byte(" was opened by its address: starting it")); is {
				opened++
				waits = append(waits, name)
			} else if name, _, is := bytes.Cut(line, []byte(" didn't start: ")); is && slices.ContainsFunc(waits, func(w []byte) bool { return bytes.Equal(w, name) }) {
				failed++
			}
		}
	}
	switch {
	case !read:
		return cantTell("the background log couldn't be read")
	case opened == 0:
		return cantTell("no app asleep was opened by its address yet")
	case failed > 0:
		return no("%d opened by their address, %d didn't start", opened, failed)
	}
	return ok("%d opened by their address, all started", opened)
}

// tidyStays is whether Library found nothing more to set right once Fix all was done.
func tidyStays(ctx context.Context, m *Machine) Result {
	f, looked := m.Tidy(ctx)
	if f == nil {
		return cantTell("no library was read here")
	}
	if f.Last == nil {
		checked := 0
		for _, d := range f.Tried {
			if d.Checked {
				checked++
			}
		}
		return cantTell("Fix all wasn't pressed; %d tried one by one, %d of them checked", len(f.Tried), checked)
	}
	done, failed := 0, 0
	for _, p := range f.Last.Parts {
		if !p.Undone {
			done += p.Done
			failed += p.Failed
		}
	}
	sum := strconv.Itoa(done) + " set right, " + strconv.Itoa(failed) + " not, " + strconv.Itoa(len(f.Stuck)) + " under Not fixed"
	switch {
	case f.Now != "":
		return cantTell("Fix all is running")
	case f.Cut || f.Last.Stopped:
		return cantTell("Fix all didn't reach its end; %s", sum)
	case !looked.After(f.Last.At) || m.Now.Sub(f.Last.At) < 3*time.Hour:
		return cantTell("%s; not looked at again the morning after", sum)
	case f.Unlooked:
		return cantTell("%s; one library was never looked at", sum)
	case f.Count > 0:
		return no("%s; %d found again", sum, f.Count)
	}
	return ok("%s; nothing found again", sum)
}
