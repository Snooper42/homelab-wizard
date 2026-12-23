package digest

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/crowdsec"
	"github.com/Snooper42/homelab-wizard/internal/diskhealth"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/health"
)

func TestSummary(t *testing.T) {
	now := time.Date(2026, 10, 18, 4, 40, 0, 0, time.UTC)
	well := Input{
		Status: &api.Status{Savings: 3935.33, Apps: []api.AppStatus{
			{Name: "Vaultwarden", State: "running", Health: "healthy"}, {Name: "Immich", State: "running"},
			{Name: "Mealie", State: "stopped"},
		}},
		Backups: backup.Overview{DestinationOK: true, Copies: []backup.Copy{{Name: "Vaultwarden", State: "fresh"}},
			RestoreTest: backup.RestoreLog{LastTest: now.Add(-12 * 24 * time.Hour)}},
		Jobs:       []duplicati.Job{{Name: "Homelab Secrets", State: "ok"}},
		Watchdog:   &health.Summary{LastRun: now.Add(-10 * time.Minute), Checks: 41},
		Protection: &crowdsec.Protection{Enforced: true, Week: 14},
		Now:        now,
		Currency:   func(f float64) string { return "$3,935" },
	}
	title, body, n := Summary(well)
	if n != 0 || title != "Homelab this week: all well" {
		t.Fatalf("%q (%d):\n%s", title, n, body)
	}
	for _, want := range []string{"✓ 2 apps running and healthy", "✓ Backups: 1 copy, all fresh", "✓ Off-site jobs: all 1 ran", "✓ Restore proven 12 days ago", "✓ Watchdog: 41 checks passing", "CrowdSec caught 14 attacks this week", "Replacing $3,935 a year"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}

	bad := well
	bad.Status = &api.Status{Apps: []api.AppStatus{{Name: "Vaultwarden", State: "running", Health: "unhealthy"}, {Name: "ntfy", State: "missing"}}}
	bad.Backups.Stale, bad.Backups.Copies = 1, []backup.Copy{{Name: "Mealie", State: "stale"}}
	bad.Backups.RestoreDue = true
	bad.Backups.RestoreTest.LastTest = now.Add(-40 * 24 * time.Hour)
	bad.JobsErr = errors.New("Duplicati refused DUPLICATI_PASSWORD")
	bad.Behind = 3
	// The apps and backups the watchdog also caught are counted once.
	bad.Status.Apps[0].ID, bad.Status.Apps[1].ID = "vaultwarden", "ntfy"
	bad.Watchdog = &health.Summary{LastRun: now.Add(-10 * time.Minute), Checks: 41, Failing: []health.Failure{
		{Name: "vaultwarden"}, {Name: "mealie backup"}, {Name: "duplicati jobs"}, {Name: "crowdsec bouncer"}, {Name: "photos.example.com"}}}
	title, body, n = Summary(bad)
	if n != 5 || title != "Homelab this week: 5 things need a look" {
		t.Fatalf("%q (%d):\n%s", title, n, body)
	}
	for _, want := range []string{"• 0 of 2 apps well; needs a look: Vaultwarden (unhealthy), ntfy (not running)", "• Backups: 1 stale (Mealie)", "• Off-site jobs: Duplicati refused", "• Restore test due: the last was 40 days ago", "• Watchdog: failing: crowdsec bouncer, photos.example.com", "↑ 3 homelab update(s) waiting"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}

	if title, _, n := Summary(Input{Now: now}); n < 3 || !strings.Contains(title, "need a look") {
		t.Errorf("nothing set up: %q %d", title, n)
	}
	for _, c := range []struct {
		w    health.Summary
		want string
	}{
		{health.Summary{}, "• The watchdog has not run yet"},
		{health.Summary{LastRun: now.Add(-5 * time.Hour), Checks: 41}, "• The watchdog has not run since Sat 23:40"},
	} {
		in := well
		in.Watchdog = &c.w
		if _, body, _ := Summary(in); !strings.Contains(body, c.want) {
			t.Errorf("missing %q in:\n%s", c.want, body)
		}
	}

	// Disks: the least free space when all have room; a low one counted
	// once, though the watchdog also fails it.
	const gb = 1_000_000_000 // as the words count it, the Finder's
	roomy := diskspace.Volume{Names: []string{"homelab folder", "backups"}, Free: 412 * gb, Total: 994 * gb}
	media := diskspace.Volume{Names: []string{"photos", "media"}, Free: 1600 * gb, Total: 3600 * gb}
	disks := well
	disks.Disks = []diskspace.Volume{roomy}
	if _, body, _ := Summary(disks); !strings.Contains(body, "✓ Disk space: 412 GB free of 994 GB (41%)") {
		t.Errorf("one disk:\n%s", body)
	}
	disks.Disks = []diskspace.Volume{media, roomy}
	if _, body, _ := Summary(disks); !strings.Contains(body, "✓ Disk space: at least 412 GB free on each of 2 disks") {
		t.Errorf("two disks:\n%s", body)
	}
	// What grew this week (the owner, Dec 2): the three that grew most, named; none, no line.
	grew := disks
	grew.Grew = []diskspace.Measure{{Name: "TV", Bytes: 12 * gb}, {Name: "Music", Bytes: 3 * gb}, {Name: "Lidarr", Bytes: 2 * gb}, {Name: "Navidrome", Bytes: gb}}
	if _, body, n := Summary(grew); !strings.Contains(body, "✓ Grew most this week: TV +12 GB, Music +3.0 GB, Lidarr +2.0 GB\n") || n != 0 {
		t.Errorf("what grew (%d):\n%s", n, body)
	}
	if _, body, _ := Summary(disks); strings.Contains(body, "Grew") {
		t.Errorf("nothing grew, yet:\n%s", body)
	}
	low := roomy
	low.Free = 6 * gb
	disks.Disks = []diskspace.Volume{media, low}
	disks.Watchdog = &health.Summary{LastRun: now.Add(-10 * time.Minute), Checks: 41, Failing: []health.Failure{{Name: "disk space (homelab folder)"}}}
	if _, body, n := Summary(disks); n != 1 || !strings.Contains(body, "• Disk space low: homelab folder, backups, 6.0 GB free of 994 GB (0%)") || strings.Contains(body, "Watchdog: failing") {
		t.Errorf("low disk (%d):\n%s", n, body)
	}

	// Drives: passing ones counted, a failing one named once (not again
	// under the watchdog), wear named with its signs.
	drives := well
	drives.Drives = []diskhealth.Disk{{Model: "APPLE SSD", Readable: true, Passed: true}, {Device: "/dev/disk5"}}
	if _, body, _ := Summary(drives); !strings.Contains(body, "✓ Drive health: 1 passing") {
		t.Errorf("passing drive:\n%s", body)
	}
	drives.Drives = append(drives.Drives, diskhealth.Disk{Model: "WDC", Readable: true})
	drives.Watchdog = &health.Summary{LastRun: now.Add(-10 * time.Minute), Checks: 41, Failing: []health.Failure{{Name: "drive health (WDC)"}}}
	if _, body, n := Summary(drives); n != 1 || !strings.Contains(body, "• Drive failing: WDC") || strings.Contains(body, "Watchdog: failing") {
		t.Errorf("failing drive (%d):\n%s", n, body)
	}
	drives.Drives, drives.Watchdog = []diskhealth.Disk{{Model: "SSD", Readable: true, Passed: true, Warnings: []string{"2 media errors"}}}, well.Watchdog
	if _, body, _ := Summary(drives); !strings.Contains(body, "• Drive wearing: SSD (2 media errors)") {
		t.Errorf("worn drive:\n%s", body)
	}

	// Restore drills: how long the last one took, and a failure since.
	passed := backup.RestoreRun{When: now.Add(-12 * 24 * time.Hour), Seconds: 185, Passed: true}
	timed := well
	timed.Backups.RestoreTest.History = []backup.RestoreRun{passed}
	if _, body, _ := Summary(timed); !strings.Contains(body, "✓ Restore proven 12 days ago, in 3 minutes") {
		t.Errorf("no timing in:\n%s", body)
	}
	failed := well
	failed.Backups.RestoreTest.History = []backup.RestoreRun{passed, {When: now.Add(-2 * 24 * time.Hour), Seconds: 60, Summary: "2 of 12 sampled files differ"}}
	if _, body, n := Summary(failed); n != 1 || !strings.Contains(body, "• The last restore test failed (2 days ago): 2 of 12 sampled files differ") {
		t.Errorf("failure not reported (%d):\n%s", n, body)
	}
}

func TestDue(t *testing.T) {
	sunday := time.Date(2026, 10, 18, 4, 40, 0, 0, time.UTC)
	if !Due(sunday, time.Time{}) || !Due(sunday, sunday.AddDate(0, 0, -7)) {
		t.Error("Sunday, not sent this week: due")
	}
	if Due(sunday.Add(2*time.Hour), sunday) {
		t.Error("already sent today")
	}
	if Due(sunday.AddDate(0, 0, 1), time.Time{}) {
		t.Error("the first one waits for a Sunday")
	}
	// Off on Sunday: sent the next night the backup runs, then on the Sunday after.
	last := sunday.AddDate(0, 0, -7)
	if tuesday := sunday.AddDate(0, 0, 2); !Due(tuesday, last) || Due(tuesday.AddDate(0, 0, 1), tuesday) || !Due(sunday.AddDate(0, 0, 7), tuesday) {
		t.Error("a missed Sunday is made up for once")
	}
	if Due(sunday.AddDate(0, 0, -1), last) {
		t.Error("a Saturday, sent last Sunday: not due")
	}
}

// In its first week, what a new homelab has not set up yet is listed as
// still to set up, not as needing a look; a real problem still counts.
func TestSummaryOfANewHomelab(t *testing.T) {
	now := time.Date(2026, 10, 18, 4, 40, 0, 0, time.UTC)
	in := Input{
		Status:   &api.Status{Apps: []api.AppStatus{{Name: "ntfy", State: "running", Health: "healthy"}}},
		Watchdog: &health.Summary{},
		Now:      now,
		New:      true,
	}
	title, body, n := Summary(in)
	if n != 0 || !strings.Contains(title, "getting started, 5 still to set up") {
		t.Fatalf("%q (%d):\n%s", title, n, body)
	}
	for _, want := range []string{"◦ The watchdog has not run yet", "◦ No database copies yet", "◦ The backup folder (Settings › Backups go to)", "◦ Off-site jobs: none yet", "◦ No restore test yet"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
	in.Status.Apps[0].Health = "unhealthy"
	if _, body, n := Summary(in); n != 1 || !strings.Contains(body, "• 0 of 1 apps well") {
		t.Errorf("an unwell app still needs a look (%d):\n%s", n, body)
	}
	in.New = false
	if _, _, n := Summary(in); n != 6 {
		t.Errorf("after the first week: %d", n)
	}
}

// An app the backup covers but has not copied yet is not counted as fresh:
// a new homelab with no backup run says so, not "2 copies, all fresh".
func TestSummaryCountsOnlyCopiesThatExist(t *testing.T) {
	now := time.Date(2026, 10, 18, 4, 40, 0, 0, time.UTC)
	in := Input{Now: now, New: true, Backups: backup.Overview{Copies: []backup.Copy{{Name: "Uptime Kuma", State: "none"}, {Name: "Duplicati", State: "none"}}}}
	if _, body, _ := Summary(in); !strings.Contains(body, "◦ No database copies yet") || strings.Contains(body, "all fresh") {
		t.Errorf("none copied:\n%s", body)
	}
	in.Backups.Copies[0].State = "fresh"
	if _, body, _ := Summary(in); !strings.Contains(body, "◦ Backups: 1 fresh; not copied yet: Duplicati") {
		t.Errorf("one copied:\n%s", body)
	}
	in.New = false
	if _, body, n := Summary(in); n == 0 || !strings.Contains(body, "• Backups: 1 fresh; not copied yet: Duplicati") {
		t.Errorf("after the first week (%d):\n%s", n, body)
	}
}

// A copy paused while its app waits for a drive is not a problem: the
// summary says so, and stays a check mark.
func TestSummaryPausedCopies(t *testing.T) {
	now := time.Date(2026, 10, 18, 4, 40, 0, 0, time.UTC)
	in := Input{Now: now, Backups: backup.Overview{Paused: 1, Copies: []backup.Copy{{Name: "Mealie", State: "fresh"}, {Name: "Komga", State: "paused", WaitingFor: "/Volumes/Hobbies"}}}}
	if _, body, _ := Summary(in); !strings.Contains(body, "✓ Backups: 1 copy fresh; 1 paused while their apps wait for a drive") {
		t.Errorf("paused:\n%s", body)
	}
}

// Finances' lines close the summary, after a blank line, and need no look.
func TestSummaryWithFinances(t *testing.T) {
	in := Input{Status: &api.Status{Apps: []api.AppStatus{{Name: "Immich", State: "running"}}}, Backups: backup.Overview{DestinationOK: true},
		Now: time.Date(2026, 10, 18, 4, 40, 0, 0, time.UTC), Finances: []string{"Finances: the paycheck on Fri, Nov 6 leaves checking at $739.77 after its bills", "Net worth $198,461.55"}}
	_, body, _ := Summary(in)
	if !strings.HasSuffix(body, "\n\nFinances: the paycheck on Fri, Nov 6 leaves checking at $739.77 after its bills\nNet worth $198,461.55") {
		t.Errorf("no Finances at the end:\n%s", body)
	}
	in.Finances = nil
	if _, body, _ := Summary(in); strings.Contains(body, "Finances") || strings.HasSuffix(body, "\n") {
		t.Errorf("Finances with no plan:\n%s", body)
	}
}
