package backupcmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/secondcopy"
)

const secondCopyUsage = "usage: homelab second-copy [on <drive> <folder>... | run [--let-go] | stop | off]"

// SecondCopy is homelab second-copy: a plain copy of the library's folders
// that are too big for the nightly backup, on another drive.
func (h *Cmd) SecondCopy(ctx context.Context, args []string) error {
	fs := cli.NewFlags("second-copy")
	apply := cli.ApplyFlag(fs)
	letGo := fs.Bool("let-go", false, "")
	pos, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	env := h.EnvMap()
	home, _ := os.UserHomeDir()
	what := ""
	if len(pos) > 0 {
		what, pos = pos[0], pos[1:]
	}
	if *letGo && what != "run" || len(pos) > 0 && what != "on" {
		return errors.New(secondCopyUsage)
	}
	u := h.UI
	switch what {
	case "":
		h.secondCopyNow(secondcopy.Look(h.Root, env, home, time.Now()))
		return nil
	case "on":
		if len(pos) < 2 {
			return errors.New(secondCopyUsage)
		}
		u.Title("A second copy of your library")
		u.Info("copy %s to %s every night, in a folder named %s", strings.Join(pos[1:], ", "), pos[0], secondcopy.Folder)
		u.Info("your files are only read; one you delete or replace stays beside the copy for %d days", secondcopy.KeepDays)
		u.Info("the copy isn't encrypted: whoever has the drive can open it")
		if err := h.GoAhead(*apply, "\nTurn it on?"); err != nil {
			return err
		}
		if err := secondcopy.Set(h.Root, env, home, pos[0], pos[1:], time.Now()); err != nil {
			return err
		}
		h.Record("settings", "", h.Who(), "Second copy of "+strings.Join(pos[1:], ", ")+" turned on")
		u.OK("on: made every night from 5:00, or now with homelab second-copy run")
		return nil
	case "off":
		if err := h.GoAhead(*apply, "\nTurn it off? What was copied stays on the drive."); err != nil {
			return err
		}
		if err := secondcopy.Off(h.Root); err != nil {
			return err
		}
		h.Record("settings", "", h.Who(), "Second copy turned off")
		u.OK("off: what was copied stays on the drive")
		return nil
	case "stop":
		return secondcopy.Stop(h.Root)
	case "run":
		r, err := secondcopy.Make(ctx, h.Root, secondcopy.Library(env, home), *letGo, diskspace.FreeAt)
		var full *secondcopy.NoRoomError
		if errors.As(err, &full) {
			return fmt.Errorf("the drive is too full: it needs %s, and %s is free", cli.Size(full.Needs), cli.Size(full.Free))
		}
		if err != nil {
			return err
		}
		h.secondCopyWent(r)
		return nil
	}
	return errors.New(secondCopyUsage)
}

func (h *Cmd) secondCopyNow(v secondcopy.View) {
	u := h.UI
	if u.JSON {
		cli.Emit(u, "second-copy", v)
		return
	}
	u.Title("A second copy of your library")
	if !v.On {
		u.Info("off")
		for _, d := range v.Drives {
			name := d.Name
			if d.Internal {
				name = d.Path + " (this computer's own)"
			}
			u.Info("could go to %s: %s free", name, cli.Size(int64(min(d.Free, 1<<62)))) // #nosec G115 -- kept under 1<<62
		}
		for _, c := range v.Choices {
			u.Info("could copy %s", c.Name)
		}
		return
	}
	u.Info("%s, to %s", strings.Join(v.Folders, ", "), v.To)
	switch {
	case v.Running:
		u.Info("being made now: %s of %s", cli.Size(v.Doing.Done), cli.Size(v.Doing.Total))
	case v.Problem != "":
		u.Warn("the last run didn't finish: %s", v.Problem)
	}
	if v.Last != nil {
		u.Info("last made %s", v.Last.At.Local().Format("Mon 2 Jan 2006 15:04"))
		h.secondCopyWent(*v.Last)
	}
}

func (h *Cmd) secondCopyWent(r secondcopy.Result) {
	u := h.UI
	u.OK("%d files, %s: %d copied, %d renamed, %d set aside for %d days", r.Files, cli.Size(r.Size), r.Copied, r.Moved, r.SetBy, secondcopy.KeepDays)
	for _, s := range r.Skipped {
		u.Warn("%s is empty or missing in the library, so its copy was left as it was", s)
	}
	for _, g := range r.Held {
		u.Warn("%d files are gone from %s at once, so its copy was left as it was; if you meant it: homelab second-copy run --let-go", g.Files, g.Folder)
	}
	if r.Failed > 0 {
		u.Warn("%d couldn't be copied:", r.Failed)
		for _, f := range r.Named {
			u.Info("  %s: %s", f.Path, f.Why)
		}
	}
}
