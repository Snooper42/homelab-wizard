package main

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/board"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/crash"
	"github.com/Snooper42/homelab-wizard/internal/crowdsec"
	"github.com/Snooper42/homelab-wizard/internal/dnsguard"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/docs"
	"github.com/Snooper42/homelab-wizard/internal/downloads"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/netspeed"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/outside"
	"github.com/Snooper42/homelab-wizard/internal/savings"
	"github.com/Snooper42/homelab-wizard/internal/secondcopy"
	"github.com/Snooper42/homelab-wizard/internal/storage"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
	"github.com/Snooper42/homelab-wizard/internal/updates"
	"github.com/Snooper42/homelab-wizard/internal/usage"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Status is the state of every app, without waiting for their pages:
// with Checking set, Answers says which of them answer.
func (a *App) Status() (api.Status, error) {
	ctx, cancel := a.timed()
	defer cancel()
	st, err := core.StatusNow(ctx, a.root)
	if err == nil {
		a.shownMu.Lock()
		a.shown = slices.Clone(st.Apps)
		a.shownMu.Unlock()
	}
	return st, err
}

// Sections says whether Library and Finances are on (Settings › General).
func (a *App) Sections() core.Sections { return core.SectionsOf(a.root) }

// LastStatus is the last Status the agent read, and when: the window draws
// it at once, marked with its age, while Status reads a fresh one. nil when
// there is none (no agent, or it has read none yet).
func (a *App) LastStatus() *api.Reading {
	ctx, cancel := a.timed()
	defer cancel()
	r, ok := core.LastStatus(ctx, a.root)
	if !ok {
		return nil
	}
	return &r
}

// Answers asks the pages of the apps Status last showed and returns, for
// each running app it asked, why it does not answer ("" when it does).
func (a *App) Answers() map[string]string {
	a.shownMu.Lock()
	apps := slices.Clone(a.shown)
	a.shownMu.Unlock()
	return a.answers(apps)
}

// StatusBoard is Status with the cards beside it, in one request: Status
// comes back as Status reads it, and each card in want ("watchdog",
// "crash", "savings", "storage", "alerts", "usage", "week", "protection",
// "downloads")
// comes as a "status:card" event (board.Card, carrying n) as soon as it is
// read, from the agent when it serves them (core.ReadCards). While Status
// still checks the apps' pages, their answers come too, as the "answers"
// card, as Answers gives them.
func (a *App) StatusBoard(n int, want []string) (api.Status, error) {
	cards := core.Cards(a.root)
	cards["week"] = func(context.Context) (any, error) { return a.Weekly() }
	emit := func(c board.Card) { emitEvent(a.ctx, "status:card", c) }
	// The cards read from files come alongside Status, so a crash still
	// shows when Status fails; the ones that ask the runtime once it read.
	var files, runtime []string
	for _, name := range want {
		switch name {
		case "watchdog", "crash", "savings", "storage":
			files = append(files, name)
		default:
			runtime = append(runtime, name)
		}
	}
	go core.ReadCards(a.ctx, a.root, n, files, cards, emit)
	st, err := a.Status()
	if err != nil {
		return st, err
	}
	go core.ReadCards(a.ctx, a.root, n, runtime, cards, emit)
	// The pages' answers are for the apps this window shows: read here.
	if st.Checking {
		apps := slices.Clone(st.Apps)
		go board.Read(a.ctx, board.Readers{"answers": func(context.Context) (any, error) { return a.answers(apps), nil }}, n, []string{"answers"}, emit)
	}
	return st, nil
}

func (a *App) answers(apps []api.AppStatus) map[string]string {
	ctx, cancel := a.timed()
	defer cancel()
	api.Probe(ctx, apps)
	out := map[string]string{}
	now := time.Now()
	for _, s := range apps {
		if api.Askable(s, now) {
			out[s.ID] = s.NotAnswering
		}
	}
	return out
}

// SetUpdatesPaused pauses or resumes nightly image updates.
func (a *App) SetUpdatesPaused(paused bool) (updates.State, error) {
	return core.SetUpdatesPaused(a.ctx, a.root, paused)
}

// History is what was done (internal/history), newest first: app, search
// and before (an entry's id, for the next page) narrow it, each optional.
func (a *App) History(app, search string, before int64) ([]history.Entry, error) {
	return history.List(a.root, history.Filter{App: app, Search: search, Before: before})
}

// Backups is the state of the nightly backups: each installed app's newest
// database dump or volume archive, the .env copy, the destination folder,
// and the last restore test.
func (a *App) Backups() (backup.Overview, error) {
	ctx, cancel := a.timed()
	defer cancel()
	return core.Backups(ctx, a.root)
}

// Alerts is what the alert topics carried recently, newest first. Without
// the reader's token it says how to make one.
func (a *App) Alerts() ([]notify.Event, error) {
	ctx, cancel := a.timed()
	defer cancel()
	return core.RecentAlerts(ctx, a.root)
}

// Watchdog is the watchdog's last run (every 15 minutes once the jobs are
// installed): how many checks ran, and those failing with what they said.
func (a *App) Watchdog() health.Summary {
	return core.WatchdogSummary(a.root)
}

// CheckNow is Home's Check now: the watchdog's checks run at once, outside
// its 15-minute schedule (homelab watchdog --now), and their summary comes
// back for Home. It only brings what Home shows up to date: a warning fixed
// since the last run goes, but nothing new is alerted about and nothing is
// restarted. A second press waits for the first; the watchdog's own lock
// waits for a scheduled run.
func (a *App) CheckNow() (health.Summary, error) {
	a.checking.Lock()
	defer a.checking.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), checkNowLimit)
	defer cancel()
	start := time.Now().Add(-time.Second) // the state keeps times to the second's fraction
	out, err := core.CLIContext(ctx, a.root, "watchdog", "--now", "--quiet").CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return health.Summary{}, err
	}
	// A check that fails exits 1 too, and the summary says which; a run that
	// never got as far as saving says why.
	if s := health.LoadState(health.StatePath(a.root)); s.Checked.Before(start) && s.LastRun.Before(start) {
		if ctx.Err() != nil {
			return health.Summary{}, errors.New("the checks took too long: try again")
		}
		return health.Summary{}, errors.New(checkSaid(string(out), "the checks did not run"))
	}
	return a.Watchdog(), nil
}

// MacCheck is what homelab mac-check says: what this computer can prove by
// itself, in fixed words and numbers, never a name or an address. Test
// everything's Copy result takes it, in place of a script to paste.
func (a *App) MacCheck() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), checkNowLimit)
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, "mac-check").Output()
	if err != nil {
		return "", errors.New(checkSaid(string(out), "the checks did not run"))
	}
	return strings.TrimSpace(string(out)), nil
}

// checkNowLimit is how long Check now waits: a scheduled run before it, and
// its own checks, which time out drive by drive and app by app.
var checkNowLimit = 5 * time.Minute

// checkSaid is out's last line that says something, without its mark, or
// otherwise.
func checkSaid(out, otherwise string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(lines[i]), "!✗×")); l != "" {
			return l
		}
	}
	return otherwise
}

// SnoozeCheck stops the watchdog alerting about one failing check for
// hours (Status › Watchdog › Snooze); 0 wakes it. It goes on checking it,
// and alerts when the snooze ends if it still fails.
func (a *App) SnoozeCheck(check string, hours int) error {
	return notify.SnoozeHoursBy(a.root, check, hours, history.ThisComputer)
}

// AlertLog is every alert the computer kept (the last 90 days, at most 200,
// newest first), with when each cleared and who snoozed it: Status ›
// Alerts › Every alert….
func (a *App) AlertLog() ([]history.Alert, error) {
	return history.AlertsIn(a.root, 0)
}

// TailnetDevices is every device on the household's tailnet, when
// last seen, with each one's page in Tailscale's admin console (Remove).
// It fails with "not running" until Tailscale runs.
func (a *App) TailnetDevices() ([]tailnet.Device, error) {
	ctx, cancel := a.timed()
	defer cancel()
	return core.TailnetDevices(ctx, a.root)
}

// Protection is CrowdSec's view: whether the proxy enforces its bans, and
// the attacks it caught this week. It fails with "not both running" until
// CrowdSec and the proxy run.
func (a *App) Protection() (crowdsec.Protection, error) {
	ctx, cancel := a.timed()
	defer cancel()
	return core.Protection(ctx, a.root)
}

// ClearStopped clears the list of what CrowdSec stopped today, on every screen (core.ClearStopped).
func (a *App) ClearStopped() (crowdsec.Protection, error) {
	ctx, cancel := a.timed()
	defer cancel()
	return core.ClearStopped(ctx, a.root)
}

// HomeDNS is AdGuard Home's page's "Your devices' DNS": the address to give
// the phones and computers (or the router), whether AdGuard Home answers
// there now, the Tailscale one, and what is wrong in words. It fails with
// "not running" until AdGuard Home runs.
func (a *App) HomeDNS() (dnsguard.Devices, error) {
	ctx, cancel := a.timed()
	defer cancel()
	return core.HomeDNS(ctx, a.root)
}

// Playing is how many people play something from an app now (Jellyfin,
// Navidrome), 0 too when it can't say: its page asks before it is stopped.
func (a *App) Playing(app string) int {
	ctx, cancel := a.timed()
	defer cancel()
	return core.Playing(ctx, a.root, app)
}

// AdBlocking is AdGuard Home's page's Ad blocking card: on, paused until
// when, off, or why it can't be read.
func (a *App) AdBlocking() core.Blocking {
	ctx, cancel := a.timed()
	defer cancel()
	return core.AdBlocking(ctx, a.root)
}

// PauseAdBlocking pauses ad blocking for 5, 30 or 60 minutes, after which
// AdGuard Home turns it back on by itself; 0 turns it on now.
func (a *App) PauseAdBlocking(minutes int) (core.Blocking, error) {
	ctx, cancel := a.timed()
	defer cancel()
	b, err := core.PauseAdBlocking(ctx, a.root, minutes)
	if err == nil {
		history.Record(a.root, history.Entry{Kind: "settings", App: "adguard-home", Who: history.ThisComputer, Text: core.AdBlockingWords(minutes)})
	}
	return b, err
}

// Downloads is Status's Downloads card: what the media apps have on the
// way, in plain words, and how full the media drive is (arr item 6); the
// zero card when no media app is installed.
func (a *App) Downloads() (downloads.Card, error) {
	ctx, cancel := a.timed()
	defer cancel()
	return core.Downloads(ctx, a.root)
}

// DownloadsPrivate is whether qBittorrent's downloads leave only through
// the VPN, for qBittorrent's page (wiring.Privacy).
func (a *App) DownloadsPrivate() (wiring.Privacy, error) {
	ctx, cancel := a.timed()
	defer cancel()
	return core.DownloadsPrivate(ctx, a.root)
}

// RevealReport shows the newest diagnostics report (scripts/logs/report-*)
// in Finder, Explorer, or the file manager, so it can be shared.
func (a *App) RevealReport() error {
	files, _ := filepath.Glob(filepath.Join(a.root, "scripts", "logs", "report-*.txt"))
	if len(files) == 0 {
		return errors.New("no diagnostics report yet")
	}
	newest := files[0]
	for _, f := range files[1:] {
		if fi, err := os.Stat(f); err == nil {
			if cur, err := os.Stat(newest); err == nil && fi.ModTime().After(cur.ModTime()) {
				newest = f
			}
		}
	}
	return core.Reveal(newest)
}

// LastCrash is the newest crash of the app, the menu bar item, or the
// background agent that Status should mention (in the last two weeks, not
// waved away yet); nil when there is none.
func (a *App) LastCrash() (*crash.Crash, error) { return core.LastCrash(a.root), nil }

// CrashSeen stops Status mentioning the newest crash.
func (a *App) CrashSeen() error { return core.CrashSeen(a.root) }

// EmailReport starts an email to the helper in HELPER_EMAIL about the
// newest diagnostics report, and shows the file to attach (a mail link
// cannot carry an attachment).
func (a *App) EmailReport() error {
	to := strings.TrimSpace(core.Env(a.root)["HELPER_EMAIL"])
	if to == "" {
		return errors.New("put your helper's address in Settings › Your helper's email first")
	}
	body := "Hi, my homelab needs a look. The diagnostics report is attached (Homelab Wizard removed every password and token from it).\n\nWhat I was doing:\n"
	link := "mailto:" + url.PathEscape(to) + "?subject=" + url.QueryEscape("Homelab report") + "&body=" + url.QueryEscape(body)
	openURL(a.ctx, strings.ReplaceAll(link, "+", "%20"))
	return a.RevealReport()
}

// DuplicatiJobs is each Duplicati backup job's last run, read with
// DUPLICATI_PASSWORD from Duplicati's API.
func (a *App) DuplicatiJobs() ([]duplicati.Job, error) {
	ctx, cancel := a.timed()
	defer cancel()
	return core.DuplicatiJobs(ctx, a.root)
}

// SecondCopy is the library's copy on another drive, and what could be picked for it.
func (a *App) SecondCopy() secondcopy.View { return core.SecondCopy(a.root) }

// BackupGaps is what no backup job copies: Backups' Not in any backup, with Add where a job can copy it.
func (a *App) BackupGaps() ([]duplicati.Gap, error) {
	ctx, cancel := a.timed()
	defer cancel()
	return core.BackupGaps(ctx, a.root)
}

// Storage is what each person's photos take in Immich, as the nightly
// backup last read it.
func (a *App) Storage() storage.Record { return storage.Load(storage.Path(a.root)) }

// Usage is each running app's CPU and memory right now, busiest first, for
// Status's "What's using power".
func (a *App) Usage() ([]docker.Stat, error) {
	ctx, cancel := a.timed()
	defer cancel()
	return core.Usage(ctx)
}

// Month is one month added up ("2026-12"; "" for the newest), for Analytics'
// This month.
func (a *App) Month(month string) core.MonthView { return core.Month(a.root, month, time.Now()) }

// NetSpeed is how fast the internet connection is, as Speedtest Tracker
// tested it, for Analytics' Internet card; empty before its first test.
func (a *App) NetSpeed() (netspeed.Speed, error) {
	return netspeed.Read(netspeed.Path(a.root), time.Now())
}

// UsageHistory is the last days (1 to 31) of what the apps took from the
// machine, oldest first, as the agent sampled it every 5 minutes: the
// processor and memory in all and each app's own, and when the nightly jobs
// started, for Analytics' Day, Week and Month. A week or a month is averaged
// down to at most 600 points.
func (a *App) UsageHistory(days int) (usage.History, error) {
	return usage.Read(usage.Path(a.root), time.Now(), days)
}

// SavingsHistory is the yearly saving the nightly backup recorded each day,
// oldest first.
func (a *App) SavingsHistory() []savings.Point {
	return savings.LoadHistory(savings.HistoryPath(a.root))
}

// AppGuide is the app's note read for its page before it's installed (Status
// › Add an app): what it's for, its setup, everyday use, what it works with,
// where to read more, about how much memory it takes, and how it updates.
func (a *App) AppGuide(id string) (docs.Guide, error) {
	c, err := a.catalog()
	if err != nil {
		return docs.Guide{}, err
	}
	return docs.ReadGuide(a.root, c, id)
}

// SavingsRows is every subscription the apps can replace, at its price, from
// docs/Savings.md, for Status › Subscriptions: the apps' IDs, the service, its
// kind, monthly and annual price, when the saving is real, and whether it's
// counted (each paid service once, so the counted rows make the yearly figure).
func (a *App) SavingsRows() ([]savings.Offer, error) {
	c, err := a.catalog()
	if err != nil {
		return nil, err
	}
	return savings.Offers(c)
}

// FreeSoftware is the paid programs a free one on this computer can stand in for (docs/Free Software.md), and which of
// them you use.
func (a *App) FreeSoftware() ([]savings.Free, error) { return savings.LoadFree(a.root) }

// SetFreeSoftware ticks or unticks one of them.
func (a *App) SetFreeSoftware(replaces string, used bool) error {
	return savings.SetFree(a.root, replaces, used)
}

// WatchContainer has the watchdog check a container that isn't the homelab's and alert when it stops, or stop doing so
// (Home › Your own apps). The container itself is never touched.
func (a *App) WatchContainer(name string, on bool) error {
	return core.Watch(a.ctx, a.root, name, on)
}

// WatchAddress has the watchdog check an address of your own (a site, a port, or a device) and alert when it stops
// answering; no address lets go of the one of that name (Home › Your own apps).
func (a *App) WatchAddress(name, address string) error {
	return core.WatchAddress(a.ctx, a.root, name, address)
}

// UptimeKuma is what Uptime Kuma watches that Addresses could, read from its last nightly copy.
func (a *App) UptimeKuma() (outside.Kuma, error) {
	return core.UptimeKuma(a.ctx, a.root)
}

// HomepageLinks are Homepage's bookmarks that could be links of your own (Home › Your own apps).
func (a *App) HomepageLinks() (outside.Kuma, error) { return core.HomepageLinks(a.root) }

// WatchAddresses has the watchdog check several addresses at once: what UptimeKuma found.
func (a *App) WatchAddresses(list []outside.Address) error {
	return core.WatchAddresses(a.ctx, a.root, list)
}
