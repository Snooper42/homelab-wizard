package linkscmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/mediacmd"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// BestData is its --json data.
type BestData = wiring.BestData

// How long a round stays to file what it sent, and between two looks; a
// test shortens them.
var (
	FileWait = 150 * time.Second
	FilePoll = 10 * time.Second
	// LookEvery is how often the next few titles are looked for with more waiting, no more often than the agent's
	// rounds; RoundMost is how long one round goes on doing so.
	LookEvery = time.Minute
	RoundMost = 15 * time.Minute
)

// best is homelab links best: file what's finished, then look for the best
// version of what's requested and missing (wiring.BestLinks), and stay a
// little to file it and tell Jellyfin. The agent runs it every minute once
// it's on; it starts off.
func (h *Cmd) best(ctx context.Context, args []string) error {
	fs := cli.NewFlags("links best")
	on, off, status := fs.Bool("on", false, ""), fs.Bool("off", false, ""), fs.Bool("status", false, "")
	again := fs.Bool("again", false, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	asked := 0
	for _, f := range []bool{*on, *off, *status, *again} {
		if f {
			asked++
		}
	}
	if asked > 1 {
		return errors.New("one of --on, --off, --again and --status")
	}
	bestPath := wiring.BestPath(h.Root)
	b := wiring.LoadBest(bestPath)
	env := h.EnvMap()
	if *again {
		if !b.On {
			return errors.New("Best versions is off")
		}
		if err := wiring.AskAgain(bestPath); err != nil {
			return err
		}
		if !h.UI.JSON {
			h.UI.OK("Looking again within a minute for what's missing.")
			return nil
		}
		*status = true
	}
	if *status {
		if wiring.AskedAll(bestPath) { // shown as it is about to be; the round does it
			b.LookNow()
		}
		if night, resting := h.media().NightLook(time.Now()); resting {
			b.WaitUntil(night)
		}
		b.SeeSpace(bestPath, time.Now())
		if h.media().WholeLow() {
			b.DriveLow()
		}
		d := b.Status(env["TORBOX_API_KEY"] != "")
		if h.UI.JSON {
			cli.Emit(h.UI, "links-best", d)
			return nil
		}
		h.UI.Printf("Best versions: %s. %d looked for now, %d arrived lately.\n", map[bool]string{true: "on", false: "off"}[b.On], len(d.Status.Waiting), len(d.Status.Done))
		return nil
	}
	if !*on && !*off && !b.On {
		if h.UI.JSON {
			cli.Emit(h.UI, "links-best", BestData{})
		} else {
			h.UI.Println("Best versions: off. Turn on with homelab links best --on.")
		}
		return nil
	}
	if *on && env["TORBOX_API_KEY"] == "" {
		return errors.New("no TorBox key in Sign-in details")
	}
	if !*on && !*off && env["TORBOX_API_KEY"] != "" && wiring.Asked(bestPath) { // someone wants it now: the resting apps are started for it
		h.media().UseArr(ctx, func(s string) { h.warn("%s", s) })
	}
	w, err := h.wirer(ctx)
	if err != nil {
		return err
	}
	if _, ok := w.Apps["decypharr"]; !ok && *on {
		return errors.New("Decypharr isn't running in the homelab")
	}
	w.HTTP = &http.Client{Timeout: 5 * time.Minute} // a search asks every site
	w.Links, w.CopyLink, w.Disk, w.MakeFolder = h.folder, h.copyLink, h.disk, h.makeFolder
	if *on || *off {
		b.On = *on // kept first, so a round running now stops steering Seerr
		if err := errors.Join(wiring.SaveBest(bestPath, b), h.steerSeerr(ctx, w, &b, *on)); err != nil {
			return err
		}
		if h.UI.JSON {
			cli.Emit(h.UI, "links-best", b.Status(env["TORBOX_API_KEY"] != ""))
		} else {
			h.UI.OK("Best versions: %s", map[bool]string{true: "on", false: "off"}[b.On])
		}
		return nil
	}
	b.TakeAgain(bestPath)
	if b.TakeSpace(bestPath, time.Now()) {
		if err := wiring.SaveBest(bestPath, b); err != nil {
			return err
		}
	}
	freeing := b.Space.Running()
	// With no Decypharr or key nothing is looked for here, so Seerr's own way is back.
	_, able := w.Apps["decypharr"]
	able = able && env["TORBOX_API_KEY"] != ""
	if err := h.steerSeerr(ctx, w, &b, able); err != nil {
		h.UI.Warn("Seerr: %v", err) // the rest doesn't need it
	}
	filedPath := wiring.FiledPath(h.Root)
	f := wiring.LoadFiled(filedPath)
	w.Swaps, w.Filed = b.Swaps, &f
	if last := links.LoadReport(links.CheckPath(h.Root)); last != nil {
		w.Gone, w.GoneAt = last.Gone, last.CheckedAt
	}
	// What moved is told to Jellyfin at once, whichever round sent it, or it shows only after Jellyfin's next scan.
	file := func() error {
		w.Moved = nil
		_, err := w.FileLinks(ctx, &f, time.Now())
		err = errors.Join(err, wiring.SaveFiled(filedPath, f))
		if len(w.Moved) > 0 && ctx.Err() == nil {
			if terr := h.tellJellyfin(ctx, w, w.Moved); terr != nil {
				h.warn("%v", terr)
			}
		}
		return err
	}
	if err := h.signLinks(ctx, w, time.Now()); ctx.Err() != nil {
		return ctx.Err()
	} else if err != nil {
		h.warn("%v", err)
	}
	if err := file(); ctx.Err() != nil {
		return ctx.Err()
	} else if err != nil {
		h.warn("Filing: %v", err) // what's asked for is still looked for
	}
	if err := h.matchJellyfin(ctx, w, time.Now()); ctx.Err() != nil {
		return ctx.Err()
	} else if err != nil {
		h.warn("Jellyfin's names: %v", err)
	}
	if !able {
		if h.UI.JSON {
			cli.Emit(h.UI, "links-best", BestData{On: b.On})
		}
		return nil
	}
	c := links.Checker{TorBox: TorBoxAPI, TorBoxKey: env["TORBOX_API_KEY"]}
	top := 2160
	if wiring.QualityFor(env).Key == "hd" {
		top = 1080
	}
	// until files what arrives up to end, or until ok says there is nothing left to wait for.
	until := func(end time.Time, ok func() bool) error {
		for !ok() && time.Now().Before(end) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(FilePoll):
			}
			if err := file(); ctx.Err() != nil {
				return ctx.Err()
			} else if err != nil {
				h.warn("Filing: %v", err)
			}
		}
		return nil
	}
	var r wiring.BestReport
	// With many asked for at once, the next few are looked for while the last ones are filed.
	for began := time.Now(); ; {
		start := time.Now()
		b.TakeAgain(bestPath) // asked for since the round began
		b.TakeSpace(bestPath, start)
		freeing = freeing || b.Space.Running()
		var one wiring.BestReport
		one, err = w.BestLinks(ctx, &b, c.Cached, top, start)
		r.Wanted, r.Later = max(r.Wanted, one.Wanted), one.Later
		r.Looked, r.Bettered, r.Sent = r.Looked+one.Looked, r.Bettered+one.Bettered, append(r.Sent, one.Sent...)
		for _, l := range one.Sent { // one filed before, for something else, is to be filed again
			delete(f.Done, strings.ToUpper(l.Hash))
			delete(f.Tries, strings.ToUpper(l.Hash))
		}
		b.On = b.On && wiring.LoadBest(bestPath).On // turned off meanwhile
		b.Arrived(f)
		if err = errors.Join(err, wiring.SaveBest(bestPath, b)); err != nil || one.Looked == 0 || one.Later == 0 || !b.On || time.Since(began) >= RoundMost {
			break
		}
		if err := until(start.Add(LookEvery), func() bool { return false }); err != nil {
			return err
		}
		if b.On = wiring.LoadBest(bestPath).On; !b.On {
			break
		}
	}
	if freeing && !b.Space.Running() {
		if st := b.SpaceStatus(time.Now()); st.Swapped > 0 {
			h.Record("settings", "sonarr", history.ThisComputer, fmt.Sprintf("Free up space: %d episodes are links now", st.Swapped))
		}
	}
	if derr := w.ReadDrive(ctx, &b, top, time.Now()); derr != nil && ctx.Err() == nil {
		h.warn("TV on the drive: %v", derr) // the rest doesn't need it
	}
	b.On = b.On && wiring.LoadBest(bestPath).On
	if err = errors.Join(err, wiring.SaveBest(bestPath, b)); err != nil && len(r.Sent) == 0 {
		return err
	} else if err != nil {
		h.warn("%v", err) // what was sent before it is still filed
	}
	if err := until(time.Now().Add(FileWait), func() bool { return len(r.Sent) == 0 || f.Followed(r.Sent) }); err != nil {
		return err
	}
	b.Arrived(f)
	b.On = wiring.LoadBest(bestPath).On
	if err := wiring.SaveBest(bestPath, b); err != nil {
		h.warn("%v", err)
	}
	switch {
	case h.UI.JSON:
		cli.Emit(h.UI, "links-best", BestData{On: b.On, Wanted: r.Wanted, Looked: r.Looked, Sent: len(r.Sent), Later: r.Later, Bettered: r.Bettered})
	case r.Looked+r.Bettered > 0:
		h.UI.Info("Best versions: %d missing, %d looked for, %d of the library looked at, %d sent.", r.Wanted, r.Looked, r.Bettered, len(r.Sent))
	}
	return nil
}

func (h *Cmd) media() *mediacmd.Cmd { return &mediacmd.Cmd{Homelab: h.Homelab} }

// warn keeps a warning out of the --json answer.
func (h *Cmd) warn(format string, args ...any) {
	if h.UI.JSON {
		fmt.Fprintf(os.Stderr, format+"\n", args...)
		return
	}
	h.UI.Warn(format, args...)
}

// steerSeerr is SeerrWaits, with what it changed kept at once: a round cut
// off after it still knows what to undo.
func (h *Cmd) steerSeerr(ctx context.Context, w *wiring.Wirer, b *wiring.Best, wait bool) error {
	had, p := b.Seerr, wiring.BestPath(h.Root)
	err := w.SeerrWaits(ctx, b, wait)
	if b.Seerr != had {
		b.On = wiring.LoadBest(p).On // turned on or off meanwhile
		err = errors.Join(err, wiring.SaveBest(p, *b))
	}
	return err
}

// onThisComputer turns a path in an app's library into the one here, which Jellyfin (it runs on this computer) knows
// it by; empty when it isn't in the library.
func (h *Cmd) onThisComputer(ctx context.Context) (func(app, p string) string, error) {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, err
	}
	report := detect.Analyze(h.Catalog, containers)
	return func(app, p string) string {
		_, m := report.State(app)
		if m == nil {
			return ""
		}
		for _, mt := range m.Container.Mounts {
			if rest, ok := strings.CutPrefix(p, mt.Target+"/"); ok && mt.Target == libraryFolder[app] {
				return filepath.Join(mt.Source, filepath.FromSlash(rest))
			}
		}
		return ""
	}, nil
}

// matchJellyfin has Jellyfin's films and shows be the ones Radarr and Sonarr have, looked at every MatchEvery.
func (h *Cmd) matchJellyfin(ctx context.Context, w *wiring.Wirer, now time.Time) error {
	env := h.EnvMap()
	j := jellyfin{port: env["JELLYFIN_PORT"], key: strings.TrimSpace(env["JELLYFIN_API_KEY"])}
	path := filepath.Join(h.Root, "data", "jellyfin-matches.json")
	m := loadMatches(path)
	if j.key == "" || !m.due(now) {
		return nil
	}
	here, err := h.onThisComputer(ctx)
	if err != nil {
		return err
	}
	var all []wiring.LibraryTitle
	for _, app := range []string{"radarr", "sonarr"} {
		titles, err := w.LibraryTitles(ctx, app)
		if err != nil {
			return err
		}
		for _, t := range titles {
			for i, p := range t.Paths {
				t.Paths[i] = here(app, p)
			}
			all = append(all, t)
		}
	}
	return j.match(ctx, path, m, all, now)
}

// tellJellyfin names the folders that changed, so what was requested shows
// (in Infuse too) without a scan of everything. No key, nothing to tell.
func (h *Cmd) tellJellyfin(ctx context.Context, w *wiring.Wirer, sent []wiring.SentLink) error {
	env := h.EnvMap()
	key := strings.TrimSpace(env["JELLYFIN_API_KEY"])
	if key == "" {
		return nil
	}
	here, err := h.onThisComputer(ctx)
	if err != nil {
		return err
	}
	type update struct{ Path, UpdateType string }
	var updates []update
	told := map[string]bool{}
	for _, l := range sent {
		folder, err := w.LibraryPath(ctx, l)
		if ctx.Err() != nil {
			return ctx.Err()
		} else if err != nil {
			continue // taken out since, say: the others are still told
		}
		if folder == "" || told[folder] {
			continue
		}
		told[folder] = true
		if p := here(l.App, folder); p != "" {
			updates = append(updates, update{p, "Created"})
		}
	}
	if len(updates) == 0 {
		return nil
	}
	j := jellyfin{port: env["JELLYFIN_PORT"], key: key}
	if err := j.call(ctx, http.MethodPost, "/Library/Media/Updated", map[string]any{"Updates": updates}, nil); err != nil {
		return err
	}
	return j.lookIfHeldOff(ctx, filepath.Join(h.Root, "data", "jellyfin-told.json"), time.Now())
}
