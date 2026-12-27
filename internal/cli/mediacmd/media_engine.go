package mediacmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// mediaEngine runs one engine action: settings, the checks, the lock,
// then the engine, its events shown and its result recorded.
func (h *Cmd) mediaEngine(ctx context.Context, kind, action string, args []string) error {
	act, err := media.Lookup(kind, action)
	if err != nil {
		return err
	}
	f := parseMediaFlags(args)
	if f.background {
		return h.mediaBackground(kind, action, args)
	}
	if act.Own() {
		return h.mediaOwn(ctx, kind, action, act, f)
	}
	py, err := h.mediaPython(ctx)
	if err != nil {
		return err
	}
	env := h.EnvMap()
	if err := h.mediaReady(ctx, kind, action, act, f, env); err != nil {
		return err
	}
	// A resting Tdarr is started for a run that needs it, said as the job's
	// first line; after the run, Tdarr rests only a while later.
	tdarr := action != "status" && needsTdarr(kind, action, f.apply, f.rest, func() bool {
		return media.InboxHasVideo(media.InboxFolders(env, HomeDir()))
	})
	if tdarr {
		h.useTdarr(ctx, h.mediaSay(f.events, "info"))
		defer h.useTdarr(context.WithoutCancel(ctx), func(string) {})
	}
	if tdarrJob(kind, action) {
		h.tdarrAccount(ctx, env)
	}
	if err := h.mediaSettings(ctx, py); err != nil {
		return err
	}
	// The inbox files nothing qBittorrent still downloads or shares.
	if kind == "inbox" && action == "scan" {
		if err := h.inboxTorrents(ctx, env); err != nil {
			return fmt.Errorf("what qBittorrent still has couldn't be noted for the inbox: %w", err)
		}
	}
	lock := mediaLocks(kind, action, act, f)
	logf, err := media.LogFile(h.Root, kind, action)
	if err != nil {
		return err
	}
	defer logf.Close()
	// warn tells the household: in a terminal, or to the app as an event.
	warn := h.mediaSay(f.events, "warn")
	if lock {
		stale, err := media.Acquire(h.Root, kind, action, logf.Name(), lockFlags(f.rest)...)
		if err != nil {
			return err
		}
		if stale != nil {
			warn(fmt.Sprintf("%s %s stopped part-way at %s; this run carries on from there", stale.Kind, stale.Action, stale.Start.Local().Format("15:04")))
		}
		h.pauseDuplicati(ctx)
		defer func() {
			_ = media.Release(h.Root)
			h.resumeDuplicati(ctx)
		}()
	}
	// A beets venv left pointing at a Python that was upgraded away fails
	// every music job: it goes, and the engine makes it again.
	if removed, rerr := media.RepairVenv(ctx, HomeDir()); rerr != nil || removed {
		msg := "Library's beets setup stopped working (its Python was updated); it's installed again on this run, which takes about a minute"
		if rerr != nil {
			msg = fmt.Sprintf("Library's beets setup in %s doesn't work and couldn't be removed (%v). Delete that folder and run again", media.VenvPath(HomeDir()), rerr)
		}
		warn(msg)
	}
	env = withArrKeys(env, h.arrKeys(ctx, env, kind))
	job := media.Job{Root: h.Root, Kind: kind, Action: action, Args: f.rest, Env: env, Python: py, Yes: f.yes, Log: logf,
		Out: h.mediaOut(f.events)}
	run, err := media.Execute(ctx, job)
	if action != "status" {
		h.noteMediaRun(kind, run, f.apply, lock)
	}
	h.tellRomm(ctx, kind, run, warn)
	return err
}

// mediaOwn runs a job that is in the app's own code (it takes no lock): its events shown and its result recorded,
// as an engine's are.
func (h *Cmd) mediaOwn(ctx context.Context, kind, action string, act media.Action, f mediaFlags) error {
	env := h.EnvMap()
	if err := h.mediaReady(ctx, kind, action, act, f, env); err != nil {
		return err
	}
	logf, err := media.LogFile(h.Root, kind, action)
	if err != nil {
		return err
	}
	defer logf.Close()
	run, err := media.Execute(ctx, media.Job{Root: h.Root, Kind: kind, Action: action, Args: f.rest, Env: env,
		Settings: media.Settings(h.mediaInputs(ctx, nil)), Yes: f.yes, Log: logf, Out: h.mediaOut(f.events)})
	if action != "status" {
		h.noteMediaRun(kind, run, f.apply, false)
	}
	return err
}

// mediaReady runs the checks before a Library job (Python was found
// already: HOMELAB_PYTHON, or the probe), and says what blocks it.
func (h *Cmd) mediaReady(ctx context.Context, kind, action string, act media.Action, f mediaFlags, env map[string]string) error {
	checks := slices.DeleteFunc(media.Preflight(ctx, MediaProbe(), env, HomeDir()), func(c media.Check) bool {
		// Music's own: only what installs beets needs it, and says so itself. Undo never does.
		return c.ID == "python" || c.ID == "music-python"
	})
	// Lyrics set right on this computer (--tidy), or counted (--check), are
	// light: only asking LRCLIB about every song waits for power.
	heavy := act.Power && !(kind == "music" && action == "lyrics" && (slices.Contains(f.rest, "--tidy") || slices.Contains(f.rest, "--check")))
	if c := media.Blocking(checks, kind, heavy); c != nil {
		if c.ID == "power" {
			return media.ErrOnBattery
		}
		return fmt.Errorf("%s: %s. %s", c.Name, c.Note, c.Fix)
	}
	return nil
}

// mediaLocks says whether a Library job holds the media lock. The inbox's
// sweep, the scrubber and Games only preview without --apply: no lock then. The
// inbox's Undo, name, and leave act at once.
func mediaLocks(kind, action string, act media.Action, f mediaFlags) bool {
	preview := kind == "inbox" && action == "scan" || kind == "scrubber" || kind == "tdarr" || kind == "games"
	lock := act.Lock && (f.apply || !preview)
	if kind == "music" && (action == "genres" || action == "explicit" || action == "cleanup") && !f.apply || kind == "music" && action == "lyrics" && slices.Contains(f.rest, "--check") {
		lock = false
	}
	if action == "names" && !f.apply {
		lock = false
	}
	return lock
}

// mediaSay tells the household a line of the given type ("info" or "warn"):
// in a terminal, or to the app as an event.
func (h *Cmd) mediaSay(events bool, typ string) func(string) {
	return func(msg string) {
		if events {
			line, _ := json.Marshal(media.Event{Type: typ, Text: msg})
			fmt.Fprintln(h.UI.Out, string(line))
			return
		}
		if typ == "warn" {
			h.UI.Warn("%s", msg)
			return
		}
		h.UI.Info("%s", msg)
	}
}

// mediaOut prints an engine's lines: as events for the app, or as text.
func (h *Cmd) mediaOut(events bool) func(media.Event, string) {
	return func(ev media.Event, line string) {
		if events {
			fmt.Fprintln(h.UI.Out, line)
			return
		}
		// status --json: printed as it is. An engine's own info events
		// are JSON lines too, and are shown as text like the rest.
		if ev.Raw == nil && strings.HasPrefix(strings.TrimSpace(line), "{") {
			fmt.Fprintln(h.UI.Out, line)
			return
		}
		if l := ev.Line(); l != "" {
			fmt.Fprintln(h.UI.Out, l)
		}
	}
}

// noteMediaRun keeps what a Library job did in Library's record, and, still
// under the media lock the engines write the trash log under, trims what
// Undo can no longer reach.
func (h *Cmd) noteMediaRun(kind string, run media.Run, apply, lock bool) {
	rec := media.LoadRecord(h.Root)
	rec.Note(kind, run)
	if kind == "tdarr" && run.OK {
		if libs, ok := run.Result["libraries"].(map[string]any); ok {
			rec.TdarrLibraries = map[string]string{}
			for k, v := range libs {
				if s, _ := v.(string); s != "" {
					rec.TdarrLibraries[k] = s
				}
			}
		}
	}
	if kind == "inbox" && apply {
		rec.LastInbox = time.Now().UTC()
	}
	if kind == "scrubber" && apply {
		rec.LastScrub = time.Now().UTC()
	}
	if serr := rec.Save(h.Root); serr != nil {
		h.UI.Warn("Library's record: %v", serr)
	}
	if lock {
		if terr := media.TrimTrashLog(h.Root, rec, time.Now()); terr != nil {
			h.UI.Warn("Library's trash log: %v", terr)
		}
	}
}

// mediaWords is a Library job as a homelab command.
func (h *Cmd) mediaWords(kind, action string) []string {
	full := []string{"--root", h.Root, "media"}
	switch kind {
	case "inbox", "scrubber":
		full = append(full, map[string]string{"inbox": "inbox", "scrubber": "scrub"}[kind])
		if kind == "inbox" && action != "scan" {
			full = append(full, action)
		}
	case "tdarr":
		full = append(full, "tdarr", "setup")
	case "trash":
		full = append(full, "restore")
	default:
		full = append(full, kind, action)
	}
	return full
}

// mediaOwnProcess is mediaEngine as a process of its own, waited for: what it says goes where this one's does.
// One in the app's own code needs none.
func (h *Cmd) mediaOwnProcess(ctx context.Context, kind, action string, args []string) error {
	if act, err := media.Lookup(kind, action); err == nil && act.Own() {
		return h.mediaEngine(ctx, kind, action, args)
	}
	self, err := cli.Program()
	if err != nil {
		return err
	}
	c := procattr.Hide(exec.CommandContext(ctx, self, append(append(h.mediaWords(kind, action), args...), "--no-color")...)) // #nosec G204 -- this program, with the tick's own words
	c.Dir, c.Stdout, c.Stderr = h.Root, h.UI.Out, h.UI.Out
	// The agent stopping (an update) asks the job to stop as Stop does, so it saves where it was.
	c.Cancel, c.WaitDelay = func() error { return library.Interrupt(c.Process) }, 10*time.Second
	if err := c.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", kind, action, err)
	}
	return nil
}

// mediaBackground starts the same command detached: it outlives the
// window and the app, writing its events to scripts/logs/media.
func (h *Cmd) mediaBackground(kind, action string, args []string) error {
	self, err := cli.Program()
	if err != nil {
		return err
	}
	var rest []string
	for _, a := range args {
		if a != "--background" {
			rest = append(rest, a)
		}
	}
	if !slices.Contains(rest, "--events") && !slices.Contains(rest, "--events=json") {
		rest = append(rest, "--events", "json")
	}
	full := h.mediaWords(kind, action)
	if err := os.MkdirAll(media.LogDir(h.Root), 0o755); err != nil {
		return err
	}
	// Kept as the agent's job logs are: past jobLogLimit its older half
	// moves to background.1.log.
	out, err := cli.OpenJobLog(media.LogDir(h.Root), "background", cli.JobLogLimit)
	if err != nil {
		return err
	}
	defer out.Close()
	c := procattr.Hide(exec.Command(self, append(full, rest...)...))
	c.Dir, c.Stdout, c.Stderr = h.Root, out, out
	detach(c)
	if err := c.Start(); err != nil {
		return err
	}
	h.UI.OK("Running in the background (process %d); Library shows its progress, and scripts/logs/media has its log.", c.Process.Pid)
	return c.Process.Release()
}

// pauseDuplicati holds Duplicati's scheduled backups while files move, so
// no backup reads a library half-way through a swap. Best effort: a
// homelab without Duplicati has nothing to pause.
func (h *Cmd) pauseDuplicati(ctx context.Context) {
	env := h.EnvMap()
	if env["DUPLICATI_PASSWORD"] == "" || strings.HasPrefix(env["DUPLICATI_PASSWORD"], "__") || !PortAnswers(or(env["DUPLICATI_PORT"], "8200")) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	c, err := h.DuplicatiLogin(ctx)
	if err == nil {
		err = c.Pause(ctx)
	}
	if err != nil {
		return
	}
	rec := media.LoadRecord(h.Root)
	rec.DuplicatiPaused = true
	_ = rec.Save(h.Root)
}

// resumeDuplicati lets Duplicati run again, when the media lock paused it.
func (h *Cmd) resumeDuplicati(ctx context.Context) {
	rec := media.LoadRecord(h.Root)
	if !rec.DuplicatiPaused || media.Held(h.Root) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	c, err := h.DuplicatiLogin(ctx)
	if err == nil {
		err = c.Resume(ctx)
	}
	if err != nil {
		h.UI.Warn("Duplicati is still paused (%v): resume it in its menu", err)
		return
	}
	rec = media.LoadRecord(h.Root)
	rec.DuplicatiPaused = false
	_ = rec.Save(h.Root)
}

// arrKeyNames are the Arr apps a Library job asks, by kind, and the name
// each one's key has in the engine's environment: TV's missing episodes ask
// Sonarr; the inbox asks Radarr and Sonarr what a download is before filing it; Undo has
// them read the files that get their old names back.
var arrKeyNames = map[string]map[string]string{
	"tv":     {"sonarr": "SONARR_API_KEY"},
	"movies": {"radarr": "RADARR_API_KEY"},
	"inbox":  {"sonarr": "SONARR_API_KEY", "radarr": "RADARR_API_KEY"},
	"trash":  {"sonarr": "SONARR_API_KEY", "radarr": "RADARR_API_KEY"},
}

// arrKeys are the API keys of the Arr apps a kind's job asks, from the
// config.xml in each app's config folder, by their environment names. An app
// that isn't running (resting, or not installed) or has no key gives none,
// and is never started for this: the engine then reads the file names.
func (h *Cmd) arrKeys(ctx context.Context, env map[string]string, kind string) map[string]string {
	want := arrKeyNames[kind]
	if len(want) == 0 {
		return nil
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return nil
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil
	}
	apps := wiring.New(h.Catalog, containers, env, HomeDir()).Apps
	out := map[string]string{}
	for id, name := range want {
		if app, ok := apps[id]; ok {
			if key := media.ArrKey(app.ConfigDir); key != "" {
				out[name] = key
			}
		}
	}
	return out
}

// withArrKeys is env with the keys added, as a copy: the engine's
// environment carries them (media.Environ), never its command line or settings.
func withArrKeys(env map[string]string, keys map[string]string) map[string]string {
	if len(keys) == 0 {
		return env
	}
	out := make(map[string]string, len(env)+len(keys))
	for k, v := range env {
		out[k] = v
	}
	for k, v := range keys {
		out[k] = v
	}
	return out
}
