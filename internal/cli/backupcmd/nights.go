package backupcmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/duplicati"
	"github.com/Snooper42/homelab-wizard/internal/kopia"
)

// Restore lists the nights each backup can go back to (homelab restore): every Duplicati job's, and Kopia's snapshots
// of the apps' folder. It only looks.
func (h *Cmd) Restore(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "check" {
		return h.checkNight(ctx, args[1:])
	}
	if len(args) > 0 && args[0] == "app" {
		return h.restoreApp(ctx, args[1:])
	}
	pos, err := cli.ParseFlags(cli.NewFlags("restore"), args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return errors.New("usage: homelab restore, or homelab restore check|app <app> --night 2026-12-30")
	}
	env := h.EnvMap()
	var rows [][]string
	var failed []error
	add := func(name string, nights []time.Time, err error) {
		switch {
		case err != nil:
			failed = append(failed, err)
			rows = append(rows, []string{name, "Could not be read"})
		case len(nights) == 0:
			// Its destination may still hold an older computer's nights: only what this one knows.
			rows = append(rows, []string{name, "No backup finished on this computer yet"})
		default:
			for i, n := range nights {
				if i > 0 {
					name = ""
				}
				rows = append(rows, []string{name, nightWords(n)})
			}
		}
	}
	if env["DUPLICATI_PASSWORD"] != "" {
		// Stopped, or not signed in to: a row of its own, as Kopia's nights are wanted most then.
		var jobs []duplicati.Job
		c, err := h.DuplicatiLogin(ctx)
		if err == nil {
			jobs, err = c.Jobs(ctx, time.Now())
		}
		if err != nil {
			add("Duplicati", nil, fmt.Errorf("Duplicati: %w", err))
		}
		for _, j := range jobs {
			// One with no finished backup has no folder there yet: Duplicati answers with an error, and keeps it as the
			// job's own last failure (seen on 2.4.1.1).
			if j.LastFinished.IsZero() {
				add(j.Name, nil, nil)
				continue
			}
			nights, err := c.Nights(ctx, j.Name)
			if err != nil {
				err = fmt.Errorf("%s: %w", j.Name, err)
			}
			add(j.Name, nights, err)
		}
	}
	if _, err := os.Stat(appdata.Path(h.Root, "kopia", "config", "repository.config")); err == nil {
		snaps, err := h.kopia().Snapshots(ctx, "/source/appdata")
		var nights []time.Time
		for _, s := range snaps {
			nights = append(nights, s.StartTime)
		}
		add("Kopia", nights, err)
	}
	if len(rows) == 0 {
		h.UI.Info("No off-site backup is set up yet (Setup › Backups)")
		return nil
	}
	h.UI.Table([]string{"Backup", "Nights, newest first"}, rows)
	if no := h.cantGoBack(ctx); len(no) > 0 {
		h.UI.Table([]string{"Can't go back by itself yet", "Why"}, no)
	}
	return errors.Join(failed...)
}

func nightWords(t time.Time) string { return t.Local().Format("Mon, Jan 2 2006, 3:04 PM") }

// kopia is this machine's Kopia (KOPIA_PORT, KOPIA_SERVER_PASSWORD).
func (h *Cmd) kopia() *kopia.Client {
	env := h.EnvMap()
	port := env["KOPIA_PORT"]
	if port == "" {
		port = "51515"
	}
	return kopia.New("http://127.0.0.1:"+port, env["KOPIA_SERVER_PASSWORD"])
}
