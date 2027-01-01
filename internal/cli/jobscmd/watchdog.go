package jobscmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/battery"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/backupcmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/diskhealth"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/outside"
	"github.com/Snooper42/homelab-wizard/internal/people"
	"github.com/Snooper42/homelab-wizard/internal/secondcopy"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// ClearAlerts marks cleared the kept alerts none of whose checks fails in
// this run's results (an app no longer checked fails nothing).
func (h *Cmd) ClearAlerts(results []health.Result, now time.Time) {
	history.ClearAlertsIn(h.Root, func(name string) bool {
		return slices.ContainsFunc(results, func(r health.Result) bool { return r.Name == name && !r.OK() })
	}, now)
}

// isApp says a check's name is an app in the catalog by its own id (not a
// disk, the engine or a host), so its alert can have buttons for it.
func (h *Cmd) isApp(name string) bool {
	a, ok := h.Catalog.Get(name)
	return ok && a.ID == name
}

// DownPriority is the down alert's priority: the vault unreachable, by
// itself or with every app, is serious, so it sounds in the quiet hours too; anything else is high.
func DownPriority(failed []health.Result) int {
	if slices.ContainsFunc(failed, func(r health.Result) bool { return r.Name == "vaultwarden" || r.Name == engineCheck }) {
		return notify.Serious
	}
	return 4
}

// CheckDrives reads each drive's health report through smartctl (nil when
// it is not installed); tests replace it.
var CheckDrives = func(ctx context.Context) ([]diskhealth.Disk, error) {
	run, err := diskhealth.Exec()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return diskhealth.Check(ctx, run)
}

// driveChecks is one watchdog check per drive that reports its health,
// failing while the drive says it is failing.
func driveChecks(disks []diskhealth.Disk) []health.Result {
	var results []health.Result
	for _, d := range disks {
		if !d.Readable {
			continue
		}
		r := health.Result{Name: "drive health (" + d.Label() + ")", Status: 200}
		if d.Failing() {
			r.Err = fmt.Errorf("%s (%s) %s", d.Label(), d.Device, d.Describe())
		}
		results = append(results, r)
	}
	return results
}

// diskChecks is one watchdog check per disk the homelab writes to, failing
// while its free space is under the threshold. Its name is a key, by the first
// folder on the disk (no two disks share a folder): what fails, alerts and is
// snoozed is kept by it, so it stays. machine ("this Mac") names it for people.
func diskChecks(vols []diskspace.Volume, advice, machine string) []health.Result {
	var results []health.Result
	for _, v := range vols {
		r := health.Result{Name: "disk space (" + v.Names[0] + ")", Shown: v.Shown(machine), Status: 200}
		if v.Low() {
			r.Err = fmt.Errorf("%s holds %s, %s: %s", v.Path, v.Label(), v.Describe(), advice)
		}
		results = append(results, r)
	}
	return results
}

// RunwayChecks is one watchdog check per disk, failing while it is filling
// fast enough to be full within diskspace.RunwayWarnDays. A disk already Low
// has its own failing check, so it is not alerted twice.
func RunwayChecks(hist diskspace.History, vols []diskspace.Volume, machine string, now time.Time) []health.Result {
	var results []health.Result
	for _, v := range vols {
		r := health.Result{Name: "disk runway (" + v.Names[0] + ")", Shown: v.Shown(machine), Status: 200}
		if days, per, ok := diskspace.Runway(hist[v.Names[0]], now); ok && days <= diskspace.RunwayWarnDays && !v.Low() {
			r.Err = errors.New(diskspace.RunwayWords(v.Label(), days, per, now))
		}
		results = append(results, r)
	}
	return results
}

func AnyLow(vols []diskspace.Volume) bool {
	for _, v := range vols {
		if v.Low() {
			return true
		}
	}
	return false
}

// unusedImages is how much the engine's unused images hold ("12.3GB"), or
// "" when nothing is to be gained.
func unusedImages(us []docker.Usage) string {
	for _, u := range us {
		if u.Type == "Images" && u.Unused() != "" && !strings.HasPrefix(u.Unused(), "0B") {
			return u.Unused()
		}
	}
	return ""
}

// The watchdog's steps that change something, run by the schedule only
// (Check now leaves them be).
func (h *Cmd) startFailedIf(ctx context.Context, on bool) []string {
	if !on {
		return nil
	}
	return h.StartFailed(ctx, true)
}

func (h *Cmd) trackUpdatesIf(ctx context.Context, client *docker.Client, containers []docker.Container, on bool) []string {
	if !on {
		return nil
	}
	return h.Backup().TrackUpdates(ctx, client, containers, true)
}

func (h *Cmd) stopRestartLoopsIf(ctx context.Context, client *docker.Client, containers []docker.Container, env map[string]string, on bool) ([]string, []string) {
	if !on {
		return nil, nil
	}
	return h.stopRestartLoops(ctx, client, containers, env, time.Now())
}

func (h *Cmd) followHomeIf(ctx context.Context, env map[string]string, on bool) []string {
	if !on {
		return nil
	}
	return h.Domain().FollowHome(ctx, env)
}

// Watchdog checks the engine, the tunnel, and every public app through
// Cloudflare (resolved with public DNS so the check takes the same path as
// someone outside), and alerts through ntfy when something breaks or recovers.
//
// With --now (Home's Check now) it runs the same checks outside the schedule
// and only brings what Home shows up to date: a check that passes again
// recovers (and the phone hears so), but nothing new is confirmed or alerted
// about, and nothing is restarted, rolled back, paused or moved. Those stay
// the schedule's, every 15 minutes, as they were.
func (h *Cmd) Watchdog(ctx context.Context, args []string) error {
	fs := cli.NewFlags("watchdog")
	quiet := fs.Bool("quiet", false, "")
	onDemand := fs.Bool("now", false, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	release, err := h.WatchdogLock(ctx)
	if err != nil {
		return err
	}
	defer release()
	w := &watchRun{h: h, scheduled: !*onDemand, env: h.EnvMap(), engineUp: true}
	if w.client, err = h.Docker(ctx); err == nil {
		// Its info answers and its containers don't: no better than stopped.
		_, err = docker.Answer(ctx, docker.AnswerWait, w.client.Containers)
	}
	if err == nil {
		err = w.engineChecks(ctx)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		w.engineUp = false
		w.results = append(w.results, health.Result{Name: engineCheck, Err: errors.New(engineDown(h.Host.Runtime, err))})
	} else {
		w.results = append(w.results, health.Result{Name: engineCheck, Status: 200})
	}
	w.disks(ctx)
	// Home-only apps checked to be home only, as the internet sees their
	// names (homeOnlyChecks): whether or not the engine runs.
	if dom := w.env["HOMELAB_DOMAIN"]; dom != "" {
		w.results = append(w.results, h.Domain().HomeOnlyChecks(ctx, dom)...)
	}
	if drives, err := CheckDrives(ctx); err == nil {
		w.results = append(w.results, driveChecks(drives)...)
	}
	w.saveState()
	w.memoryAlerts(ctx)
	if w.engineUp && w.scheduled {
		if healed := h.heal(ctx, w.client, w.unwell, w.missing, w.state, w.env, time.Now()); len(healed) > 0 {
			h.Alert(ctx, "tunnel-watchdog", notify.Message{Kind: notify.KindBack, Title: "Homelab: restarted an app that hung", Body: strings.Join(healed, "\n") + "\nUnwell on two checks in a row, so the watchdog restarted it (once in 6 hours at most; Settings › Notifications › Restart an app that stops answering turns this off).", Tags: []string{"arrows_counterclockwise"}})
		}
	}
	w.heartbeat(ctx)
	failing := w.print(*quiet)
	w.alertChanges(ctx)
	if failing > 0 {
		return fmt.Errorf("%d check(s) failing", failing)
	}
	if !*quiet {
		h.UI.Printf("\n  %s\n", h.UI.Green(fmt.Sprintf("All %d checks passed.", len(w.results))))
	}
	return nil
}

// engineCheck is the check that the container engine runs and answers.
const engineCheck = "docker engine"

// engineDown says what a stopped engine, or one that doesn't answer, means.
func engineDown(runtime string, err error) string {
	if errors.Is(err, docker.ErrFrozen) {
		return runtime + " doesn't answer, so no app works: quit it and open it again"
	}
	return runtime + " is not running, so no app works: open it"
}

// watchRun is one watchdog run: each method is a stage, in the order they
// run, adding to the results or acting on them.
type watchRun struct {
	h         *Cmd
	scheduled bool // the agent's run, not Check now (--now)
	glance    bool // the look every minute (glance.go): only what costs little
	env       map[string]string
	client    *docker.Client
	engineUp  bool
	results   []health.Result
	unwell    []string      // running apps a restart may help
	missing   []string      // apps whose container is gone
	mem       health.Memory // the apps' memory, when memOK
	memOK     bool
	// After saveState: the state as saved, the checks that began to fail
	// (alerted about), those that recovered, and memory's turns.
	state            health.State
	failed           []health.Result
	recovered        []string
	memHigh, memBack bool
	now              time.Time
}

// engineChecks: with the engine up, what the watchdog looks after first
// (drives mounted late, battery, updates), then every app, the services
// around them, the home address, AdGuard Home's DNS, and the public names.
func (w *watchRun) engineChecks(ctx context.Context) error {
	h, client, env := w.h, w.client, w.env
	containers, err := w.lookAfter(ctx)
	if err != nil {
		return err
	}
	// A drive that dropped out and came back is gone for the apps that ran through it.
	w.results = append(w.results, h.LostDrives(ctx, client, containers, env, w.scheduled, time.Now())...)
	apps, sick, gone := h.appChecks(ctx, containers, env, health.LoadState(health.StatePath(h.Root)), true)
	// An app Docker keeps restarting is stopped instead, and said once,
	// with why: no longer a failing check, as one stopped by hand.
	if loops, lines := h.stopRestartLoopsIf(ctx, client, containers, env, w.scheduled); len(loops) > 0 {
		apps = slices.DeleteFunc(apps, func(r health.Result) bool { return slices.Contains(loops, r.Name) })
		h.Alert(ctx, "tunnel-watchdog", notify.Message{Kind: notify.KindDown, Title: "Homelab: stopped an app that kept restarting",
			Body:     strings.Join(lines, "\n\n") + "\n\nIt stays stopped until you start it again, from Home or homelab start, once what stops it is put right (with Settings › Notifications › Restart an app that stops answering off, Docker keeps restarting it instead).",
			Priority: 4,
			Tags:     []string{"octagonal_sign"},
			Actions:  notify.StoppedButtons(loops, h.isApp),
		})
	}
	w.results, w.unwell, w.missing = append(w.results, apps...), sick, gone
	report := detect.Analyze(h.Catalog, containers)
	w.mem, w.memOK = memoryNow(ctx, client, report)
	w.results = append(w.results, h.dumpAgeChecks(report, time.Now())...)
	w.results = append(w.results, h.DuplicatiChecks(ctx, report, env, time.Now())...)
	if checked, ok, msg := cli.CrowdsecBouncer(ctx, client, report, time.Now()); checked {
		r := health.Result{Name: "crowdsec bouncer", Status: 200}
		if !ok {
			r.Err = errors.New(msg)
		}
		w.results = append(w.results, r)
	}
	// Stacks run outside the homelab (data/outside.json): checked and
	// alerted about, never restarted.
	w.results = append(w.results, h.outsideChecks(ctx, containers, time.Now())...)
	w.signups(ctx)
	w.guests(ctx)
	w.secondCopy()
	w.halfDatabase(ctx)
	w.halfNight(ctx)
	w.followHome(ctx, report)
	// Where the devices find AdGuard Home's DNS, and its settings.
	w.results = append(w.results, h.Domain().DNSGuard(ctx, client, report, env, time.Now())...)
	// What every app's log keeps saying, and the saved keys.
	w.results = append(w.results, h.problemChecks(h.look(ctx, client, report, env, !w.scheduled, time.Now()), health.LoadState(health.StatePath(h.Root)))...)
	// The certificate the addresses are served with, in its last weeks.
	w.results = append(w.results, h.Domain().CertificateCheck(ctx, report, env, time.Now())...)
	w.results = append(w.results, h.Domain().RegistrationCheck(ctx, env, time.Now())...)
	// Every app opens at its own https address; one that doesn't is given it.
	w.results = append(w.results, h.Domain().AddressCheck(ctx, report, env, w.scheduled)...)
	// What is requested arrives; with nothing coming, Decypharr is restarted first.
	w.results = append(w.results, h.Links().ArrivalCheck(ctx, report, env, w.scheduled, time.Now())...)
	w.publicNames(ctx, containers)
	return nil
}

// lookAfter starts the apps whose drive is there now, pauses or starts the
// heavy apps for the battery, and rolls back an update that stays unwell;
// it returns the containers as they are after.
func (w *watchRun) lookAfter(ctx context.Context) ([]docker.Container, error) {
	h, client := w.h, w.client
	// Apps Docker could not start because their drive was not mounted
	// yet start once it is.
	if started := h.startFailedIf(ctx, w.scheduled); len(started) > 0 {
		h.UI.Info("started once their drive was there: %s", strings.Join(started, ", "))
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	// On battery, pause the heavy apps; on power, start them again.
	if w.scheduled {
		h.BatterySaver(ctx, client, containers)
		if containers, err = client.Containers(ctx); err != nil {
			return nil, err
		}
	}
	// Before the updates are judged: an app cut off by another's update isn't
	// answering for a reason of its own, and going back wouldn't help it.
	if w.scheduled && h.rejoin(ctx, client, containers, w.env) {
		if containers, err = client.Containers(ctx); err != nil {
			return nil, err
		}
	}
	// Updates: keep what each app ran before, and roll back one that
	// stays unwell after its update.
	if notes := h.trackUpdatesIf(ctx, client, containers, w.scheduled); len(notes) > 0 {
		for _, n := range notes {
			h.UI.Warn("%s", n)
		}
		title := "Homelab: an update was rolled back"
		if !slices.ContainsFunc(notes, func(n string) bool { return !strings.Contains(n, "going back failed") }) {
			title = "Homelab: an update could not be rolled back"
		}
		h.Alert(ctx, "watchtower", notify.Message{Kind: notify.KindUpdates, Title: title, Body: strings.Join(notes, "\n"), Priority: 4, Tags: []string{"rewind"}})
		if containers, err = client.Containers(ctx); err != nil {
			return nil, err
		}
	}
	return containers, nil
}

// signups closes Vaultwarden's sign-ups left open past their time, and
// fails a check while they are.
func (w *watchRun) signups(ctx context.Context) {
	if w.scheduled {
		if err := w.h.CloseSignupsWhenDue(ctx, time.Now()); err != nil {
			w.h.UI.Warn("closing Vaultwarden's sign-ups: %v", err)
		}
	}
	if cli.SignupsOverdue(w.h.Root, time.Now()) {
		w.results = append(w.results, health.Result{Name: "vaultwarden sign-ups", Err: errors.New("Vaultwarden still takes new accounts, past the time they were opened for")})
	}
}

// guests ends the access of guests whose time has run out (homelab person
// end), and fails a check while someone's couldn't be turned off.
func (w *watchRun) guests(ctx context.Context) {
	due := func() []people.Person {
		list, err := people.Load(people.Path(w.h.Root))
		if err != nil {
			w.h.UI.Warn("reading the household: %v", err)
		}
		return people.Overdue(list, time.Now())
	}
	left := due()
	if len(left) == 0 {
		return
	}
	if w.scheduled {
		if err := w.h.Here(ctx, w.h.UI, "person", "end"); err != nil {
			w.h.UI.Warn("ending a guest's access: %v", err)
		}
		left = due()
	}
	for _, p := range left {
		w.results = append(w.results, health.Result{Name: p.Name + "'s access", Err: errors.New("it has run out, but not all of it could be turned off yet: Remove them in Settings › People")})
	}
}

// secondCopy fails a check while the library's copy on another drive isn't
// being made, or waits for an answer.
func (w *watchRun) secondCopy() {
	if why := secondcopy.Load(w.h.Root).Trouble(time.Now()); why != "" {
		w.results = append(w.results, health.Result{Name: "The second copy", Err: errors.New(why)})
	}
}

// halfDatabase puts back a database whose upgrade ended halfway, and fails a
// check while it is so.
func (w *watchRun) halfDatabase(ctx context.Context) {
	db := backupcmd.HalfDBUpgrade(w.h.Root)
	if db == "" || w.h.JobRunning() {
		return
	}
	if w.scheduled {
		if err := w.h.UndoDBUpgradeWhenDue(ctx); err != nil {
			w.h.UI.Warn("%v", err)
		}
	}
	if backupcmd.HalfDBUpgrade(w.h.Root) != "" {
		w.results = append(w.results, health.Result{Name: db + " upgrade", Err: fmt.Errorf("%s's upgrade stopped halfway: homelab db upgrade %s puts it back as it was", db, db)})
	}
}

// halfNight clears up after the check of a night that ended halfway, and says
// when it can't.
func (w *watchRun) halfNight(ctx context.Context) {
	if !w.scheduled {
		return
	}
	if err := w.h.ClearNightWhenDue(ctx); err != nil {
		w.h.UI.Warn("clearing up after the check of a backup: %v", err)
	}
}

// followHome: the router gave this machine a new address: the apps' names
// follow it, before the checks after it look them up, and the household
// hears what that means.
func (w *watchRun) followHome(ctx context.Context, report *detect.Report) {
	h, env := w.h, w.env
	moved := h.followHomeIf(ctx, env, w.scheduled)
	if len(moved) == 0 {
		return
	}
	for _, m := range moved {
		h.UI.Info("%s", m)
	}
	body := strings.Join(moved, "\n") + "\nThis machine has a new address at home, so the apps' names now lead to it."
	if domain.ResolverPresent(env["HOMELAB_DOMAIN"]) {
		m := h.Host.Machine
		body += " Setup › " + strings.ToUpper(m[:1]) + m[1:] + " finds its apps by name needs doing again (it asks for the password)."
	}
	// The names moved, but the devices still ask the old address
	// for DNS: the guard's check below says so, and how to fix it.
	if _, ok := cli.RunningContainer(report, cli.AdguardID); ok {
		body += " Phones and computers set to ask the old address for DNS (AdGuard Home) can't look anything up until it is this machine's again: Home says how to fix that."
	}
	h.Alert(ctx, "tunnel-watchdog", notify.Message{Kind: notify.KindBack, Title: "Homelab: the apps' names moved with this machine", Body: body, Tags: []string{"house"}})
}

// publicNames: only those domain setup published, for apps that run. With
// the engine down the tunnel is down too, and that one failure says enough.
func (w *watchRun) publicNames(ctx context.Context, containers []docker.Container) {
	h, env := w.h, w.env
	dom := env["HOMELAB_DOMAIN"]
	if dom == "" || env["TUNNEL_TOKEN"] == "" {
		return
	}
	report := detect.Analyze(h.Catalog, containers)
	hc := publicDNSClient()
	for _, a := range h.Catalog.Apps {
		if st, _ := report.State(a.ID); st != detect.Running || !domaincmd.Publishable(a.ID, a.Public(), env) {
			continue
		}
		host := a.Subdomain() + "." + dom
		w.results = append(w.results, health.Check(ctx, hc, host, "https://"+host+a.WebPath()))
	}
}

// disks: they fill whether or not the engine runs, and a full one
// stops it. Low and getting full, today's free space kept a day at a time,
// and how soon each disk is full at the rate it has been filling.
func (w *watchRun) disks(ctx context.Context) {
	h, env := w.h, w.env
	home, _ := os.UserHomeDir()
	vols := cli.CheckDisks(diskspace.Locations(h.Root, home, env))
	advice := diskspace.Advice
	if w.engineUp && AnyLow(vols) {
		// Only then: sizing every image and volume takes a moment.
		dctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		if us, err := w.client.DiskUsage(dctx); err == nil {
			if unused := unusedImages(us); unused != "" {
				advice = diskspace.AdviceWithImages(unused)
			}
		}
		cancel()
	}
	w.results = append(w.results, diskChecks(vols, advice, h.Host.Machine)...)
	// Getting full (DISK_WARN_PERCENT, 15%): a heads-up, once, before the red.
	if w.engineUp && w.scheduled {
		h.AlertFilling(ctx, vols, env)
	}
	// Today's free space, kept a day at a time, and how soon each disk is
	// full at the rate it has been filling (diskspace.Runway).
	diskHist := diskspace.HistoryPath(h.Root)
	// Library's trash counts as free here: Library empties it by itself, so
	// it filling is not the drive filling (diskspace.Reclaimable).
	if err := diskspace.Record(diskHist, diskspace.Reclaimable(vols, media.TidyTrashBytes), time.Now()); err != nil {
		h.UI.Warn("could not keep today's free space: %v", err)
	}
	w.results = append(w.results, RunwayChecks(diskspace.LoadHistory(diskHist), vols, h.Host.Machine, time.Now())...)
}

// saveState keeps the results in the watchdog's state, under its lock:
// another watchdog run, or homelab remove forgetting an app, is never saved
// over. Check now only rechecks; the agent's run also says what began to
// fail and how memory turned.
func (w *watchRun) saveState() {
	w.now = time.Now()
	if err := health.UpdateState(health.StatePath(w.h.Root), func(s *health.State) {
		if !w.scheduled {
			w.recovered = s.Recheck(w.results, w.now)
			w.state = *s
			return
		}
		w.failed, w.recovered = s.Update(w.results, w.now)
		if w.memOK {
			w.memHigh, w.memBack = s.StepMemory(w.mem, w.now)
		}
		w.state = *s
	}); err != nil {
		w.h.UI.Warn("could not save watchdog state: %v", err)
	}
}

// memoryAlerts: memory pressure, once, when it has stayed high; once, when
// it is down.
func (w *watchRun) memoryAlerts(ctx context.Context) {
	switch {
	case w.memHigh && w.state.Memory != nil:
		w.h.UI.Warn("memory: the apps use %d%% of what Docker has", percent(*w.state.Memory))
		w.h.Alert(ctx, "tunnel-watchdog", MemoryAlert(*w.state.Memory, w.now))
	case w.memBack:
		w.h.Alert(ctx, "tunnel-watchdog", MemoryBack(w.mem))
	}
}

// heartbeat tells the outside check (HEARTBEAT_URL) this machine is up,
// with what has failed for sure.
func (w *watchRun) heartbeat(ctx context.Context) {
	url := w.env["HEARTBEAT_URL"]
	if url == "" || !w.scheduled {
		return
	}
	var failures []string
	for _, r := range w.results {
		if !r.OK() && w.state.Confirmed(r.Name) {
			failures = append(failures, r.Name+": "+r.Problem())
		}
	}
	hctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	if err := health.Heartbeat(hctx, http.DefaultClient, url, failures); err != nil {
		w.h.UI.Warn("could not reach the external heartbeat: %v", err)
	}
	cancel()
}

// print shows each check (only failing ones with --quiet), and returns how
// many fail.
func (w *watchRun) print(quiet bool) (failing int) {
	for _, r := range w.results {
		if !r.OK() {
			failing++
		}
		if !quiet || !r.OK() {
			if r.OK() {
				w.h.UI.OK("%s", r.Name)
			} else {
				w.h.UI.Fail("%s: %s", r.Name, r.Problem())
			}
		}
	}
	return failing
}

// alertChanges alerts about what began to fail and what recovered, less the
// apps whose alerts are off and the snoozed checks; a snooze that woke on a
// check still failing alerts about it then.
func (w *watchRun) alertChanges(ctx context.Context) {
	h, now := w.h, w.now
	if w.scheduled {
		h.PushUnsent(ctx, cli.AlertNow())
		h.DailySummary(ctx)
	}
	// First what ntfy couldn't take before, so the phone hears it in order.
	if w.scheduled && w.engineUp && w.env["NTFY_PUBLISH_TOKEN"] != "" {
		if n := h.Ntfy().SendUnsent(ctx, h.Root, w.env[notify.QuietHoursKey], cli.AlertNow()); n > 0 {
			h.UI.Info("sent %d alert(s) ntfy couldn't take before", n)
		}
	}
	// Everything the homelab runs stopped by homelab quit is no news.
	if !w.engineUp && h.Quitted() {
		return
	}
	failed, recovered := w.failed, w.recovered
	// Apps whose alerts are off (homelab notify off) are still checked,
	// and shown, but not alerted about.
	off := map[string]bool{}
	for _, id := range notify.LoadQuiet(h.Root, w.env) {
		off[id] = true
	}
	failed = slices.DeleteFunc(failed, func(r health.Result) bool { return off[r.Name] })
	recovered = slices.DeleteFunc(recovered, func(name string) bool { return off[name] })
	// A snoozed check (homelab notify snooze, or Snooze on Status) is not
	// alerted about until it wakes; one still failing then is, since it
	// would otherwise never be (it alerted only when it began to fail).
	snoozed := notify.LoadSnoozes(h.Root)
	failed = slices.DeleteFunc(failed, func(r health.Result) bool { return snoozed.Active(r.Name, now) })
	recovered = slices.DeleteFunc(recovered, func(name string) bool { return snoozed.Active(name, now) })
	if woken, err := notify.Woken(h.Root, now); err == nil && w.scheduled {
		for _, name := range woken {
			if off[name] || slices.ContainsFunc(failed, func(r health.Result) bool { return r.Name == name }) {
				continue
			}
			for _, r := range w.results {
				if r.Name == name && !r.OK() && w.state.Confirmed(name) {
					failed = append(failed, r)
				}
			}
		}
	}
	// With the engine down ntfy is too: the alert shows on this machine and
	// goes to the web page's devices, and to ntfy once it answers.
	if len(failed) > 0 {
		var lines []string
		for _, r := range failed {
			lines = append(lines, core.DownLine(r))
		}
		var names []string
		for _, r := range failed {
			names = append(names, r.Name)
		}
		// Buttons into the web page (or the iPhone app): Restart and See why
		// for one app, Open Home for more; they change nothing by themselves.
		h.Alert(ctx, "tunnel-watchdog", notify.Message{Kind: notify.KindDown, Title: core.DownTitle, Body: strings.Join(lines, "\n"), Priority: DownPriority(failed), Tags: []string{"warning"},
			Actions: notify.DownButtons(names, h.isApp), Checks: names})
	}
	switch {
	case w.glance: // it saw some of the checks: the rest are as they were
		history.ClearAlertsIn(h.Root, w.state.Confirmed, now)
	case w.engineUp:
		h.ClearAlerts(w.results, now)
	}
	if len(recovered) > 0 {
		back := make([]string, len(recovered))
		for i, name := range recovered {
			back[i] = outside.Called(name)
		}
		h.Alert(ctx, "tunnel-watchdog", notify.Message{Kind: notify.KindBack, Title: "Homelab: recovered", Body: strings.Join(back, ", ") + " answering again", Tags: []string{"white_check_mark"}})
	}
}

// removedBefore: a standard app gone since before removals were kept
// (applist.Removed), whose last line in the history is that someone removed
// it. It goes on the list, so nothing takes it for broken from now on.
func (h *Cmd) removedBefore(id string) bool {
	last, err := history.List(h.Root, history.Filter{App: id, Limit: 1})
	if err != nil || len(last) == 0 || last[0].Kind != "remove" || !strings.HasPrefix(last[0].Text, "Removed ") {
		return false
	}
	if err := applist.Removed.Set(h.Root, id, true); err != nil {
		h.UI.Warn("could not keep that %s was removed: %v", id, err)
	}
	return true
}

// appChecks covers every app the homelab runs, so alerts do not depend on
// Uptime Kuma: an unhealthy container, a baseline app that is not running,
// and, for apps without a health check, whether the web page answers on
// this machine. Apps stopped by hand, optional apps not installed,
// and the tunnel without a token are
// left alone. unwell are the running apps failing whose restart may help:
// unhealthy, or their page not answering; missing are those whose container
// is gone (removed outside the homelab, or by a prune). An optional app
// (every app a new household installs) is one of them when the watchdog saw
// it running this week (seen); one never installed is left alone. Without
// pages no page is opened: an app only its page speaks for is left out.
func (h *Cmd) appChecks(ctx context.Context, containers []docker.Container, env map[string]string, seen health.State, pages bool) (out []health.Result, unwell, missing []string) {
	of := api.StatusOf
	if !pages {
		of = api.StatusRemembered
	}
	st := of(ctx, h.Catalog, containers, env, true)
	held := stopped.Load(stopped.Path(h.Root))
	stray := h.StrayStops()
	local := &http.Client{Timeout: 10 * time.Second}
	for _, s := range st.Apps {
		a, ok := h.Catalog.Get(s.ID)
		if !ok {
			continue
		}
		r := health.Result{Name: s.ID, Status: 200}
		if a.Native() != nil {
			// No container to look at: whether its port answers. One that hasn't
			// run this week was left closed, or its job was never turned on.
			if s.State != "running" {
				if !ranThisWeek(seen, s.ID) {
					continue
				}
				r.Err = errors.New("not running")
			}
			out = append(out, r)
			continue
		}
		switch {
		case s.State == "running" && s.Health == "unhealthy":
			r.Err = fmt.Errorf("container unhealthy")
			unwell = append(unwell, s.ID)
		case s.State == "running" && s.Health == "restarting":
			r.Err = fmt.Errorf("keeps restarting (homelab logs %s says why)", s.ID)
		case s.State == "running" && s.Health == "" && s.URL != "" && !a.Internal():
			if !pages {
				continue
			}
			if r = health.Check(ctx, local, s.ID, s.URL); !r.OK() {
				unwell = append(unwell, s.ID)
			}
		case s.State == "running" || s.State == "elsewhere":
		case s.State == "stopped" && s.StoppedWhy != "" && !held.Has(s.ID):
			// It stopped by itself (out of memory, an error, its port
			// taken): an alert, not a restart, which may not help.
			r.Err = fmt.Errorf("stopped: %s", s.StoppedWhy)
		case s.State == "stopped" && stray(s):
			// Stopped cleanly, but by nothing in the homelab: not homelab
			// stop, Library's rest, the battery saver, a quit, or a job
			// still running. A docker stop by hand, or something else on
			// this Mac (the owner's AdGuard Home, Dec 2: every device lost
			// DNS and the watchdog said nothing). An alert, not a restart.
			r.Err = strayStopErr(s)
		case s.State == "stopped":
			continue // stopped by hand, or on purpose: every service restarts unless stopped
		case a.Optional() || a.Internal():
			continue // stopped or not installed: the user's choice
		case api.NotSetUp(a, env):
			continue // a setting it needs is empty (the tunnel's token): `up` holds it back, so not broken
		case s.State == "missing" && h.removedBefore(a.ID):
			continue // removed on purpose, before that was kept (applist.Removed)
		default:
			r.Err = fmt.Errorf("not running")
			if s.State == "missing" {
				missing = append(missing, s.ID)
			}
		}
		// AdGuard Home's page can answer while its DNS does not
		// (dnscheck.go): the DNS is what the house needs.
		if pages && s.ID == cli.AdguardID && s.State == "running" && r.OK() {
			var restart bool
			if r, restart = domaincmd.AdguardDNSResult(ctx, env, r); restart {
				unwell = append(unwell, s.ID)
			}
		}
		out = append(out, r)
	}
	// Status leaves out an optional app without a container (not
	// installed); one the watchdog saw running this week lost it.
	listed := map[string]bool{}
	for _, s := range st.Apps {
		listed[s.ID] = true
	}
	for _, a := range h.Catalog.Apps {
		if a.Optional() && !a.Internal() && a.Native() == nil && !listed[a.ID] && ranThisWeek(seen, a.ID) {
			out = append(out, health.Result{Name: a.ID, Status: 200, Err: fmt.Errorf("not running")})
			missing = append(missing, a.ID)
		}
	}
	if pages {
		out = append(out, h.Links().PlayerCheck(ctx, env)...) // no container: the homelab's own player
	}
	return out, unwell, missing
}

// dumpAgeChecks notices backups that quietly stopped: a running app whose
// newest database dump is over 26 hours old. Apps never dumped yet (backups
// not set up) are left alone.
func (h *Cmd) dumpAgeChecks(report *detect.Report, now time.Time) []health.Result {
	var out []health.Result
	for _, a := range h.Catalog.Apps {
		if a.Meta.Dump == "" {
			continue
		}
		if st, _ := report.State(a.ID); st != detect.Running {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(h.StagingDir("databases", a.ID), a.ID+"-*.gz"))
		var newest time.Time
		for _, f := range files {
			if fi, err := os.Stat(f); err == nil && fi.ModTime().After(newest) {
				newest = fi.ModTime()
			}
		}
		if newest.IsZero() {
			continue
		}
		r := health.Result{Name: a.ID + " backup", Status: 200}
		if age := now.Sub(newest); age > backup.StaleAfter {
			r.Err = fmt.Errorf("the newest database dump is %.0f hours old; is the backup job running? (homelab schedule status)", age.Hours())
		}
		out = append(out, r)
	}
	return out
}

// DuplicatiChecks notices off-site backups that failed or quietly stopped:
// each Duplicati job whose last run failed, or that has not run for over
// a week. Only with Duplicati running and DUPLICATI_PASSWORD set; a job
// never run yet (being set up) is left alone.
func (h *Cmd) DuplicatiChecks(ctx context.Context, report *detect.Report, env map[string]string, now time.Time) []health.Result {
	if st, _ := report.State("duplicati"); st != detect.Running || env["DUPLICATI_PASSWORD"] == "" {
		return nil
	}
	port := env["DUPLICATI_PORT"]
	if port == "" {
		port = "8200"
	}
	jobs, err := duplicati.Jobs(ctx, "http://127.0.0.1:"+port, env["DUPLICATI_PASSWORD"], now)
	if err != nil {
		return []health.Result{{Name: "duplicati jobs", Err: err}}
	}
	home, _ := os.UserHomeDir()
	jobs = duplicati.At(jobs, backup.CloudApp(runtime.GOOS, home, env["BACKUP_DESTINATION"]), runtime.GOOS)
	// With Sunday's checks (WithChecks sorts out which failure is a check's).
	jobs = duplicati.WithChecks(jobs, duplicati.LoadChecks(duplicati.CheckPath(h.Root)))
	var out []health.Result
	for _, j := range jobs {
		r := health.Result{Name: "duplicati " + j.Name, Status: 200}
		switch j.State {
		case "failed":
			r.Err = errors.New("the last run failed")
			if j.Why != "" {
				r.Err = fmt.Errorf("the last run failed: %s", j.Reason())
			}
		case "stale":
			r.Err = fmt.Errorf("no successful run since %s", j.LastFinished.Local().Format("2 January"))
		case "never":
			continue
		}
		// A damaged file: a version may not restore, until a check passes
		// again (later runs leave old files as they are).
		if r.Err == nil && j.CheckProblem != "" {
			r.Err = fmt.Errorf("the check of its backup on %s failed: %s (a version may not restore: open the job in Duplicati, or homelab report for help)", j.Checked.Local().Format("Monday 2 January"), j.CheckProblem)
		}
		out = append(out, r)
	}
	return out
}

// publicDNSClient resolves names through Cloudflare's public resolver, so
// checks of public hostnames bypass AdGuard's LAN rewrite.
func publicDNSClient() *http.Client {
	resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, "1.1.1.1:53")
	}}
	dialer := &net.Dialer{Timeout: 10 * time.Second, Resolver: resolver}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = dialer.DialContext
	return &http.Client{Timeout: 20 * time.Second, Transport: tr}
}

// strayGrace is how long an app stays stopped cleanly before the watchdog
// says so: past an update's or a database copy's stop and start.
const strayGrace = 10 * time.Minute

// StrayStops returns whether a stopped app stopped cleanly by nothing the
// homelab did: not homelab stop or the app's Stop (data/stopped.json, which
// also holds Library's rest and the watchdog's own stop of a crash loop),
// not the battery saver, not homelab quit, not for a missing drive, and not
// while a job is changing the apps. Only an app stopped for strayGrace,
// whose stop time Docker knows, counts.
func (h *Cmd) StrayStops() func(s api.AppStatus) bool {
	held := stopped.Load(stopped.Path(h.Root))
	paused := battery.Load(battery.Path(h.Root)).Paused
	quit, busy := h.Quitted(), h.JobRunning()
	now := time.Now()
	return func(s api.AppStatus) bool {
		if quit || busy || s.StoppedWhy != "" || s.WaitingFor != "" || held.Has(s.ID) || slices.Contains(paused, s.ID) {
			return false
		}
		at, err := time.Parse(time.RFC3339, s.StoppedAt)
		return err == nil && now.Sub(at) >= strayGrace
	}
}

// strayStopErr says when the app stopped, what it means for AdGuard Home,
// and how to start it.
func strayStopErr(s api.AppStatus) error {
	when := ""
	if at, err := time.Parse(time.RFC3339, s.StoppedAt); err == nil {
		when = " at " + at.Local().Format("3:04 PM")
		if time.Since(at) > 20*time.Hour {
			when = " on " + at.Local().Format("Mon 2 Jan, 3:04 PM")
		}
	}
	if s.ID == cli.AdguardID {
		return fmt.Errorf("stopped%s, not by the homelab: every device using it has no DNS (homelab start %s starts it)", when, s.ID)
	}
	return fmt.Errorf("stopped%s, not by the homelab (homelab start %s starts it, homelab stop %s keeps it stopped quietly)", when, s.ID, s.ID)
}
