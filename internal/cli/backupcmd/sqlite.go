package backupcmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
)

// restoreSQLite checks each SQLite database that came back with its app's
// folder, before the app starts on it, and puts the newest checked copy in
// its place only where the file is damaged or missing. Duplicati copies the
// folder while the app writes, so the file can be torn; a database in a named
// volume (DroppedNeedle's) isn't in any folder, so only the copy has it. A
// good file is left alone: it is newer than the copy. starting are the apps
// about to start.
func (h *Cmd) restoreSQLite(ctx context.Context, client *docker.Client, starting []string) error {
	var containers []docker.Container
	home, _ := os.UserHomeDir()
	env := h.EnvMap()
	checked := 0
	for _, a := range h.Catalog.Apps {
		db, ok := strings.CutPrefix(a.Meta.Dump, "sqlite:")
		if !ok {
			continue
		}
		copies := backup.SQLiteCopies(h.StagingDir("databases", a.ID), a.ID)
		mount, ok := a.SQLiteMount()
		if len(copies) == 0 || !ok {
			continue
		}
		at, err := mount.Resolve(compose.MapLookup(env), a.File.Dir, home)
		if err != nil {
			return fmt.Errorf("%s's data folder: %w", a.ID, err)
		}
		if at.Bind {
			// An app removed with its data keeps its old copies: not put back.
			if _, err := os.Stat(at.Source); err != nil && !slices.Contains(starting, a.ID) {
				continue
			}
			if err := os.MkdirAll(at.Source, 0o755); err != nil {
				return err
			}
		}
		if checked == 0 {
			h.UI.Info("checking the apps' SQLite databases")
			if err := h.ensureSQLiteImage(ctx, client); err != nil {
				return err
			}
			if containers, err = client.Containers(ctx); err != nil {
				return err
			}
		}
		checked++
		if !at.Bind {
			at.Source, err = h.appVolume(ctx, client, a, at.Source)
			if err != nil {
				return err
			}
		}
		put := func() error { return h.sqliteBack(ctx, client, a, at, db, copies) }
		// Over a homelab still running (--force): never under a running app.
		if ctr, ok := cli.RunningContainer(detect.Analyze(h.Catalog, containers), a.ID); ok {
			err = client.WhileStopped(ctx, ctr.Name, put)
		} else {
			err = put()
		}
		if err != nil {
			return err
		}
	}
	if checked > 0 {
		h.UI.OK("SQLite databases checked: %d", checked)
	}
	return nil
}

// sqliteBack checks one app's database, at db in the mount at, and puts the
// newest of its copies that is good in the place of a damaged or missing one.
func (h *Cmd) sqliteBack(ctx context.Context, client *docker.Client, a *catalog.App, at compose.ResolvedVolume, db string, copies []string) error {
	state, err := backup.CheckSQLite(ctx, client, at.Source, at.Target, db)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		h.UI.Warn("%s: its database couldn't be checked, so it is left as it came back: %v", a.ID, err)
		return nil
	}
	if state == backup.SQLiteGood {
		return nil
	}
	stamp := time.Now().Format("20060102-150405")
	for _, c := range copies {
		err := h.putSQLite(ctx, client, at, db, c, stamp)
		if errors.Is(err, errBadCopy) {
			h.UI.Warn("%s: %s can't be used: %v", a.ID, filepath.Base(c), err)
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: loading %s: %w", a.ID, filepath.Base(c), err)
		}
		if state == backup.SQLiteMissing {
			h.UI.OK("%s loaded from %s", a.ID, filepath.Base(c))
		} else {
			h.UI.OK("%s: its database came back damaged, so %s is in its place (the damaged one is kept beside it, as %s)", a.ID, filepath.Base(c), filepath.Base(db)+".damaged-"+stamp)
		}
		return nil
	}
	h.UI.Warn("%s: its database is %s, and none of its copies can be used; it is left as it came back", a.ID, state)
	return nil
}

// errBadCopy is a copy that did not read whole or failed its check.
var errBadCopy = errors.New("not a whole database")

// putSQLite puts one gzipped copy in the database file's place (SQLitePutScript).
func (h *Cmd) putSQLite(ctx context.Context, client *docker.Client, at compose.ResolvedVolume, db, gz, stamp string) error {
	f, err := os.Open(gz)
	if err != nil {
		return err
	}
	defer f.Close()
	env := h.EnvMap()
	owner := cmp.Or(env["PUID"], "501") + ":" + cmp.Or(env["PGID"], "20")
	cmd := procattr.Hide(exec.CommandContext(ctx, client.Bin, "run", "--rm", "-i", "-v", at.Source+":"+at.Target, backup.SQLiteImage, "sh", "-c", backup.SQLitePutScript, "sh", db, stamp, owner))
	cmd.Stdin = f
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 3 {
		return fmt.Errorf("%w (%s)", errBadCopy, lastLines(out, 1))
	}
	if err != nil {
		return fmt.Errorf("%w\n%s", err, lastLines(out, 3))
	}
	return nil
}
