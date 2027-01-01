package backupcmd

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// TrackUpdates notes the image every running app runs. When one changed
// (the nightly update, or homelab update), the image it
// ran before is kept under its rollback name for a week. With auto, an app
// updated a little while ago that stays unwell is rolled back by itself.
// It returns what it did, for the watchdog to report.
func (h *Cmd) TrackUpdates(ctx context.Context, client *docker.Client, containers []docker.Container, auto bool) []string {
	path := updates.HistoryPath(h.Root)
	hist := updates.LoadHistory(path)
	was := hist.Clone() // to save only what this run changed
	report := detect.Analyze(h.Catalog, containers)
	now := time.Now()
	seen := map[string]updates.Seen{}
	for _, a := range h.Catalog.Apps {
		if ctr, ok := cli.RunningContainer(report, a.ID); ok && a.Native() == nil {
			seen[a.ID] = updates.Seen{Ref: ctr.Image, ImageID: ctr.ImageID}
		}
	}
	var notes []string
	pruned := false
	for _, c := range hist.Observe(seen) {
		r := hist.Apps[c.App]
		if err := client.Tag(ctx, c.From, updates.RollbackRef(c.App)); err != nil {
			// The old image is gone (cleaned up already): nothing to go back to.
			r.Previous = ""
			continue
		}
		r.Previous, r.Updated = c.From, now
		pruned = true // an older kept image may now have no name
	}
	for _, app := range hist.Expired(now) {
		_ = client.RemoveImage(ctx, updates.RollbackRef(app))
		hist.Apps[app].Previous = ""
		pruned = true
	}
	if auto {
		// A page that does not answer now, and did not on the watchdog's
		// last run either, counts too: the container runs, the app not.
		quiet, answering := map[string]string{}, map[string]bool{}
		last := health.LoadState(health.StatePath(h.Root))
		for _, s := range api.StatusOf(ctx, h.Catalog, containers, h.EnvMap(), true).Apps {
			answering[s.ID] = s.NotAnswering == ""
			if _, failed := last.Failing[s.ID]; s.NotAnswering != "" && (failed || last.Pending[s.ID] > 0) {
				quiet[s.ID] = s.NotAnswering
			}
		}
		rollBack := !strings.EqualFold(h.EnvMap()["AUTO_ROLLBACK"], "false")
		for _, a := range h.Catalog.Apps {
			ctr, ok := cli.RunningContainer(report, a.ID)
			r := hist.Apps[a.ID]
			if !ok || r == nil {
				continue
			}
			// Seen well since its update: from now on it may hold what
			// people added, so a rollback keeps today's data.
			if r.Previous != "" && r.HealthyAfter.IsZero() && ctr.State == "running" && (ctr.Health == "healthy" || ctr.Health == "") && answering[a.ID] {
				r.HealthyAfter = now
			}
			if !rollBack || !hist.Recent(a.ID, now) || (ctr.Health != "unhealthy" && ctr.State != "restarting" && quiet[a.ID] == "") {
				continue
			}
			why := "unhealthy"
			switch {
			case ctr.State == "restarting":
				why = "restarting over and over"
			case quiet[a.ID] != "":
				why = "not answering (" + quiet[a.ID] + ")"
			}
			// Its data goes back with the image only when it never came
			// up well after the update (ADR-0020): nothing new is lost.
			var cp *backup.UpdateCopy
			if r.HealthyAfter.IsZero() {
				cp, _ = h.copyFor(a.ID, r.Previous)
			}
			later, _ := h.copyFor(a.ID, r.Previous)
			if _, err := h.doRollback(ctx, client, a, ctr, &hist, cp); err != nil {
				// Once: tried again on every run, it would stop the app and
				// alert each time.
				r.GaveUp = now
				notes = append(notes, fmt.Sprintf("%s has been %s since its update, and going back failed: %v", a.Name(), why, err))
				continue
			}
			h.Record("rollback", a.ID, history.Watchdog, "Went back to the version from before its update, which did not run well")
			note := fmt.Sprintf("%s was %s after its update, so it went back to the image it ran before", a.Name(), why)
			switch {
			case cp != nil:
				note += ", with its data from just before the update, as it never came up well after it (today's is set aside in recovery-staging/rolled-back/" + a.ID + ")"
			case later != nil:
				note += "; its data stays as it is, since it ran well for a while after the update. homelab rollback " + a.ID + " --data puts back its data from before the update, setting today's aside"
			}
			notes = append(notes, note+"; its updates are held until homelab updates release "+a.ID)
		}
	}
	if pruned {
		_ = client.PruneDangling(ctx)
	}
	if err := updates.SaveChanges(path, was, hist); err != nil {
		h.UI.Warn("could not save the update history: %v", err)
	}
	// .env keeps the version each app now runs: after an update, a
	// rollback, or a change made by hand.
	h.KeepVersions(ctx, client)
	return notes
}

// doRollback puts an app back on the image it ran before its last update
// and holds its updates, so the nightly update does not update it again.
// With cp, the copy made before that update, its data goes back too
// (putBack), and today's is set aside in the folder it returns. Data that
// can't go back leaves everything as it is, the image too (errUnchanged): an
// older version may not know data a newer one has converted.
func (h *Cmd) doRollback(ctx context.Context, client *docker.Client, a *catalog.App, ctr docker.Container, hist *updates.History, cp *backup.UpdateCopy) (aside string, err error) {
	r := hist.Apps[a.ID]
	if !hist.CanRollBack(a.ID) {
		return "", fmt.Errorf("no earlier image of %s is kept (one is kept for a week after each update)", a.ID)
	}
	if cp != nil {
		if _, err := client.ImageID(ctx, updates.RollbackRef(a.ID)); err != nil {
			return "", fmt.Errorf("the earlier image of %s is not here any more, %w: %w", a.Name(), errUnchanged, err)
		}
	}
	// Under the name its compose file uses, which is what up starts: after
	// the catalog moved it to another image, not the one it was seen on.
	ref := h.ImageRef(a, docker.Container{Image: r.Ref})
	again := "Put that right and roll back again, or go back to the earlier version alone: homelab rollback " + a.ID + " --image-only"
	note := h.leaves(ctx, client, a, ctr, ref)
	if ctr.ImageID == r.Previous {
		note.WentBack = nil // an update that never ran: nothing of it to go back to
	}
	if aside, err = h.goBackTo(ctx, client, a, ctr, updates.RollbackRef(a.ID), ref, cp, note, again); err != nil {
		return aside, err
	}
	_ = client.RemoveImage(ctx, updates.RollbackRef(a.ID))
	r.Current, r.Previous, r.RolledBack = r.Previous, "", time.Now()
	if err := h.HoldUpdates(a.ID, true); err != nil {
		return aside, fmt.Errorf("went back, but holding its updates failed: %w", err)
	}
	_ = client.PruneDangling(ctx) // the update it left
	return aside, nil
}

// goBackTo puts an app on an earlier image, by putting it under ref, the name
// its compose file uses, and with cp on earlier data, and starts it. An image
// of "" is the one ref names already. note goes with what is set aside
// (putBack), and again is what to do when the data can't go back and nothing
// was changed.
func (h *Cmd) goBackTo(ctx context.Context, client *docker.Client, a *catalog.App, ctr docker.Container, image, ref string, cp *backup.UpdateCopy, note backup.UpdateCopy, again string) (aside string, err error) {
	if cp != nil {
		// One cut short before left it stopped: it ran until then.
		_, cut, err := h.cutShort(ctx, client, a)
		if err != nil {
			return "", err
		}
		if aside, err = h.putBack(ctx, client, a, *cp, note); errors.Is(err, errPartlyPutBack) {
			// Half from before the update and half from today: not started
			// on that, on either image (errPartlyPutBack).
			return aside, h.leftStopped(a, aside, err)
		} else if err != nil {
			return "", h.asItWas(ctx, client, a, ctr.Running || cut == leftMixed && !h.theirs(a.ID), err, again)
		}
		// Before the image is changed: cut short between the two, the newer
		// one starts on the older data, as in the update. The other way
		// round, the older would start on data it may not know.
		if err := h.wholeAgain(a, backup.UpdateCopy{Dir: aside}); err != nil {
			return aside, h.leftStopped(a, aside, err)
		}
	}
	if image != "" {
		err = client.Tag(ctx, image, ref)
	}
	if err != nil {
		err = fmt.Errorf("going back to the earlier image: %w", err)
		if cp != nil {
			// Marked again, so --undo can put today's back.
			err = errors.Join(err, stopped.HoldHalf(stopped.Path(h.Root), time.Now(), a.ID), backup.UpdateCopy{App: a.ID, Dir: aside}.Begin())
			err = h.leftStopped(a, aside, err) // the newer image must not start on the older data
		}
		return aside, err
	}
	if err := client.Compose(ctx, h.Project(a.File), a.Profiles, "up", "--detach", "--no-deps", "--force-recreate", a.ID); err != nil {
		return aside, err
	}
	h.jobDone(a.ID)
	return aside, nil
}

// errUnchanged marks a rollback that found, before it changed anything, that
// the app's data can't go back.
var errUnchanged = errors.New("so nothing was changed")

// asItWas ends a rollback whose data can't go back: the app starts again if it
// ran, on the image and data it has.
func (h *Cmd) asItWas(ctx context.Context, client *docker.Client, a *catalog.App, ran bool, why error, again string) error {
	if ran {
		if err := client.Compose(context.WithoutCancel(ctx), h.Project(a.File), a.Profiles, "start", a.ID); err != nil {
			return fmt.Errorf("%s's data can't go back, %w: %w. It did not start again (%w): homelab start %s", a.Name(), errUnchanged, why, err, a.ID)
		}
	}
	h.jobDone(a.ID)
	return fmt.Errorf("%s's data can't go back, %w: %w. %s", a.Name(), errUnchanged, why, again)
}

// leftStopped is a rollback that ended with the app's data changed and no
// version it can run on.
func (h *Cmd) leftStopped(a *catalog.App, aside string, err error) error {
	return fmt.Errorf("%s is left stopped, so nothing changes its data further: %w. What it held today is in %s; homelab rollback %s --undo puts it back", a.Name(), err, h.Rel(aside), a.ID)
}

// copyFor is the copy made before the update that brought the image
// imageID replaced: the one a rollback to imageID puts back.
func (h *Cmd) copyFor(app, imageID string) (*backup.UpdateCopy, bool) {
	cp, ok := backup.LatestCopy(h.StagingDir(), app)
	if !ok || imageID == "" || cp.ImageID != imageID {
		return nil, false
	}
	return &cp, true
}

// HoldUpdates leaves an app out of the nightly updates (UPDATES_HELD), or
// puts it back in; homelab update --all passes over a held app.
func (h *Cmd) HoldUpdates(app string, held bool) error {
	f, err := envfile.Load(h.EnvFile)
	if err != nil {
		return err
	}
	f.Set(updates.HeldKey, updates.SetHeld(f.Map(), app, held))
	return f.Save()
}

// Rollback puts an app back on the image it ran before its last update.
func (h *Cmd) Rollback(ctx context.Context, args []string) error {
	fs := cli.NewFlags("rollback")
	apply := cli.ApplyFlag(fs)
	imageOnly := fs.Bool("image-only", false, "")
	dataOnly := fs.Bool("data", false, "")
	undo := fs.Bool("undo", false, "")
	// Any --delete, an empty one too, only ever deletes: it must not read as a plain rollback.
	var del *string
	fs.Func("delete", "", func(s string) error { del = &s; return nil })
	pos, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	if n := map[bool]int{true: 1}; len(pos) != 1 || n[*imageOnly]+n[*dataOnly]+n[*undo]+n[del != nil] > 1 {
		return fmt.Errorf("usage: homelab rollback <app> [--image-only | --data | --undo | --delete <copy>]")
	}
	if del != nil {
		return h.deleteAside(pos[0], *del, *apply)
	}
	a, ok := h.Catalog.Get(pos[0])
	if !ok || a.Native() != nil {
		return fmt.Errorf("unknown container app %q", pos[0])
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	ctr, ok := cli.RunningContainer(detect.Analyze(h.Catalog, containers), a.ID)
	if !ok {
		// Stopped apps can go back too: the container still names its image.
		for _, c := range containers {
			if c.Service() == a.ID && c.Project() == a.Project() {
				ctr, ok = c, true
			}
		}
	}
	if *undo {
		return h.undoRollback(ctx, client, a, ctr, ok, *apply)
	}
	if !ok {
		return fmt.Errorf("%s is not installed", a.ID)
	}
	path := updates.HistoryPath(h.Root)
	hist := updates.LoadHistory(path)
	was := hist.Clone() // to save only what this rollback changed
	r := hist.Apps[a.ID]
	if *dataOnly {
		return h.restoreData(ctx, client, a, ctr, r, *apply)
	}
	if !hist.CanRollBack(a.ID) {
		return fmt.Errorf("no earlier image of %s is kept: one is kept for a week after each update", a.Name())
	}
	cp, haveCopy := h.copyFor(a.ID, r.Previous)
	u := h.UI
	u.Title("Roll back " + a.Name())
	u.Info("go back to the image it ran before its update on %s", r.Updated.Local().Format("Mon 2 Jan 15:04"))
	switch {
	case *imageOnly:
		u.Info("keep today's data (--image-only)")
		cp = nil
	case haveCopy:
		u.Info("put back its data from just before the update (%s), and set today's aside in %s", h.CopySaid(*cp), h.Rel(h.StagingDir(backup.RolledBackFolder, a.ID)))
	default:
		u.Info("its data stays as it is: no copy from before that update is kept")
	}
	u.Info("hold its nightly updates until homelab updates release %s", a.ID)
	if cp == nil {
		if _, cut, err := h.cutShort(ctx, client, a); err != nil {
			return err
		} else if cut == leftMixed {
			return fmt.Errorf("the last rollback of %s was cut short, so its data is a mix of two days, for no version to run on: homelab rollback %s --undo puts today's back first", a.Name(), a.ID)
		}
	}
	if err := h.GoAhead(*apply, "\nRoll back?"); err != nil {
		return err
	}
	aside, err := h.doRollback(ctx, client, a, ctr, &hist, cp)
	if err != nil {
		_ = updates.SaveChanges(path, was, hist)
		return err
	}
	if aside != "" {
		u.OK("its data is as it was before the update; what it held since is in %s", h.Rel(aside))
		u.Info("homelab rollback %s --undo puts that back, with its version", a.ID)
	}
	if err := updates.SaveChanges(path, was, hist); err != nil {
		return err
	}
	h.KeepVersions(ctx, client) // .env keeps the version it went back to
	h.Record("rollback", a.ID, h.Who(), "Rolled back "+a.Name()+" to the version from before its update")
	u.OK("%s runs the image from before %s; updates held (homelab updates release %s)", a.Name(), r.Updated.Local().Format("2 Jan"), a.ID)
	h.Alert(ctx, "watchtower", notify.Message{Kind: notify.KindUpdates, Title: "Homelab: " + a.Name() + " rolled back", Body: "It runs the version from before its update again. Its nightly updates are held until released.", Tags: []string{"rewind"}})
	return nil
}

// restoreData is homelab rollback <app> --data: after a rollback that kept
// today's data (the watchdog's, or --image-only), the copy from before the
// update goes back under the earlier image the app runs now.
func (h *Cmd) restoreData(ctx context.Context, client *docker.Client, a *catalog.App, ctr docker.Container, r *updates.Record, apply bool) error {
	if r == nil || r.RolledBack.IsZero() {
		return fmt.Errorf("%s was not rolled back: homelab rollback %s puts back its image and its data together", a.Name(), a.ID)
	}
	cp, ok := h.copyFor(a.ID, r.Current)
	if !ok {
		return fmt.Errorf("no copy of %s's data from before its update is kept for the image it runs now", a.Name())
	}
	u := h.UI
	u.Title("Restore " + a.Name() + "'s data")
	u.Info("put back its data from just before the update on %s (%s)", cp.When.Local().Format("Mon 2 Jan 15:04"), h.CopySaid(*cp))
	u.Info("set what it holds now aside in %s, never deleted", h.Rel(h.StagingDir(backup.RolledBackFolder, a.ID)))
	if err := h.GoAhead(apply, "\nRestore its data?"); err != nil {
		return err
	}
	aside, err := h.putBack(ctx, client, a, *cp, h.leaves(ctx, client, a, ctr, h.ImageRef(a, ctr)))
	if errors.Is(err, errPartlyPutBack) {
		return h.leftStopped(a, aside, err)
	}
	if err == nil {
		if err := h.wholeAgain(a, backup.UpdateCopy{Dir: aside}); err != nil {
			return h.leftStopped(a, aside, err)
		}
	}
	if err != nil {
		ctx = context.WithoutCancel(ctx) // interrupted: it holds today's data, and runs again
	}
	uerr := client.Compose(ctx, h.Project(a.File), a.Profiles, "up", "--detach", "--no-deps", a.ID)
	if uerr == nil {
		h.jobDone(a.ID)
	}
	if err != nil && uerr != nil {
		return fmt.Errorf("%w. It did not start again (%w): homelab start %s", err, uerr, a.ID)
	}
	if err == nil {
		err = uerr
	}
	if err != nil {
		return err
	}
	u.OK("%s's data is as it was before the update; what it held since is in %s", a.Name(), h.Rel(aside))
	u.Info("homelab rollback %s --undo puts that back", a.ID)
	return nil
}

// BeforeUpdate dumps the databases of the apps about to be updated (and of
// the databases they use), and notes the images they run now, so the
// update can be undone.
func (h *Cmd) BeforeUpdate(ctx context.Context, client *docker.Client, apps []*catalog.App) error {
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	h.TrackUpdates(ctx, client, containers, false)
	// A second's grace: a dump's file time is the file system's, which may
	// round down.
	h.DumpsSince = time.Now().Add(-time.Second)
	dumps := h.dumpsFor(detect.Analyze(h.Catalog, containers), apps)
	if len(dumps) == 0 {
		return nil
	}
	h.UI.Info("dumping %s first", strings.Join(dumps, ", "))
	if err := h.Backup(ctx, []string{"--apply", "--apps", strings.Join(dumps, ",")}); err != nil {
		return fmt.Errorf("the dump before the update failed, so nothing was updated: %w", err)
	}
	return nil
}

// CopiedFirst is, by name, which of the apps (ids) have a database the
// update dumps first (BeforeUpdate), for its plan to say; none when Docker
// can't be asked.
func (h *Cmd) CopiedFirst(ctx context.Context, ids []string) []string {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil
	}
	report := detect.Analyze(h.Catalog, containers)
	var out []string
	for _, id := range ids {
		if a, ok := h.Catalog.Get(id); ok && len(h.dumpsFor(report, []*catalog.App{a})) > 0 {
			out = append(out, a.Name())
		}
	}
	return out
}

// dumpsFor is which databases to dump before changing apps: each running
// app's own and those of the databases it uses, once each.
func (h *Cmd) dumpsFor(report *detect.Report, apps []*catalog.App) []string {
	var dumps []string
	for _, a := range apps {
		for _, id := range append([]string{a.ID}, a.DependsOn...) {
			if _, running := cli.RunningContainer(report, id); !running {
				continue // nothing to dump from
			}
			if d, ok := h.Catalog.Get(id); ok && d.Meta.Dump != "" && !slices.Contains(dumps, id) {
				dumps = append(dumps, id)
			}
		}
	}
	return dumps
}

// DumpBefore dumps the databases of apps about to start again on changed
// settings (a new address, signing in with Pocket ID, settings changed
// by hand), so what they hold just before is in the backups folder beside
// the nightly dumps, rotated out as they are. what names the change; a
// dump that fails stops it, as before an update.
func (h *Cmd) DumpBefore(ctx context.Context, client *docker.Client, apps []*catalog.App, what string) error {
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	dumps := h.dumpsFor(detect.Analyze(h.Catalog, containers), apps)
	if len(dumps) == 0 {
		return nil
	}
	h.UI.Info("dumping %s first, before %s", strings.Join(dumps, ", "), what)
	if err := h.Backup(ctx, []string{"--apply", "--apps", strings.Join(dumps, ",")}); err != nil {
		return fmt.Errorf("the dump before %s failed, so it was not done: %w", what, err)
	}
	return nil
}

// undoRollback is homelab rollback <app> --undo: after a rollback cut short
// while it replaced the app's data, today's goes back in and the app starts
// again on the version it had. With none cut short, it undoes the newest
// rollback, or return to a night, that worked (undoFinished).
func (h *Cmd) undoRollback(ctx context.Context, client *docker.Client, a *catalog.App, ctr docker.Container, here, apply bool) error {
	today, cut, err := h.cutShort(ctx, client, a)
	switch {
	case err != nil:
		return err
	case cut == notCut:
		if _, ok := backup.ToUndo(h.StagingDir(), a.ID); ok {
			return h.undoFinished(ctx, client, a, apply)
		}
		for _, s := range h.asides() {
			if s.App == a.ID && !s.Versioned {
				return fmt.Errorf("what %s held until %s was set aside without its version, so homelab can't tell which one it belongs to, and there is nothing to undo. It stays in %s", a.Name(), s.When.Local().Format("Mon 2 Jan 15:04"), h.Rel(h.StagingDir(backup.RolledBackFolder, a.ID, s.ID)))
			}
		}
		return fmt.Errorf("no rollback of %s was cut short, so there is nothing to undo", a.Name())
	case cut == ranSince:
		return fmt.Errorf("%s has run since its rollback was cut short, so what it holds now may be newer, and is left as it is. What it held on %s is in %s", a.Name(), today.When.Local().Format("Mon 2 Jan 15:04"), h.Rel(today.Dir))
	}
	h.UI.Title("Undo the rollback of " + a.Name())
	h.UI.Info("put back what it held on %s, from %s", today.When.Local().Format("Mon 2 Jan 15:04"), h.Rel(today.Dir))
	if err := h.GoAhead(apply, "\nPut it back?"); err != nil {
		return err
	}
	// Cut short while the night's version had its name already: that one
	// must not start on today's data.
	other := here && today.ImageID != "" && ctr.ImageID != today.ImageID // its container is that one's
	if today.ImageID != "" {
		if err := h.versionAgain(ctx, client, a, ctr, today); err != nil {
			return h.leftStopped(a, today.Dir, err)
		}
	}
	if err := h.undoPutBack(ctx, client, a, today); err != nil {
		return h.leftStopped(a, today.Dir, partly(err))
	}
	if today.WentBack != nil && !today.WentBack.Held {
		if err := h.HoldUpdates(a.ID, false); err != nil {
			h.UI.Warn("its updates are still held: homelab updates release %s (%v)", a.ID, err)
		}
	}
	if h.theirs(a.ID) {
		if other {
			if err := client.Compose(ctx, h.Project(a.File), a.Profiles, "up", "--no-start", "--no-deps", a.ID); err != nil {
				return err
			}
		}
		h.UI.OK("%s holds what it did before the rollback, and stays stopped, as it was", a.Name())
		return nil
	}
	// Removed since, it has no container to start: made again.
	verb := []string{"start", a.ID}
	switch {
	case !here:
		verb = []string{"up", "--detach", a.ID}
	case other:
		verb = []string{"up", "--detach", "--no-deps", a.ID}
	}
	if err := client.Compose(ctx, h.Project(a.File), a.Profiles, verb...); err != nil {
		return err
	}
	h.UI.OK("%s holds what it did before the rollback, and runs again", a.Name())
	return nil
}
