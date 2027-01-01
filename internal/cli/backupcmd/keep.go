package backupcmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/calibre"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// defaultCopyLimit is UPDATE_COPY_LIMIT's default: the largest folder or
// volume copied before an update (ADR-0020). The databases are dumped
// whatever their size.
const defaultCopyLimit = "2GB"

// updateCopyLimit is UPDATE_COPY_LIMIT in bytes ("2GB", "500MB"); 0 copies
// any size.
func (h *Cmd) updateCopyLimit() int64 {
	s := strings.TrimSpace(h.EnvMap()["UPDATE_COPY_LIMIT"])
	if s == "" {
		s = defaultCopyLimit
	}
	if s == "0" {
		return 0
	}
	if n := int64(cli.ParseSize(s)); n > 0 {
		return n
	}
	return int64(cli.ParseSize(defaultCopyLimit))
}

// dataMounts are the app's own data a copy keeps: the folders inside the
// homelab folder it writes to, and its project's named volumes. Left out:
// what it only reads, recovery-staging (the dumps and restores of the
// backup apps), and folders outside the homelab folder (the media), whose
// apps keep their schemas in their databases.
func (h *Cmd) dataMounts(ctr docker.Container) []docker.Mount {
	staging := h.StagingDir()
	var out []docker.Mount
	for _, m := range ctr.Mounts {
		switch {
		case !m.Writable:
		case m.Type == "bind" && insideFolder(m.Source, h.Root) && !insideFolder(m.Source, staging) && isFolder(m.Source):
			out = append(out, m)
		case m.Type == "volume" && ctr.Project() != "" && strings.HasPrefix(m.Name, ctr.Project()+"_"):
			out = append(out, m)
		}
	}
	return out
}

// insideFolder reports whether path is dir or inside it.
func insideFolder(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isFolder(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// mountRef is how docker run mounts it: the folder, or the volume's name.
func mountRef(m docker.Mount) string {
	if m.Type == "volume" {
		return m.Name
	}
	return m.Source
}

// mountSize is what a folder or volume holds, read from inside a
// container, which reads files any account owns.
func mountSize(ctx context.Context, client *docker.Client, ref string) (int64, error) {
	var out bytes.Buffer
	if err := client.RunTo(ctx, &out, "-v", ref+":/data:ro", "alpine:3", "du", "-sk", "/data"); err != nil {
		return 0, err
	}
	kb, err := strconv.ParseInt(strings.Fields(out.String() + " x")[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("reading the size of %s: %q", ref, out.String())
	}
	return kb * 1024, nil
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// archiveMount writes a gzipped tar of a folder or volume to path, but for
// what is without (paths in it, * for any name).
func archiveMount(ctx context.Context, client *docker.Client, ref, path string, without ...string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	args := []string{"-v", ref + ":/data:ro", "alpine:3", "tar", "czf", "-"}
	for _, w := range without {
		args = append(args, "--exclude", "./"+w)
	}
	err = client.RunTo(ctx, f, append(args, "-C", "/data", ".")...)
	if serr := f.Sync(); err == nil {
		err = serr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("copying %s: %w", ref, err)
	}
	return nil
}

// CopyBeforeUpdate keeps the app's own data just before its update: it
// stops the app, archives each folder and volume it writes to (up to
// UPDATE_COPY_LIMIT each), and keeps its databases' newest dumps beside
// them, made just before by BeforeUpdate. The caller starts the update,
// or the app again if this fails. Older copies of the app go.
func (h *Cmd) CopyBeforeUpdate(ctx context.Context, client *docker.Client, a *catalog.App, ctr docker.Container) (backup.UpdateCopy, error) {
	cp := backup.NewCopy(h.StagingDir(), a.ID, ctr.ImageID, time.Now())
	if err := os.MkdirAll(cp.Dir, 0o700); err != nil {
		return cp, err
	}
	// Its start makes this copy again, with it stopped: here first, so a
	// library that can't be copied leaves the app running as it is.
	if a.ID == calibre.Service {
		if err := calibre.KeepBefore(h.Root, h.EnvFile); err != nil && !errors.Is(err, calibre.ErrBusy) {
			return cp, err
		}
	}
	limit := h.updateCopyLimit()
	mounts := h.dataMounts(ctr)
	sizes := make([]int64, len(mounts))
	for i, m := range mounts {
		n, err := mountSize(ctx, client, mountRef(m))
		if err != nil {
			return cp, err
		}
		sizes[i] = n
	}
	if err := stopped.NoteForAJob(stopped.Path(h.Root), time.Now(), a.ID); err != nil {
		return cp, err
	}
	if err := client.Compose(ctx, h.Project(a.File), a.Profiles, "stop", a.ID); err != nil {
		return cp, err
	}
	for i, m := range mounts {
		kind := "folder"
		if m.Type == "volume" {
			kind = "volume"
		}
		if limit > 0 && sizes[i] > limit {
			cp.Skipped = append(cp.Skipped, backup.SkippedMount{Kind: kind, Source: mountRef(m), Bytes: sizes[i], Why: "larger than UPDATE_COPY_LIMIT (" + cli.Size(limit) + ")"})
			continue
		}
		name := fmt.Sprintf("%d-%s.tar.gz", i+1, unsafeName.ReplaceAllString(filepath.Base(mountRef(m)), "_"))
		if err := archiveMount(ctx, client, mountRef(m), filepath.Join(cp.Dir, name)); err != nil {
			return cp, err
		}
		cp.Mounts = append(cp.Mounts, backup.CopiedMount{Kind: kind, Source: mountRef(m), Target: m.Target, Archive: name, Bytes: sizes[i]})
	}
	for _, id := range append([]string{a.ID}, a.DependsOn...) {
		d, ok := h.Catalog.Get(id)
		if !ok || d.Meta.Dump == "" {
			continue
		}
		dump := NewestIn(h.StagingDir("databases", id))
		if dump == "" {
			continue
		}
		// Only the dump made for this update: an older one (its database
		// was not running, so BeforeUpdate made none) would take the
		// database back to that night if the update were rolled back.
		if info, err := os.Stat(dump); err != nil || h.DumpsSince.IsZero() || info.ModTime().Before(h.DumpsSince) {
			cp.Skipped = append(cp.Skipped, backup.SkippedMount{Kind: "dump", Source: id, Why: "no dump of it was made just before this update, so a rollback leaves its database as it is"})
			continue
		}
		name := id + "-" + filepath.Base(dump)
		if err := os.Link(dump, filepath.Join(cp.Dir, name)); err != nil {
			if err := copyFile(dump, filepath.Join(cp.Dir, name)); err != nil {
				return cp, err
			}
		}
		cp.Dumps = append(cp.Dumps, backup.CopiedDump{App: id, File: name})
	}
	if err := cp.Save(); err != nil {
		return cp, err
	}
	backup.PruneCopies(h.StagingDir(), a.ID)
	return cp, nil
}

// copyFile copies a file, private to this account.
func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, 0o600)
}

// CopySaid is one line on what a copy holds and what it left out.
func (h *Cmd) CopySaid(cp backup.UpdateCopy) string {
	var held []string
	for _, m := range cp.Mounts {
		held = append(held, h.Rel(m.Source))
	}
	for _, d := range cp.Dumps {
		held = append(held, d.App+"'s dump")
	}
	s := "nothing of its own to copy"
	if len(held) > 0 {
		s = "copied " + strings.Join(held, ", ")
	}
	for _, sk := range cp.Skipped {
		if sk.Kind == "dump" {
			s += "; not kept: " + sk.Source + "'s dump (" + sk.Why + ")"
			continue
		}
		s += "; not copied: " + h.Rel(sk.Source) + " (" + cli.Size(sk.Bytes) + ", " + sk.Why + ")"
	}
	return s
}

// jobDone notes that apps stopped for a job (none named: all of them) run
// again, or are to stay stopped.
func (h *Cmd) jobDone(ids ...string) {
	if err := stopped.JobDone(stopped.Path(h.Root), ids...); err != nil {
		h.UI.Warn("could not keep which apps were stopped on purpose: %v", err)
	}
}

// putBack restores a copy: it stops the app, sets today's data aside in
// recovery-staging/rolled-back/<app>/<time>/ (the rollback never deletes
// it), its databases' too, puts each folder and volume back from the copy,
// and loads its PostgreSQL dumps. One that fails after it changed anything
// puts today's back again. The caller starts the app, and calls Finish on
// what was set aside. note is what else its record says (ImageID, Digest,
// WentBack).
func (h *Cmd) putBack(ctx context.Context, client *docker.Client, a *catalog.App, cp, note backup.UpdateCopy) (aside string, err error) {
	// One cut short before: what the app holds now is a mix of two days, so
	// its own data goes back first, or the mix would be set aside as today's.
	was, cut, err := h.cutShort(ctx, client, a)
	switch {
	case err != nil:
		return "", err
	case cut == ranSince:
		// What it holds now is its own, and is set aside below; the earlier
		// copy stays where it is.
		if err := h.dropped(a, was); err != nil {
			return "", err
		}
	case cut == leftMixed:
		if err := h.undoPutBack(ctx, client, a, was); err != nil {
			return was.Dir, partly(err)
		}
	}
	base := h.StagingDir(backup.RolledBackFolder, a.ID, time.Now().Format(backup.CopyStamp))
	if err := os.MkdirAll(filepath.Dir(base), 0o700); err != nil {
		return "", err
	}
	// Its own folder each time, even twice in a second.
	aside = base
	for n := 2; ; n++ {
		if err := os.Mkdir(aside, 0o700); err == nil {
			break
		} else if !os.IsExist(err) {
			return "", err
		}
		aside = fmt.Sprintf("%s-%d", base, n)
	}
	// With nothing put back, today's copy is of what is still there: it goes,
	// as a full drive may be why.
	defer func() {
		if err != nil && !errors.Is(err, errPartlyPutBack) && !errors.Is(err, errPutBackAgain) {
			_ = os.RemoveAll(aside)
			aside = ""
		}
	}()
	if err := stopped.NoteForAJob(stopped.Path(h.Root), time.Now(), a.ID); err != nil {
		return aside, err
	}
	if err := client.Compose(ctx, h.Project(a.File), a.Profiles, "stop", a.ID); err != nil {
		return aside, err
	}
	today := backup.UpdateCopy{App: a.ID, When: time.Now(), ImageID: note.ImageID, Digest: note.Digest, WentBack: note.WentBack, Mounts: cp.Mounts, Dir: aside}
	for _, m := range cp.Mounts {
		if err := archiveMount(ctx, client, m.Source, filepath.Join(aside, m.Archive)); err != nil {
			return aside, fmt.Errorf("setting today's %s aside: %w", m.Source, err)
		}
	}
	// Today's databases too, before anything is put back: one that can't be
	// dumped after the folders were would leave the app on a mix of both days.
	type load struct{ app, ctr, dump string }
	var loads []load
	for _, d := range cp.Dumps {
		db, ok := h.Catalog.Get(d.App)
		if !ok || db.Meta.Dump != "postgres" {
			continue // SQLite files came back with their folder
		}
		if err := h.Backup(ctx, []string{"--apply", "--apps", d.App}); err != nil {
			return aside, fmt.Errorf("dumping today's %s: %w", d.App, err)
		}
		dump := NewestIn(h.StagingDir("databases", d.App))
		name := d.App + "-" + filepath.Base(dump)
		if _, err := backup.CopyVerified(dump, filepath.Join(aside, name)); err != nil {
			return aside, fmt.Errorf("setting today's %s aside: %w", d.App, err)
		}
		today.Dumps = append(today.Dumps, backup.CopiedDump{App: d.App, File: name})
		ctr, err := h.containerOf(ctx, client, db)
		if err != nil {
			return aside, err
		}
		loads = append(loads, load{d.App, ctr, filepath.Join(cp.Dir, d.File)})
	}
	if err := today.Save(); err != nil {
		return aside, err
	}
	// From here on, what fails has changed the app's data: the caller must
	// not start it on what is half put back (errPartlyPutBack), and nor may
	// anything else, should this end here: not up at the next login.
	if err := stopped.HoldHalf(stopped.Path(h.Root), time.Now(), a.ID); err != nil {
		return aside, err
	}
	if err := today.Begin(); err != nil {
		_ = stopped.HalfDone(stopped.Path(h.Root), a.ID)
		return aside, err
	}
	defer func() {
		if errors.Is(err, errPartlyPutBack) {
			err = h.undone(ctx, client, a, today, err)
		}
	}()
	for _, m := range cp.Mounts {
		if err := loadVolume(ctx, client, m.Source, filepath.Join(cp.Dir, m.Archive)); err != nil {
			return aside, partly(fmt.Errorf("putting back %s (today's is in %s): %w", m.Source, h.Rel(aside), err))
		}
	}
	for _, l := range loads {
		if out, err := RestoreDump(ctx, client, l.ctr, l.dump); err != nil {
			return aside, partly(fmt.Errorf("loading %s's dump (today's is in %s): %w\n%s", l.app, h.Rel(aside), err, lastLines(out, 5)))
		}
	}
	return aside, nil
}

// errPartlyPutBack marks a putBack that failed after it had changed the
// app's data: some of it is from before the update and some from today.
// Starting the app on that (a database whose schema an older image does not
// know, beside folders it does) can damage it further, so the caller leaves
// it stopped and says where today's data was set aside.
var errPartlyPutBack = errors.New("its data was only partly put back")

func partly(err error) error { return fmt.Errorf("%w: %w", errPartlyPutBack, err) }

// errPutBackAgain marks a putBack that failed after it had changed the app's
// data, and put all of today's back: the app holds what it did before.
var errPutBackAgain = errors.New("today's data was put back")

// What a rollback that was cut short while it replaced an app's data left.
type cutState int

const (
	notCut    cutState = iota
	leftMixed          // the app hasn't run since: a mix of two days
	ranSince           // started by hand since: newer data than what was set aside
)

// cutShort is the copy set aside by a rollback of a that was cut short, and
// whether the app has run since. If it has, that copy may be weeks older
// than what the app holds, and must not replace it unasked.
func (h *Cmd) cutShort(ctx context.Context, client *docker.Client, a *catalog.App) (backup.UpdateCopy, cutState, error) {
	was, ok, err := backup.Unfinished(h.StagingDir(), a.ID)
	if err != nil {
		return was, notCut, fmt.Errorf("the last rollback of %s was cut short, so its data is a mix of two days, and it is left as it is: %w", a.Name(), err)
	}
	if !ok {
		return was, notCut, nil
	}
	if was.Ran() {
		return was, ranSince, nil
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return was, notCut, err
	}
	for _, c := range containers {
		if c.Service() == a.ID && c.Project() == a.Project() && (c.Running || c.StartedAt.After(was.When)) {
			// Kept, as Docker forgets it once the container is made again.
			if err := was.NoteRan(); err != nil {
				return was, notCut, err
			}
			return was, ranSince, stopped.HalfDone(stopped.Path(h.Root), a.ID)
		}
	}
	return was, leftMixed, nil
}

// wholeAgain ends what Begin and HoldHalf began: a holds one day's data, so
// it may be started again.
func (h *Cmd) wholeAgain(a *catalog.App, aside backup.UpdateCopy) error {
	if err := aside.Finish(); err != nil {
		return err
	}
	return stopped.HalfDone(stopped.Path(h.Root), a.ID)
}

// dropped is wholeAgain for a rollback that came to nothing: it isn't one
// --undo may take back later, over what the app holds by then.
func (h *Cmd) dropped(a *catalog.App, aside backup.UpdateCopy) error {
	if aside.WentBack != nil {
		aside.WentBack = nil
		if err := aside.Save(); err != nil {
			return err
		}
	}
	return h.wholeAgain(a, aside)
}

// AsItIs lets a run on what it holds, a mix of two days, because someone at
// the computer said so. What was set aside stays, and where it is, is said.
func (h *Cmd) AsItIs(a *catalog.App) error {
	was, ok, _ := backup.Unfinished(h.StagingDir(), a.ID) // one that can't be read too
	if !ok {
		return nil
	}
	if err := h.dropped(a, was); err != nil {
		return err
	}
	h.UI.Warn("%s runs on a mix of two days; what it held before is in %s", a.Name(), h.Rel(was.Dir))
	return nil
}

// ToStart is apps, about to be started or updated, less those whose rollback
// was cut short and those that need one of them; an error if that is all of
// them. With asItIs, someone at the computer has them run on what they hold.
func (h *Cmd) ToStart(ctx context.Context, client *docker.Client, apps []*catalog.App, asItIs bool) ([]*catalog.App, error) {
	var refuse func(a *catalog.App, seen map[string]bool) error
	refuse = func(a *catalog.App, seen map[string]bool) error {
		if seen[a.ID] {
			return nil
		}
		seen[a.ID] = true
		if _, cut, err := h.cutShort(ctx, client, a); err != nil {
			return err
		} else if cut == leftMixed {
			return &stopped.CutShortError{App: a.ID}
		}
		for _, id := range a.DependsOn {
			if d, ok := h.Catalog.Get(id); ok {
				if err := refuse(d, seen); err != nil {
					return err
				}
			}
		}
		return nil
	}
	var on []*catalog.App
	var refused []error
	for _, a := range apps {
		if asItIs {
			if err := h.AsItIs(a); err != nil {
				return nil, err
			}
		}
		if err := refuse(a, map[string]bool{}); err != nil {
			refused = append(refused, err)
			continue
		}
		on = append(on, a)
	}
	if len(on) == 0 {
		return nil, errors.Join(refused...)
	}
	for _, err := range refused {
		h.UI.Warn("%v", err)
	}
	return on, nil
}

// theirs says whether a person, or a job of its own, has the app stopped:
// what a rollback leaves as it found it.
func (h *Cmd) theirs(id string) bool {
	s, ok := stopped.Load(stopped.Path(h.Root))[id]
	return ok && s.Why != stopped.ForAJob && s.Why != stopped.HalfPutBack
}

// undone ends a rollback that failed on why with some of the app's data
// changed: today's goes back in, also when it was interrupted. It is
// errPutBackAgain, or, where that failed too, still errPartlyPutBack.
func (h *Cmd) undone(ctx context.Context, client *docker.Client, a *catalog.App, today backup.UpdateCopy, why error) error {
	if err := h.undoPutBack(context.WithoutCancel(ctx), client, a, today); err != nil {
		return partly(fmt.Errorf("%v; putting today's back failed too: %w", trimPartly(why), err))
	}
	return fmt.Errorf("%v, and %w", trimPartly(why), errPutBackAgain)
}

func trimPartly(err error) string {
	return strings.TrimPrefix(err.Error(), errPartlyPutBack.Error()+": ")
}

// undoPutBack puts what a rollback set aside back in place, all of it. It
// may be run again after one cut short: each load replaces what is there.
func (h *Cmd) undoPutBack(ctx context.Context, client *docker.Client, a *catalog.App, today backup.UpdateCopy) error {
	if err := client.Compose(ctx, h.Project(a.File), a.Profiles, "stop", a.ID); err != nil {
		return err
	}
	for _, m := range today.Mounts {
		if err := loadVolume(ctx, client, m.Source, filepath.Join(today.Dir, m.Archive)); err != nil {
			return fmt.Errorf("putting back %s: %w", m.Source, err)
		}
	}
	for _, d := range today.Dumps {
		db, ok := h.Catalog.Get(d.App)
		if !ok {
			return fmt.Errorf("%s is not in the catalog any more", d.App)
		}
		ctr, err := h.databaseUp(ctx, client, db)
		if err != nil {
			return err
		}
		if out, err := RestoreDump(ctx, client, ctr, filepath.Join(today.Dir, d.File)); err != nil {
			return fmt.Errorf("loading %s's dump: %w\n%s", d.App, err, lastLines(out, 5))
		}
	}
	return h.dropped(a, today)
}

// databaseUp is a PostgreSQL's container, started if it isn't running (after
// the computer restarted, up leaves out what only a stopped app needs), and
// taking connections.
func (h *Cmd) databaseUp(ctx context.Context, client *docker.Client, db *catalog.App) (string, error) {
	ctr, err := h.containerOf(ctx, client, db)
	if err != nil {
		if err := client.Compose(ctx, h.Project(db.File), db.Profiles, "up", "--detach", "--no-deps", db.ID); err != nil {
			return "", err
		}
		if ctr, err = h.containerOf(ctx, client, db); err != nil {
			return "", err
		}
	}
	return ctr, pgReady(ctx, client, ctr, 2*time.Minute)
}

// CopyUpdating copies the data of each app whose image the pull just
// changed, and returns the apps to start on their new images. An app whose
// copy failed starts again as it was and is not updated: notCopied, with why.
// waits, asked of each in turn, says why one isn't to be updated, given those
// before it that weren't: it is neither stopped nor copied, as a new copy takes
// the place of the one from its last update (PruneCopies).
func (h *Cmd) CopyUpdating(ctx context.Context, client *docker.Client, ids []string, waits func(id string, notCopied map[string]error) error) (update []string, notCopied map[string]error, copied map[string]docker.Container) {
	copied, notCopied = map[string]docker.Container{}, map[string]error{}
	containers, err := client.Containers(ctx)
	if err != nil {
		h.UI.Warn("no copies before the update: %v", err)
		for _, id := range ids {
			notCopied[id] = err
		}
		return nil, notCopied, copied
	}
	for _, id := range ids {
		if why := waits(id, notCopied); why != nil {
			h.UI.Warn("%s: %v", id, why)
			notCopied[id] = why
			continue
		}
		a, ok := h.Catalog.Get(id)
		var ctr docker.Container
		found := false
		for _, c := range containers {
			if ok && c.Service() == a.ID && c.Project() == a.Project() {
				ctr, found = c, true
			}
		}
		if !found {
			update = append(update, id) // not made yet: nothing to keep
			continue
		}
		if now, err := client.ImageID(ctx, h.ImageRef(a, ctr)); err == nil && now == ctr.ImageID {
			update = append(update, id) // no newer image: compose leaves it be
			continue
		}
		cp, err := h.CopyBeforeUpdate(ctx, client, a, ctr)
		if err != nil {
			h.UI.Warn("%s: the copy of its data before the update failed, so it was not updated: %v", a.Name(), err)
			// An interrupted update too: the copy had stopped it.
			if serr := client.Compose(context.WithoutCancel(ctx), h.Project(a.File), a.Profiles, "start", a.ID); serr != nil {
				h.UI.Warn("%s: starting it again failed too: %v", a.Name(), serr)
			} else {
				h.jobDone(a.ID)
			}
			_ = os.RemoveAll(cp.Dir)
			notCopied[id] = err
			continue
		}
		h.UI.Info("%s: %s (%s)", a.Name(), h.CopySaid(cp), h.Rel(cp.Dir))
		update = append(update, id)
		copied[id] = ctr
	}
	return update, notCopied, copied
}

// ranOn says whether an app's container on another image than old ever started,
// even for a moment, and yes when Docker can't say.
func ranOn(ctx context.Context, client *docker.Client, a *catalog.App, old string) bool {
	containers, err := client.Containers(ctx)
	return err != nil || slices.ContainsFunc(containers, func(c docker.Container) bool {
		return c.Service() == a.ID && c.Project() == a.Project() && c.ImageID != old && (c.Running || !c.StartedAt.IsZero())
	})
}

// BackAfterFailedUp puts each app that was stopped for its copy, and whose
// new image then did not start (Compose's up failed: a port taken, a
// dependency unwell, a new image that cannot run here), back on the image
// it ran, with its data from just before. It never came up on the new one,
// so nothing new is lost (ADR-0020). Before, it stayed stopped: the update
// had stopped it, the watchdog starts no stopped app, and no rollback knew
// of an earlier image, as the new one had never run (Phase 3, flow 3).
func (h *Cmd) BackAfterFailedUp(ctx context.Context, client *docker.Client, copied map[string]docker.Container, why error, hold bool) {
	if len(copied) == 0 {
		return
	}
	ctx = context.WithoutCancel(ctx) // an interrupted update too: they are stopped
	path := updates.HistoryPath(h.Root)
	hist := updates.LoadHistory(path)
	was, heldBefore := hist.Clone(), updates.Held(h.EnvMap())
	for _, id := range slices.Sorted(maps.Keys(copied)) {
		ctr := copied[id]
		a, ok := h.Catalog.Get(id)
		if !ok {
			continue
		}
		cp, ok := backup.LatestCopy(h.StagingDir(), id)
		if !ok || cp.ImageID != ctr.ImageID {
			h.UI.Warn("%s: its new image did not start (%v), and no copy from just before is kept: homelab start %s", a.Name(), why, id)
			continue
		}
		if err := client.Tag(ctx, ctr.ImageID, updates.RollbackRef(id)); err != nil {
			h.UI.Warn("%s: its new image did not start, and its earlier one is not here to go back to (%v): homelab start %s", a.Name(), err, id)
			continue
		}
		r := hist.Apps[id]
		if r == nil {
			r = &updates.Record{}
			hist.Apps[id] = r
		}
		r.Ref, r.Previous, r.Updated, r.HealthyAfter, r.GaveUp = ctr.Image, ctr.ImageID, time.Now(), time.Time{}, time.Time{}
		if now, err := client.ImageID(ctx, h.ImageRef(a, ctr)); err == nil {
			r.Current = now
		}
		ctr.Running = false // its new image is not to be tried again
		_, err := h.doRollback(ctx, client, a, ctr, &hist, &cp)
		if errors.Is(err, errUnchanged) && !ranOn(ctx, client, a, ctr.ImageID) {
			// Its data is as the update found it, so the earlier image alone
			// is safe; one that ran, however briefly, may have converted it.
			_, err = h.doRollback(ctx, client, a, ctr, &hist, nil)
		}
		if err != nil {
			h.UI.Warn("%s: its new image did not start, and going back failed too: %v", a.Name(), err)
			continue
		}
		if !hold {
			// Another app's fault: its own new image was never shown to be
			// bad, so the next night tries it again.
			if !slices.Contains(heldBefore, id) {
				if err := h.HoldUpdates(id, false); err != nil {
					h.UI.Warn("%s: its nightly updates are still off: %v", a.Name(), err)
				}
			}
			h.UI.OK("%s: %v, so it runs the one from before again, with its data from just before", a.Name(), why)
			h.Record("rollback", id, h.Who(), "Went back to the version from before its update, which was cut short")
			continue
		}
		h.UI.OK("%s: its new image did not start, so it runs the one from before again, with its data from just before; its updates are held until homelab updates release %s", a.Name(), id)
		h.Record("rollback", id, h.Who(), "Went back to the version from before its update, which did not start")
	}
	if err := updates.SaveChanges(path, was, hist); err != nil {
		h.UI.Warn("could not save the update history: %v", err)
	}
}

// HalfPutBack looks after the note that an app's data is half put back
// (stopped.HalfPutBack), when no job runs. Running, it was started outside
// the homelab (Docker Desktop): that is kept, as Docker forgets it, and the
// note goes. With no mark beside the copy, the rollback ended between the
// two, with one day's data: the app is the awake job's to start, or as the
// person who had stopped it left it.
func (h *Cmd) HalfPutBack(id string, running bool) {
	path := stopped.Path(h.Root)
	was, cut, err := backup.Unfinished(h.StagingDir(), id)
	switch {
	case running && cut && err == nil:
		if err := was.NoteRan(); err != nil {
			h.UI.Warn("%s: %v", id, err)
			return
		}
	case cut || running && err != nil:
		return
	}
	err = stopped.HalfDone(path, id)
	if err == nil && !running {
		err = stopped.NoteForAJob(path, time.Now(), id)
	}
	if err != nil {
		h.UI.Warn("could not keep which apps were stopped on purpose: %v", err)
	}
}
