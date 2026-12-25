//go:build !darwin || cgo

package tray

import (
	"context"
	"runtime"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/savings"
	"github.com/Snooper42/homelab-wizard/internal/selfupdate"
	"github.com/Snooper42/homelab-wizard/internal/updates"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
)

// Reading is what the menu shows, read once a minute and on each change
// the engine reports. A line that is "" is hidden.
type Reading struct {
	Summary   string // the first line: how many apps run, or why they cannot be read
	Dot       Dot    // beside it
	Read      bool   // the homelab was read (the runtime answered)
	Needs     int    // how many need a look
	Looks     []string
	Attention bool    // something needs a look: the icon's dot
	Entries   []Entry // Open an app
	Savings   string  // what the running apps replace a year, for the tooltip
	// Updates is whether nightly updates run; nil when Status was not read.
	Updates                        *updates.State
	Backup, Update, Failing, Alert string
	BackupDot                      Dot    // the backup line's tick, or dot once late
	FailingTip                     string // the failing checks by name
}

// read takes the reading for the homelab at root, its apps' categories
// from c (nil: one list); found is the last look for updates; pushed is
// the agent's Status sent with a change (nil: read it)
// was found.
func read(ctx context.Context, root string, c *catalog.Catalog, found Found, now time.Time, pushed *api.Status) Reading {
	var r Reading
	// The reading the window shares (the agent's, sent with the change
	// when there was one), then the pages.
	var st api.Status
	var err error
	if pushed != nil {
		st = *pushed
	} else {
		st, err = core.StatusNow(ctx, root)
	}
	if err == nil && st.Checking {
		api.Probe(ctx, st.Apps)
	}
	if err != nil {
		r.Summary, r.Dot = shorten(err.Error(), 70), DotDown
	} else {
		r.Read = true
		r.Needs = NeedsALook(st)
		r.Attention = r.Needs > 0
		r.Summary, r.Dot = Summary(st), SummaryDot(st)
		r.Looks = Looks(st, lookSlots)
		if st.Savings > 0 {
			r.Savings = savings.Dollars(st.Savings)
		}
		r.Entries = Entries(st, c, slots)
		r.Updates = &st.Updates
	}
	if o := backup.Read(root, nil, core.Env(root), now); !o.LastRun.IsZero() {
		r.Backup = BackupTitle(o.LastRun, now, runtime.GOOS == "linux")
		r.BackupDot = BackupDot(o.LastRun, now)
	}
	r.Update = UpdateItem(found)
	watch := health.LoadState(health.StatePath(root)).Summary()
	r.Failing, r.FailingTip = WatchdogTitle(watch), WatchdogTip(watch)
	if events, err := core.RecentAlerts(ctx, root); err == nil && len(events) > 0 {
		r.Alert = AlertTitle(events[0], now)
	}
	agree(&r, len(watch.Failing))
	return r
}

// agree has the line under the first agree with the lines below it
// (DEV-22: it said "All healthy" above "Media: something needs a look"):
// each failing check and the newest alert need a look too, and so the dots.
func agree(r *Reading, failing int) {
	if !r.Read {
		return
	}
	r.Needs += failing
	if r.Alert != "" {
		r.Needs++
	}
	r.Attention = r.Needs > 0
	if r.Needs > 0 && r.Dot == DotOK {
		r.Dot = DotLook
	}
}

// look asks GitHub for the homelab files and a newer build of the app, as
// the app's own look does, while the window is closed.
func look(ctx context.Context, root string) Found {
	f := Found{Looked: time.Now()}
	version := ""
	if c, err := upgrade.Inspect(ctx, root, true); err == nil {
		f.Ready = c.Behind > 0 && c.Ahead == 0 && !c.Kit
		if c.NewVersion != c.Version {
			version = c.NewVersion
		}
	}
	if r, err := selfupdate.For(ctx, Repo, upgrade.Channel(root)); err == nil && r.Newer(Commit) && selfupdate.CanInstall(r) {
		f.Ready = true
		if r.Version != "" {
			version = strings.TrimPrefix(r.Version, "v")
		}
	}
	if f.Ready {
		f.Version = version
	}
	return f
}

// NeedsALook counts the apps that need a look: unwell, not answering, or
// baseline apps that are not running.
func NeedsALook(st api.Status) int {
	n := st.Missing
	for _, a := range st.Apps {
		if a.Health == "unhealthy" || a.Health == "restarting" || a.NotAnswering != "" {
			n++
		}
	}
	return n
}
