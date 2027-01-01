package backupcmd

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/ports"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// restorable is canGoBack, and no for the apps that can be checked for a
// night but not yet taken back to one.
func (h *Cmd) restorable(a *catalog.App) (folders []nightFolder, beside []string, db *catalog.App, err error) {
	no := func(why string) error { return &notByItself{a.Name(), why} }
	switch a.ID {
	case "vaultwarden":
		return nil, nil, nil, no("bring it back by hand (docs/Disaster Recovery.md)")
	case "duplicati", "kopia":
		// With an earlier record of what is at the destination, every backup
		// after it could fail.
		return nil, nil, nil, no("it makes the backups")
	case "tailscale":
		return nil, nil, nil, no("an earlier sign-in would take this computer off your tailnet")
	}
	for _, o := range h.Catalog.Apps {
		if o.NetworkMode == "service:"+a.ID {
			return nil, nil, nil, no(o.Name() + " connects through it")
		}
	}
	return h.canGoBack(a)
}

// notByItself is why an app can't go back to a night by itself yet.
type notByItself struct{ app, why string }

func (e *notByItself) Error() string {
	return e.app + " can't go back to a night by itself yet: " + e.why
}

// restoreApp is homelab restore app: an app goes back to what it held on a
// night, with the version it ran then. The night is brought back to one side
// and checked whole before the app is stopped (checkNight's own steps), and
// then it goes in as a rollback's copy does (putBack): what the app holds
// today is set aside first, and never deleted. An app that doesn't come up on
// it gets today's back.
func (h *Cmd) restoreApp(ctx context.Context, args []string) error {
	if h.Who() != history.ThisComputer {
		return errors.New("an app goes back to a night only at the homelab's computer")
	}
	flags := cli.NewFlags("restore")
	apply := cli.ApplyFlag(flags)
	date := flags.String("night", "", "")
	keep := flags.Bool("keep", false, "")
	pos, err := cli.ParseFlags(flags, args)
	if err != nil {
		return err
	}
	day, derr := time.ParseInLocation("2006-01-02", *date, time.Local)
	if len(pos) != 1 || derr != nil {
		return errors.New("usage: homelab restore app <app> --night 2026-12-30 [--keep] (homelab restore lists the nights)")
	}
	a, ok := h.Catalog.Get(pos[0])
	if !ok {
		return fmt.Errorf("unknown app %q", pos[0])
	}
	n := &night{app: a}
	if n.folders, n.beside, n.db, err = h.restorable(a); err != nil {
		return err
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	if _, err := h.readyToGoBack(ctx, client, n, *keep); err != nil {
		return err
	}
	c, err := h.DuplicatiLogin(ctx)
	if err != nil {
		return err
	}
	held, err := h.findNight(ctx, c, n, day)
	if err != nil {
		return err
	}
	u := h.UI
	u.Title("Take " + a.Name() + " back to " + nightWords(n.at))
	u.Info("its data and the version it ran come back from that night; what it got since isn't in them")
	u.Info("what it holds now is set aside in %s, never deleted", h.Rel(h.StagingDir(backup.RolledBackFolder, a.ID)))
	if len(n.beside) > 0 {
		u.Info("its %s stays as now", strings.Join(n.beside, " and "))
	}
	u.Info("hold its updates until homelab updates release %s", a.ID)
	u.Info("homelab rollback %s --undo takes all of this back", a.ID)
	if err := h.GoAhead(*apply, "\nTake it back?"); err != nil {
		return err
	}

	// Again, now that no other job can change it.
	ctr, err := h.readyToGoBack(ctx, client, n, *keep)
	if err != nil {
		return err
	}
	u.Step(1, 4, "Bringing that night back to one side")
	if err := h.roomToGoBack(ctx, client, n, held); err != nil {
		return err
	}
	n.dir = h.StagingDir("night", a.ID)
	if err := h.ClearNight(ctx); err != nil { // one cut short
		return err
	}
	defer func() {
		if err := ClearRestore(n.dir); err != nil {
			u.Warn("what was brought back is still in %s: %v", h.Rel(n.dir), err)
		}
	}()
	if err := h.fetchNight(ctx, c, n, held); err != nil {
		return err
	}
	u.Step(2, 4, "Checking it")
	if err := h.nightVersion(ctx, client, n); err != nil {
		return err
	}
	if err := h.nightDatabases(ctx, client, n); err != nil {
		return err
	}
	ref := h.ImageRef(a, ctr)
	image, err := h.nightImage(ctx, client, n, ref)
	if err != nil {
		return err
	}
	cp, err := h.nightCopy(ctx, client, n, image)
	if err != nil {
		return err
	}

	u.Step(3, 4, "Putting it in place")
	now := before{app: a, ctr: ctr, ref: ref, on: "that night's data", did: "go back to that night"}
	note := h.leaves(ctx, client, a, ctr, ref)
	note.WentBack.To = n.at
	aside, err := h.swap(ctx, client, n, now, cp, note, "Nothing of that night is in place: put that right and try again")
	if err != nil {
		return err
	}
	h.Record("rollback", a.ID, h.Who(), "Took "+a.Name()+" back to "+nightWords(n.at))
	u.OK("%s is back to %s. What it held until now is in %s", a.Name(), nightWords(n.at), h.Rel(aside))
	u.Info("the wrong night? homelab rollback %s --undo puts that back, with its version", a.ID)
	u.Info("its updates are held, so it stays on that night's version: homelab updates release %s", a.ID)
	if len(n.beside) > 0 {
		u.Info("its %s is as it was: have %s scan it again", strings.Join(n.beside, " and "), a.Name())
	}
	return nil
}

// leaves is the version an app is about to leave, and whether its updates are
// held, for the record of what is set aside (putBack).
func (h *Cmd) leaves(ctx context.Context, client *docker.Client, a *catalog.App, ctr docker.Container, ref string) backup.UpdateCopy {
	if ctr.ImageID == "" {
		return backup.UpdateCopy{}
	}
	note := backup.UpdateCopy{ImageID: ctr.ImageID, WentBack: &backup.WentBack{Held: slices.Contains(updates.Held(h.EnvMap()), a.ID)}}
	if digests, err := client.RepoDigests(ctx, ctr.ImageID); err == nil {
		note.Digest = backup.RepoDigest(ref, digests)
	}
	return note
}

// swap puts cp in place of what an app holds, with the version it belongs to
// (cp.ImageID, which is here), sets what it held aside with note, holds its
// updates, and waits until it is well. An app that isn't gets back what it
// held and ran (todayAgain).
func (h *Cmd) swap(ctx context.Context, client *docker.Client, n *night, today before, cp, note backup.UpdateCopy, again string) (string, error) {
	a, u := today.app, h.UI
	path := updates.HistoryPath(h.Root)
	hist := updates.LoadHistory(path)
	was := hist.Clone()
	today.held = slices.Contains(updates.Held(h.EnvMap()), a.ID)
	image := cp.ImageID
	today.image = today.ctr.ImageID
	if now, _ := client.ImageID(ctx, today.ref); now == image {
		image = "" // the name has it already, and keeps it
		if today.image == cp.ImageID {
			today.image = ""
		}
	}
	aside, err := h.goBackTo(ctx, client, a, today.ctr, image, today.ref, &cp, note, again)
	today.aside = aside
	if err != nil {
		if aside == "" || errors.Is(err, errPartlyPutBack) || stopped.CutShort(h.Root, a.ID) {
			return "", err
		}
		// The other data is in, and the app wouldn't start on it.
		return "", h.todayAgain(ctx, client, today, err)
	}
	// It runs what belongs to that data, which is no update to go back from.
	hist.Apps[a.ID] = &updates.Record{Ref: today.ctr.Image, Current: cp.ImageID}
	if err := errors.Join(updates.SaveChanges(path, was, hist), h.HoldUpdates(a.ID, true)); err != nil {
		u.Warn("its updates could not be held: %v", err)
	}
	u.Step(4, 4, "Waiting until %s answers", a.Name())
	if err := h.wellOnNight(ctx, client, n); err != nil {
		if serr := updates.SaveChanges(path, hist, was); serr != nil {
			u.Warn("could not save the update history: %v", serr)
		}
		return "", h.todayAgain(ctx, client, today, err)
	}
	_ = client.RemoveImage(ctx, updates.RollbackRef(a.ID))
	h.KeepVersions(ctx, client)
	return aside, nil
}

// undoFinished is homelab rollback <app> --undo after a rollback, or a return
// to a night, that worked: what it set aside goes back in, with the version the app ran then,
// and what the app holds now is set aside in its turn.
func (h *Cmd) undoFinished(ctx context.Context, client *docker.Client, a *catalog.App, apply bool) error {
	if h.Who() != history.ThisComputer {
		return errors.New("a rollback is undone only at the homelab's computer")
	}
	cp, ctr, n, err := h.readyToUndo(ctx, client, a)
	if err != nil {
		return err
	}
	u := h.UI
	title := "Undo the rollback of " + a.Name()
	if !cp.WentBack.To.IsZero() {
		title = "Undo taking " + a.Name() + " back to " + nightWords(cp.WentBack.To)
	}
	u.Title(title)
	u.Info("put back what it held on %s, and the version it ran then", nightWords(cp.When))
	u.Info("what it holds now, and anything new in it since, is set aside in %s, never deleted", h.Rel(h.StagingDir(backup.RolledBackFolder, a.ID)))
	if err := h.GoAhead(apply, "\nPut it back?"); err != nil {
		return err
	}

	// Again, now that no other job can change it.
	if cp, ctr, n, err = h.readyToUndo(ctx, client, a); err != nil {
		return err
	}
	u.Step(1, 4, "Checking what was set aside")
	for _, m := range cp.Mounts {
		if err := wholeGzip(filepath.Join(cp.Dir, m.Archive)); err != nil {
			return fmt.Errorf("what was set aside isn't whole, so nothing was changed: %w", err)
		}
	}
	for _, d := range cp.Dumps {
		if err := wholeGzip(filepath.Join(cp.Dir, d.File)); err != nil {
			return fmt.Errorf("what was set aside isn't whole, so nothing was changed: %w", err)
		}
	}
	if err := h.roomToUndo(ctx, client, cp); err != nil {
		return err
	}
	u.Step(2, 4, "Finding its version")
	now := before{app: a, ctr: ctr, ref: h.ImageRef(a, ctr), on: "what was set aside", did: "get back what was set aside"}
	if cp.ImageID, err = h.versionHere(ctx, client, a, cp.ImageID, cp.Digest, now.ref); err != nil {
		return err
	}
	u.Step(3, 4, "Putting it in place")
	note := h.leaves(ctx, client, a, ctr, now.ref)
	note.WentBack = nil // an undo isn't undone
	aside, err := h.swap(ctx, client, n, now, cp, note, "What was set aside is still there: put that right and try again")
	if err != nil {
		return err
	}
	held := cp.WentBack.Held
	cp.WentBack = nil // undone
	if err := cp.Save(); err != nil {
		u.Warn("%s is still noted as not put back: %v", h.Rel(cp.Dir), err)
	}
	if !held {
		if err := h.HoldUpdates(a.ID, false); err != nil {
			u.Warn("its updates are still held: homelab updates release %s (%v)", a.ID, err)
		}
	}
	h.Record("rollback", a.ID, h.Who(), "Put back what "+a.Name()+" held before it went back")
	u.OK("%s holds what it did on %s again. What it held until now is in %s", a.Name(), nightWords(cp.When), h.Rel(aside))
	return nil
}

// readyToUndo is what undoFinished puts back, the app's container, and what
// wellOnNight looks at; or why it can't go now.
func (h *Cmd) readyToUndo(ctx context.Context, client *docker.Client, a *catalog.App) (backup.UpdateCopy, docker.Container, *night, error) {
	n := &night{app: a}
	cp, ok := backup.ToUndo(h.StagingDir(), a.ID)
	if !ok {
		return cp, docker.Container{}, nil, fmt.Errorf("nothing of %s is set aside to put back", a.Name())
	}
	for _, m := range cp.Mounts {
		n.folders = append(n.folders, nightFolder{here: m.Source, target: m.Target})
	}
	n.dump = cp.Dir // its database is among them
	for _, d := range cp.Dumps {
		if db, ok := h.Catalog.Get(d.App); ok && db.Meta.Dump == "postgres" {
			n.db = db
		}
	}
	ctr, err := h.whole(ctx, client, n)
	return cp, ctr, n, err
}

// roomToUndo is whether the drive has room to set aside what the app holds
// now, and for what goes in its place.
func (h *Cmd) roomToUndo(ctx context.Context, client *docker.Client, cp backup.UpdateCopy) error {
	var need int64
	for _, m := range cp.Mounts {
		now, err := mountSize(ctx, client, m.Source)
		if err != nil {
			return err
		}
		need += now
		if st, err := os.Stat(filepath.Join(cp.Dir, m.Archive)); err == nil {
			need += 2 * st.Size()
		}
	}
	return h.roomFor(nil, uint64(max(need, 0))) // #nosec G115 -- never negative
}

// wholeGzip reads a compressed file to its end: one cut short or damaged is
// an error.
func wholeGzip(file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err == nil {
		_, err = io.Copy(io.Discard, z) // #nosec G110 -- only read
	}
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	return nil
}

// versionAgain gives an app's image name back to the version it ran when
// today was set aside, which is then no update.
func (h *Cmd) versionAgain(ctx context.Context, client *docker.Client, a *catalog.App, ctr docker.Container, today backup.UpdateCopy) error {
	ref := h.ImageRef(a, ctr)
	id, err := h.versionHere(ctx, client, a, today.ImageID, today.Digest, ref)
	if err != nil {
		return err
	}
	if now, _ := client.ImageID(ctx, ref); now == id {
		return nil
	}
	if err := client.Tag(ctx, id, ref); err != nil {
		return err
	}
	path := updates.HistoryPath(h.Root)
	hist := updates.LoadHistory(path)
	was := hist.Clone()
	hist.Apps[a.ID] = &updates.Record{Ref: ref, Current: id}
	return updates.SaveChanges(path, was, hist)
}

// readyToGoBack is the app's container, or why it can't go back now.
func (h *Cmd) readyToGoBack(ctx context.Context, client *docker.Client, n *night, keep bool) (docker.Container, error) {
	a := n.app
	for _, f := range n.folders {
		if lacks, err := backup.Unreadable(f.here); err != nil {
			return docker.Container{}, err
		} else if lacks {
			return docker.Container{}, &notByItself{a.Name(), "some of its files are for it alone to read, so no backup has them"}
		}
	}
	if !keep {
		for _, s := range h.asides() {
			if s.App == a.ID {
				return docker.Container{}, fmt.Errorf("what %s held until %s is still set aside. To keep that too, add --keep; to delete it: homelab rollback %s --delete %s", a.Name(), s.When.Local().Format("Mon 2 Jan 15:04"), a.ID, s.ID)
			}
		}
	}
	return h.whole(ctx, client, n)
}

// whole is the app's container, or why its data can't be replaced now: it
// isn't installed, or what it holds is half of something else.
func (h *Cmd) whole(ctx context.Context, client *docker.Client, n *night) (docker.Container, error) {
	a := n.app
	containers, err := client.Containers(ctx)
	if err != nil {
		return docker.Container{}, err
	}
	i := slices.IndexFunc(containers, func(c docker.Container) bool { return c.Service() == a.ID && c.Project() == a.Project() })
	if i < 0 {
		return docker.Container{}, fmt.Errorf("%s is not installed: install it first", a.Name())
	}
	if _, cut, err := h.cutShort(ctx, client, a); err != nil {
		return docker.Container{}, err
	} else if cut == leftMixed {
		return docker.Container{}, &stopped.CutShortError{App: a.ID}
	}
	if half := HalfDBUpgrade(h.Root); n.db != nil && half != "" {
		return docker.Container{}, fmt.Errorf("an upgrade of %s stopped halfway: homelab db upgrade puts it back first", half)
	}
	return containers[i], nil
}

// roomToGoBack is roomFor, with room for what goes in place and for what is
// set aside.
func (h *Cmd) roomToGoBack(ctx context.Context, client *docker.Client, n *night, held []duplicati.Held) error {
	var today int64
	for _, f := range n.folders {
		size, err := mountSize(ctx, client, f.here)
		if err != nil {
			return err
		}
		today += size
	}
	for _, e := range held {
		today += 2 * max(e.Size, 0) // its archive, and the folder it becomes
	}
	return h.roomFor(held, uint64(max(today, 0))) // #nosec G115 -- never negative
}

// nightImage is the ID of the image the app ran that night, fetched if it
// isn't here, and able to take ref, the name its compose file uses.
func (h *Cmd) nightImage(ctx context.Context, client *docker.Client, n *night, ref string) (string, error) {
	rec, err := n.ran()
	if err != nil {
		return "", err
	}
	return h.versionHere(ctx, client, n.app, rec.ImageID, rec.Digest, ref)
}

// versionHere is the ID of the image an app ran then, fetched by its digest if
// it isn't here, and able to take ref, the name its compose file uses.
func (h *Cmd) versionHere(ctx context.Context, client *docker.Client, a *catalog.App, image, digest, ref string) (string, error) {
	id, err := client.ImageID(ctx, image)
	if err != nil || id == "" {
		if digest == "" {
			return "", fmt.Errorf("the version %s ran then isn't here any more, and can't be downloaded", a.Name())
		}
		if err := client.Pull(ctx, digest); err != nil {
			return "", fmt.Errorf("the version %s ran then could not be downloaded: %w", a.Name(), err)
		}
		if id, err = client.ImageID(ctx, digest); err != nil || id == "" {
			return "", fmt.Errorf("the version %s ran then was downloaded, and isn't here: %w", a.Name(), err)
		}
	}
	if now, _ := client.ImageID(ctx, ref); now != id && strings.Contains(ref, "@") {
		return "", fmt.Errorf("%s is set to one version (%s), not the one it ran then", a.Name(), ref)
	}
	return id, nil
}

// nightCopy is what was brought back, as a rollback's copy: an archive of
// each folder, with the night's checked copy of the app's SQLite database in
// its place, and its PostgreSQL dump.
func (h *Cmd) nightCopy(ctx context.Context, client *docker.Client, n *night, image string) (backup.UpdateCopy, error) {
	cp := backup.UpdateCopy{App: n.app.ID, When: n.at, ImageID: image, Dir: filepath.Join(n.dir, "copy")}
	if err := os.Mkdir(cp.Dir, 0o700); err != nil {
		return cp, err
	}
	const replaced = "that-night"
	put := n.dump == "" || n.db != nil
	for i, f := range n.folders {
		var without []string
		if own := n.ownDatabase(f); own != "" {
			at := compose.ResolvedVolume{Source: f.back, Target: "/night"}
			if err := h.putSQLite(ctx, client, at, "/night/"+own, filepath.Join(n.dir, "database", path.Base(n.dump)), replaced); err != nil {
				return cp, fmt.Errorf("putting the copy of its database in place: %w", err)
			}
			put = true
			// The file the app was writing, and its log (nightDatabases).
			without = []string{own + ".damaged-" + replaced + "*", path.Join(path.Dir(own), "logs.db*")}
		}
		// After the database, which has the brought back file's owner.
		if err := client.RunTo(ctx, io.Discard, "-v", f.here+":/today:ro", "-v", f.back+":/night", "alpine:3", "sh", "-c", OwnersScript, "sh", "/today", "/night"); err != nil {
			return cp, fmt.Errorf("giving its files back to it: %w", err)
		}
		name := fmt.Sprintf("%d-%s.tar.gz", i+1, unsafeName.ReplaceAllString(filepath.Base(f.here), "_"))
		if err := archiveMount(ctx, client, f.back, filepath.Join(cp.Dir, name), without...); err != nil {
			return cp, err
		}
		cp.Mounts = append(cp.Mounts, backup.CopiedMount{Kind: "folder", Source: f.here, Target: f.target, Archive: name})
	}
	if !put {
		return cp, errors.New("the copy of its database has no place among its folders")
	}
	if n.db != nil {
		file := path.Base(n.dump)
		if err := os.Rename(filepath.Join(n.dir, "database", file), filepath.Join(cp.Dir, file)); err != nil {
			return cp, err
		}
		cp.Dumps = []backup.CopiedDump{{App: n.db.ID, File: file}}
	}
	return cp, nil
}

// OwnersScript gives what was brought back, in $2, the owners and modes
// today's has, in $1. Duplicati runs as the household's account, so on Linux
// all it brings back is that account's, and read-only where it was another's
// (seen on 2.4.1.1): an app that runs as another can't write to it. What
// today's hasn't got takes the owner of what is beside it there, or else of
// the folder it is in, who may write to it. Only what differs is changed.
const OwnersScript = `set -e
w="$(mktemp -d)"; trap 'rm -rf "$w"' EXIT
(cd "$1" && find . -exec stat -c '%u:%g %a %n' {} +) > "$w/today"
(cd "$2" && find . -exec stat -c '%u:%g %a %n' {} +) > "$w/night"
awk '{ owner = $1; mode = $2; path = substr($0, length($1) + length($2) + 3); dir = path; sub(/\/[^\/]*$/, "", dir) }
NR == FNR { own[path] = owner; may[path] = mode; if (path != "." && !(dir in beside)) beside[dir] = owner; next }
{ if (!(path in own)) own[path] = (dir in beside) ? beside[dir] : own[dir]
  if (!(path in may)) {
    at = length(mode) - 2; user = substr(mode, at, 1)
    may[path] = (at > 0 && int(user / 2) % 2 == 0) ? substr(mode, 1, at - 1) (user + 2) substr(mode, at + 1) : mode
  }
  if (own[path] == "") own[path] = owner
  if (own[path] != owner || may[path] != mode) print own[path] " " may[path] " " path }' "$w/today" "$w/night" > "$w/change"
cd "$2"
while IFS= read -r line; do
  owner="${line%% *}"; line="${line#* }"; mode="${line%% *}"; path="${line#* }"
  chown -h "$owner" "$path"
  [ -L "$path" ] || chmod "$mode" "$path"
done < "$w/change"`

// GoBackWait is how long an app has to answer on a night's data, and
// GoBackEvery how often it is looked at.
var GoBackWait, GoBackEvery = 5 * time.Minute, 3 * time.Second

// wellOnNight waits until the app runs steadily on what was put in place, its
// page answers, and it has opened its database; or says what it still lacks.
func (h *Cmd) wellOnNight(ctx context.Context, client *docker.Client, n *night) error {
	a := n.app
	page := ports.AppWebURL(h.Catalog, a, compose.MapLookup(h.EnvMap()))
	// Seen once: an app may close its connections when it has nothing to ask.
	opened := n.db == nil
	look := func() error {
		containers, err := client.Containers(ctx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(containers, func(c docker.Container) bool { return c.Service() == a.ID && c.Project() == a.Project() })
		if i < 0 || !containers[i].Running || containers[i].State == "restarting" {
			return errors.New("it doesn't stay running")
		}
		if !opened {
			ctr, err := h.containerOf(ctx, client, n.db)
			if err != nil {
				return err
			}
			out, err := client.Exec(ctx, ctr, "sh", "-c", connectedScript)
			if err != nil {
				return err
			}
			opened = strings.TrimSpace(string(out)) == "yes"
		}
		if s := containers[i].Health; s != "" && s != "healthy" {
			return fmt.Errorf("it is %s", s)
		}
		if page != "" {
			if r := health.Check(ctx, &http.Client{Timeout: 10 * time.Second}, page, page); !r.OK() {
				return errors.New("its page doesn't answer: " + r.Problem())
			}
		}
		if !opened {
			return errors.New("it hasn't opened its database")
		}
		return nil
	}
	wait, cancel := context.WithTimeout(ctx, GoBackWait)
	defer cancel()
	for steady := 0; ; {
		err := look()
		if steady++; err != nil {
			steady = 0
		}
		if steady >= 3 {
			if err = h.openedSQLite(ctx, client, n); err == nil {
				return nil
			}
		}
		select {
		case <-wait.Done():
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err == nil {
				err = errors.New("it doesn't stay running")
			}
			return err
		case <-time.After(GoBackEvery):
		}
	}
}

// connectedScript prints yes when something other than this script's own
// host is connected to the PostgreSQL.
const connectedScript = `psql -U "$POSTGRES_USER" -d postgres -Atc "select 'yes' from pg_stat_activity where client_addr is not null limit 1"`

// openedSQLite is whether the app's own SQLite database is whole with the app
// running on it. One copied while it is written can read as damaged: the
// caller asks again.
func (h *Cmd) openedSQLite(ctx context.Context, client *docker.Client, n *night) error {
	for _, f := range n.folders {
		own := n.ownDatabase(f)
		if own == "" {
			continue
		}
		state, err := backup.CheckSQLite(ctx, client, f.here, "/data", "/data/"+own)
		if err != nil {
			return err
		}
		if state != backup.SQLiteGood {
			return fmt.Errorf("its database is %s", state)
		}
	}
	return nil
}

// before is an app as it was before it went back to a night.
type before struct {
	app   *catalog.App
	ctr   docker.Container
	aside string // what it held
	image string // the one it ran, "" when ref still stands for what it did
	ref   string
	held  bool // its updates were

	on, did string // what was put in its place, and what it was to do, in words
}

// todayAgain puts an app that isn't well on a night's data back as it was:
// its version, then its data. Marked from the start, so that one cut short is
// homelab rollback --undo's to end, and nothing starts the app meanwhile.
func (h *Cmd) todayAgain(ctx context.Context, client *docker.Client, was before, why error) error {
	ctx = context.WithoutCancel(ctx) // interrupted too: it isn't left like that
	a := was.app
	h.UI.Warn("%s isn't well on %s (%v): putting today's back", a.Name(), was.on, why)
	err := client.Compose(ctx, h.Project(a.File), a.Profiles, "stop", a.ID)
	if err == nil {
		err = errors.Join(stopped.HoldHalf(stopped.Path(h.Root), time.Now(), a.ID), backup.UpdateCopy{App: a.ID, Dir: was.aside}.Begin())
	}
	var today backup.UpdateCopy
	if err == nil {
		today, _, err = backup.Unfinished(h.StagingDir(), a.ID)
	}
	if err == nil && was.image != "" {
		err = client.Tag(ctx, was.image, was.ref)
	}
	if err == nil {
		err = h.undoPutBack(ctx, client, a, today)
	}
	if err != nil {
		return h.leftStopped(a, was.aside, err)
	}
	if !was.held {
		if err := h.HoldUpdates(a.ID, false); err != nil {
			h.UI.Warn("its updates are still held: homelab updates release %s (%v)", a.ID, err)
		}
	}
	up := []string{"up", "--detach", "--no-deps", "--force-recreate", a.ID}
	if !was.ctr.Running {
		up = []string{"up", "--no-start", "--no-deps", "--force-recreate", a.ID}
	}
	if err := client.Compose(ctx, h.Project(a.File), a.Profiles, up...); err != nil {
		return fmt.Errorf("%s holds what it did before, but did not start (%w): homelab start %s", a.Name(), err, a.ID)
	}
	h.jobDone(a.ID)
	return fmt.Errorf("%s did not %s: %w. It is as it was before, data and version", a.Name(), was.did, why)
}

// cantGoBack is a row for each installed app that keeps data and can't go
// back to a night by itself, with why; none when Docker can't be asked.
func (h *Cmd) cantGoBack(ctx context.Context) (rows [][]string) {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil
	}
	for _, a := range h.Catalog.Apps {
		here := slices.ContainsFunc(containers, func(c docker.Container) bool { return c.Service() == a.ID && c.Project() == a.Project() })
		if !here || a.Meta.Dump == "postgres" || !slices.ContainsFunc(a.Volumes, func(v compose.Volume) bool { return !v.ReadOnly && v.Source != "" }) {
			continue
		}
		var no *notByItself
		if _, _, _, err := h.restorable(a); errors.As(err, &no) {
			rows = append(rows, []string{a.Name(), no.why})
		}
	}
	return rows
}
