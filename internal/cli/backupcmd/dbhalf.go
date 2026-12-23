package backupcmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// dbHalf is a database upgrade under way, noted from before its volume is
// touched until it is done or undone. Without it, one the machine stopped in
// the middle of (the power, a restart) left the volume empty or half loaded,
// and the next Start opened the app on that as if it were new.
type dbHalf struct {
	App     string   `json:"app"`
	From    int      `json:"from"`
	To      int      `json:"to"`
	Archive string   `json:"archive,omitempty"` // the volume as it was; "" where the old version's folder stayed
	Others  []string `json:"others,omitempty"`  // the apps stopped for it
}

func dbHalfPath(root string) string {
	return filepath.Join(root, "data", "db-upgrade-unfinished.json")
}

// HalfDBUpgrade is the database whose upgrade has yet to be done or undone,
// "" for none. One still running is one too: JobRunning tells them apart.
func HalfDBUpgrade(root string) string {
	n, there, err := readDBHalf(root)
	if there && err != nil {
		return "a database"
	}
	return n.App
}

func readDBHalf(root string) (n dbHalf, there bool, err error) {
	data, err := os.ReadFile(dbHalfPath(root))
	if errors.Is(err, os.ErrNotExist) {
		return n, false, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &n)
	}
	return n, true, err
}

func (n dbHalf) save(root string) error {
	path := dbHalfPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(n)
	if err != nil {
		return err
	}
	return lockedfile.Write(path, data, 0o600)
}

func forgetDBHalf(root string) error {
	if err := os.Remove(dbHalfPath(root)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// UndoHalfDBUpgrade puts back the database as it was before an upgrade that
// ended halfway, and starts its apps again. By itself (asked false) it leaves
// one an app runs on, since what was written there since would go; asked for,
// it stops the app and archives what is there first.
func (h *Cmd) UndoHalfDBUpgrade(ctx context.Context, asked bool) error {
	n, there, err := readDBHalf(h.Root)
	if !there {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s doesn't read (%w): docs/Disaster Recovery.md", h.Rel(dbHalfPath(h.Root)), err)
	}
	a, ok := h.Catalog.Get(n.App)
	if !ok || a.Meta.Version == "" {
		return fmt.Errorf("%s names no database of the catalog", h.Rel(dbHalfPath(h.Root)))
	}
	vol, _ := pgVolume(a)
	volume := a.Project() + "_" + vol
	if n.Archive != "" {
		if _, err := os.Stat(n.Archive); err != nil {
			return fmt.Errorf("the copy of %s from before its upgrade isn't there: %w. Its dump is in %s (docs/Disaster Recovery.md); then delete %s", a.ID, err, h.Rel(h.StagingDir("databases", a.ID)), h.Rel(dbHalfPath(h.Root)))
		}
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	report := detect.Analyze(h.Catalog, containers)
	var running, others []*catalog.App
	for _, o := range h.Catalog.Apps {
		if o.File != a.File || o.ID == a.ID {
			continue
		}
		st, _ := report.State(o.ID)
		if st == detect.Running {
			running = append(running, o)
		}
		for _, id := range n.Others {
			if id == o.ID && st != detect.NotInstalled {
				others = append(others, o)
			}
		}
	}
	p, profiles := h.Project(a.File), a.Profiles
	for _, o := range append(append([]*catalog.App{}, running...), others...) {
		profiles = append(profiles, o.Profiles...)
	}
	if len(running) > 0 {
		if !asked {
			return fmt.Errorf("%s runs on a database whose upgrade to PostgreSQL %d stopped halfway: homelab db upgrade %s puts it back as it was", strings.Join(IDs(running), ", "), n.To, a.ID)
		}
		if err := h.setDBAside(ctx, client, p, profiles, a, IDs(running), volume); err != nil {
			return err
		}
	}
	if err := h.pgBack(ctx, client, a, a.Meta.Version, n.From, volume, n.Archive); err != nil {
		return err
	}
	if err := forgetDBHalf(h.Root); err != nil {
		return err
	}
	h.UI.OK("%s is back on PostgreSQL %d as it was: its upgrade to %d had stopped halfway", a.ID, n.From, n.To)
	if len(others) > 0 {
		if err := client.Compose(ctx, p, profiles, append([]string{"up", "--detach"}, IDs(others)...)...); err != nil {
			return fmt.Errorf("starting %s again: %w", strings.Join(IDs(others), ", "), err)
		}
	}
	return nil
}

// setDBAside stops a database and the apps on it, and archives what it holds
// now, before its copy from before the upgrade takes its place.
func (h *Cmd) setDBAside(ctx context.Context, client *docker.Client, p docker.Project, profiles []string, a *catalog.App, apps []string, volume string) error {
	if err := client.Compose(ctx, p, profiles, append([]string{"stop"}, append(apps, a.ID)...)...); err != nil {
		return fmt.Errorf("stopping them first (nothing was changed): %w", err)
	}
	aside, _, err := backup.VolumeArchive(ctx, client, volume, h.StagingDir("volumes", a.ID+"-half-upgraded"), a.ID, time.Now())
	if err != nil {
		return fmt.Errorf("%w (nothing was changed)", err)
	}
	h.UI.OK("what %s holds now is kept in %s", a.ID, h.Rel(aside))
	return nil
}

// undoOnly undoes an upgrade left halfway, and begins no other: that is asked
// for again.
func (h *Cmd) undoOnly(ctx context.Context, apply bool) error {
	n, _, err := readDBHalf(h.Root)
	if err == nil {
		h.UI.Title("An upgrade that stopped halfway")
		h.UI.Info("%s goes back to PostgreSQL %s as it was before", n.App, strconv.Itoa(n.From))
		h.UI.Info("%s", h.UI.Dim("what an app wrote since is archived in recovery-staging first"))
		if err := h.GoAhead(apply, "\nPut it back?"); err != nil {
			return err
		}
	}
	if err := h.UndoHalfDBUpgrade(ctx, true); err != nil {
		return err
	}
	h.UI.Info("run it again to upgrade")
	return nil
}
