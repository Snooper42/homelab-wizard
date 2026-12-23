// Package digest writes the weekly summary the nightly backup sends on
// Sundays: how the apps, the watchdog's other checks, backups, off-site
// jobs, and restore test are doing, the updates waiting, and the savings, so a quiet week is a
// confirmed one rather than an unknown.
package digest

import (
	"fmt"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/crowdsec"
	"github.com/Snooper42/homelab-wizard/internal/diskhealth"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/health"
)

// Input is what the summary reads.
type Input struct {
	Status   *api.Status // nil when the container runtime is not running
	Backups  backup.Overview
	Jobs     []duplicati.Job
	JobsErr  error           // why the off-site jobs could not be read
	Behind   int             // homelab changes waiting on GitHub
	Watchdog *health.Summary // its last run; nil when not read
	// What CrowdSec caught this week; nil when it or the proxy is not
	// running. Whether bans are enforced is the watchdog's to say.
	Protection *crowdsec.Protection
	// The disks the homelab writes to; nil when not read.
	Disks []diskspace.Volume
	// Grew are the folders that grew most this week (diskspace.Grown),
	// largest first; none when DIGEST_GROWTH is off or nothing grew.
	Grew []diskspace.Measure
	// Each drive's health report; nil when smartctl is not installed.
	Drives   []diskhealth.Disk
	Now      time.Time
	Currency func(float64) string // formats the yearly savings
	// New is a homelab in its first week (setup.Grace): what is not set up
	// yet is listed as still to set up (◦), not counted as needing a look.
	New bool
	// Finances are Finances' lines (finance.WeekLines), at the end; none
	// with no plan typed in.
	Finances []string
}

// Summary is the week's title and body, and how many things need a look.
func Summary(in Input) (title, body string, problems int) {
	s := &summary{in: in, listed: map[string]bool{}}
	s.apps()
	s.watchdog()
	s.backups()
	s.offsite()
	s.restore()
	s.disks()
	s.drives()
	s.extras()
	return s.title(), strings.Join(s.lines, "\n"), s.problems
}

// summary is one Summary: its lines so far, how many are problems, how
// many are things a new homelab has still to set up, and the apps the
// first line names.
type summary struct {
	in       Input
	lines    []string
	problems int
	toSet    int
	listed   map[string]bool
}

// add is a line that is well, or a problem.
func (s *summary) add(problem bool, format string, args ...any) {
	mark := "✓ "
	if problem {
		mark, s.problems = "• ", s.problems+1
	}
	s.lines = append(s.lines, mark+fmt.Sprintf(format, args...))
}

// setUp is a line about something a new homelab has not set up yet.
func (s *summary) setUp(format string, args ...any) {
	if !s.in.New {
		s.add(true, format, args...)
		return
	}
	s.toSet++
	s.lines = append(s.lines, "◦ "+fmt.Sprintf(format, args...))
}

func (s *summary) apps() {
	in := s.in
	if in.Status == nil {
		s.add(true, "The container runtime is not running")
	} else {
		running, total := 0, 0
		var unwell []string
		for _, a := range in.Status.Apps {
			total++
			switch {
			case a.State == "running" && a.Health != "unhealthy" && a.Health != "restarting":
				running++
			case a.State == "running":
				running++
				unwell = append(unwell, a.Name+" ("+a.Health+")")
				s.listed[a.ID] = true
			case a.State == "missing":
				unwell = append(unwell, a.Name+" (not running)")
				s.listed[a.ID] = true
			default:
				total-- // stopped optional apps were stopped on purpose
			}
		}
		if len(unwell) == 0 {
			s.add(false, "%d apps running and healthy", running)
		} else {
			s.add(true, "%d of %d apps well; needs a look: %s", total-len(unwell), total, strings.Join(unwell, ", "))
		}
	}
}

func (s *summary) watchdog() {
	in := s.in
	if w := in.Watchdog; w != nil {
		// Apps, database copies, Duplicati jobs, and disks have their own lines.
		var other []string
		for _, f := range w.Failing {
			if !s.listed[f.Name] && !strings.HasSuffix(f.Name, " backup") && !strings.HasPrefix(f.Name, "duplicati ") && (in.Disks == nil || !strings.HasPrefix(f.Name, "disk space ")) && (in.Drives == nil || !strings.HasPrefix(f.Name, "drive health ")) {
				other = append(other, f.Name)
			}
		}
		switch {
		case w.LastRun.IsZero():
			s.setUp("The watchdog has not run yet (Setup › Install the jobs)")
		case in.Now.Sub(w.LastRun) > time.Hour:
			s.add(true, "The watchdog has not run since %s (homelab schedule status)", w.LastRun.In(in.Now.Location()).Format("Mon 15:04"))
		case len(other) > 0:
			s.add(true, "Watchdog: failing: %s", strings.Join(other, ", "))
		default:
			s.add(false, "Watchdog: %d checks passing", w.Checks-len(w.Failing))
		}
	}
}

func (s *summary) backups() {
	o := s.in.Backups
	// A copy in state "none" is an app the backup covers that has no copy
	// yet: it is not fresh.
	fresh := 0
	var never []string
	for _, c := range o.Copies {
		switch c.State {
		case "fresh":
			fresh++
		case "none":
			never = append(never, c.Name)
		}
	}
	switch {
	case fresh == 0 && o.Stale == 0 && o.Paused == 0:
		s.setUp("No database copies yet (the nightly backup has not run)")
	case o.Stale > 0:
		var stale []string
		for _, c := range o.Copies {
			if c.State == "stale" {
				stale = append(stale, c.Name)
			}
		}
		s.add(true, "Backups: %d stale (%s)", o.Stale, strings.Join(stale, ", "))
	case len(never) > 0:
		s.setUp("Backups: %d fresh; not copied yet: %s", fresh, strings.Join(never, ", "))
	default:
		word := "copies"
		if fresh == 1 {
			word = "copy"
		}
		if o.Paused > 0 {
			s.add(false, "Backups: %d %s fresh; %d paused while their apps wait for a drive", fresh, word, o.Paused)
		} else {
			s.add(false, "Backups: %d %s, all fresh", fresh, word)
		}
	}
	if !o.DestinationOK {
		s.setUp("The backup folder (Settings › Backups go to) is not set, or not found")
	}
}

func (s *summary) offsite() {
	in := s.in
	switch {
	case in.JobsErr != nil:
		s.add(true, "Off-site jobs: %v", in.JobsErr)
	case len(in.Jobs) == 0:
		s.setUp("Off-site jobs: none yet (Setup › Create the backup jobs)")
	default:
		var bad []string
		for _, j := range in.Jobs {
			if j.State == "failed" || j.State == "stale" {
				bad = append(bad, j.Name)
			}
		}
		if len(bad) == 0 {
			s.add(false, "Off-site jobs: all %d ran", len(in.Jobs))
		} else {
			s.add(true, "Off-site jobs need a look: %s", strings.Join(bad, ", "))
		}
	}
}

// restore covers the restore test and the vault export.
func (s *summary) restore() {
	in, o := s.in, s.in.Backups
	if f, failed := o.RestoreTest.LastFailed(); failed {
		s.add(true, "The last restore test failed (%s): %s", days(in.Now.Sub(f.When)), f.Summary)
	} else if t := o.RestoreTest.LastTest; t.IsZero() {
		s.setUp("No restore test yet (Backups › Test a restore)")
	} else if o.RestoreDue {
		s.add(true, "Restore test due: the last was %s", days(in.Now.Sub(t)))
	} else if d := o.RestoreTest.LastTook(); d > 0 {
		s.add(false, "Restore proven %s, in %s", days(in.Now.Sub(t)), shortDuration(d))
	} else {
		s.add(false, "Restore proven %s", days(in.Now.Sub(t)))
	}
	if len(o.PlainExports) > 0 {
		s.add(true, "Delete the readable vault export in recovery-staging/secrets")
	} else if o.VaultDue {
		s.setUp("Vault export due (Backups › Password vault export)")
	}
}

func (s *summary) disks() {
	in := s.in
	if len(in.Disks) > 0 {
		var low []string
		for _, v := range in.Disks {
			if v.Low() {
				low = append(low, fmt.Sprintf("%s, %s", v.Label(), v.Describe()))
			}
		}
		switch least := diskspace.Lowest(in.Disks)[0]; {
		case len(low) > 0:
			s.add(true, "Disk space low: %s", strings.Join(low, "; "))
		case len(in.Disks) == 1:
			s.add(false, "Disk space: %s", least.Describe())
		default:
			s.add(false, "Disk space: at least %s free on each of %d disks", diskspace.Size(least.Free), len(in.Disks))
		}
	}
	// Where the space went: the two or three folders that grew most.
	if len(in.Grew) > 0 {
		s.add(false, "Grew most this week: %s", diskspace.GrowthWords(in.Grew, 3))
	}
}

func (s *summary) drives() {
	in := s.in
	if len(in.Drives) > 0 {
		var failing, worn []string
		passing := 0
		for _, d := range in.Drives {
			switch {
			case d.Failing():
				failing = append(failing, d.Label())
			case !d.Readable:
			case len(d.Warnings) > 0:
				worn = append(worn, fmt.Sprintf("%s (%s)", d.Label(), strings.Join(d.Warnings, ", ")))
			default:
				passing++
			}
		}
		switch {
		case len(failing) > 0:
			s.add(true, "Drive failing: %s; copy what matters off it now", strings.Join(failing, ", "))
		case len(worn) > 0:
			s.add(true, "Drive wearing: %s; plan to replace it", strings.Join(worn, "; "))
		case passing > 0:
			s.add(false, "Drive health: %d passing", passing)
		}
	}
}

// extras are the lines with no mark: attacks caught, updates waiting,
// savings, and the finances.
func (s *summary) extras() {
	in := s.in
	if p := in.Protection; p != nil && p.Week > 0 {
		word := "attacks"
		if p.Week == 1 {
			word = "attack"
		}
		s.lines = append(s.lines, fmt.Sprintf("CrowdSec caught %d %s this week", p.Week, word))
	}
	if in.Behind > 0 {
		s.lines = append(s.lines, fmt.Sprintf("↑ %d homelab update(s) waiting: Setup › Update", in.Behind))
	}
	if in.Status != nil && in.Status.Savings > 0 && in.Currency != nil {
		s.lines = append(s.lines, "Replacing "+in.Currency(in.Status.Savings)+" a year in subscriptions")
	}
	if len(in.Finances) > 0 {
		s.lines = append(s.lines, "")
		s.lines = append(s.lines, in.Finances...)
	}
}

func (s *summary) title() string {
	title := "Homelab this week: all well"
	if s.problems == 0 && s.toSet > 0 {
		title = fmt.Sprintf("Homelab this week: getting started, %d still to set up (Setup)", s.toSet)
	}
	if s.problems == 1 {
		title = "Homelab this week: 1 thing needs a look"
	} else if s.problems > 1 {
		title = fmt.Sprintf("Homelab this week: %d things need a look", s.problems)
	}
	return title
}

// Due says whether this week's summary should go now: on Sundays, once, or
// after a Sunday this machine was off. The first one waits for a Sunday.
func Due(now, lastSent time.Time) bool {
	if lastSent.IsZero() {
		return now.Weekday() == time.Sunday
	}
	sunday := time.Date(now.Year(), now.Month(), now.Day()-int(now.Weekday()), 0, 0, 0, 0, now.Location())
	return lastSent.Before(sunday)
}

// shortDuration is how long something took: "50 seconds", "4 minutes".
func shortDuration(d time.Duration) string {
	if d < 2*time.Minute {
		return fmt.Sprintf("%d seconds", int(d.Seconds()))
	}
	return fmt.Sprintf("%d minutes", int(d.Round(time.Minute).Minutes()))
}

func days(d time.Duration) string {
	n := int(d.Hours() / 24)
	switch n {
	case 0:
		return "today"
	case 1:
		return "yesterday"
	}
	return fmt.Sprintf("%d days ago", n)
}
