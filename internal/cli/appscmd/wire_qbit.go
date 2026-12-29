package appscmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/mediacmd"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/qbitconf"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// qbitPassword gives a qBittorrent made before the homelab made its login
// the one in Settings (wiring.FixQbitPassword): it stops qBittorrent, which
// writes its settings back as it stops, puts QBITTORRENT_USER and
// QBITTORRENT_PASSWORD's hash in its settings file, and starts it again.
// The password itself is written nowhere new.
func (h *Cmd) qbitPassword(ctx context.Context) error {
	env := h.EnvMap()
	password := env["QBITTORRENT_PASSWORD"]
	if password == "" {
		return errors.New("there's no QBITTORRENT_PASSWORD in Settings to give qBittorrent")
	}
	user := env["QBITTORRENT_USER"]
	if user == "" {
		user = "admin"
	}
	apps := wiring.AppsFrom(h.Catalog, func(id string) bool { return id == "qbittorrent" }, env, mediacmd.HomeDir())
	dir := apps["qbittorrent"].ConfigDir
	if dir == "" {
		return errors.New("can't find qBittorrent's settings folder")
	}
	path := filepath.Join(dir, qbitconf.Path)
	if _, err := lockedfile.ReadIn(dir, qbitconf.Path); err != nil {
		return fmt.Errorf("qBittorrent has no settings file yet (%w): start it once, then connect again", err)
	}
	if err := h.Lifecycle("stop")(ctx, []string{"qbittorrent"}); err != nil {
		return err
	}
	// Stopped by this, not by you: if this ends first, the awake job starts it.
	_ = stopped.Update(stopped.Path(h.Root), func(r stopped.Record) bool {
		r["qbittorrent"] = stopped.Job(time.Now())
		return true
	})
	// Read after it stopped: it saved its settings as it went.
	err := func() error {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		conf, err := lockedfile.ReadIn(dir, qbitconf.Path)
		if err != nil {
			return err
		}
		next, err := qbitconf.SetLogin(conf, user, password)
		if err != nil {
			return err
		}
		return lockedfile.WriteIn(dir, qbitconf.Path, next, info.Mode().Perm()) // whole: a full disk leaves the one it had
	}()
	// Started again either way: a failed write leaves it as it was.
	if serr := h.Lifecycle("start")(context.WithoutCancel(ctx), []string{"qbittorrent"}); err == nil {
		err = serr
	}
	if err != nil {
		return err
	}
	// Tried, not taken for granted: qBittorrent 5.3 read its login elsewhere,
	// and this said it signed in while nothing had changed.
	refused, err := (&wiring.Wirer{Apps: apps, Env: env, Wait: WireWait}).QbitRefuses(ctx)
	switch {
	case refused:
		return errors.New("qBittorrent still refuses the password in Settings")
	case err != nil:
		h.UI.Warn("qBittorrent has the password in Settings, but hasn't answered yet")
	default:
		h.UI.OK("qBittorrent signs in with the password in Settings")
	}
	return nil
}
