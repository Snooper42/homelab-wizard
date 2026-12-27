package carecmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/kit"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
)

// UpgradeCmd checks the homelab folder against GitHub and, on --apply (or
// a yes), fast-forwards it and runs the new version's up.
func (h *Cmd) UpgradeCmd(ctx context.Context, args []string) error {
	fs := cli.NewFlags("upgrade")
	apply := cli.ApplyFlag(fs)
	back := fs.Bool("back", false, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	u := h.UI
	if *back {
		return h.upgradeBack(ctx, *apply)
	}
	c, err := upgrade.Inspect(ctx, h.Root, true)
	if u.JSON {
		if err != nil {
			return err
		}
		cli.Emit(u, "upgrade", c)
		return nil
	}
	if err != nil {
		return err
	}
	u.Title("Homelab files")
	if c.FetchError != "" {
		u.Warn("could not reach GitHub, so this compares with the last check: %s", c.FetchError)
	}
	if c.Ahead > 0 {
		u.Warn("%s has %d commit(s) of its own that are not on GitHub; a fast-forward is not possible until they are pushed or dropped", c.Branch, c.Ahead)
	}
	// A checkout moves only to a release whose build provenance checks
	// out (item 79): commits past the newest release wait for the next.
	waiting := func() {
		if c.Unreleased > 0 {
			u.Info("%d newer change(s) on %s come with the next release, once the project's release build has made it", c.Unreleased, c.Upstream)
		}
	}
	// A folder the app made has no release tag: the kit inside the app is
	// what it moves to (without this it never moved, and said so with exit 0).
	where := c.Target
	if c.Kit {
		where = "the app's own copy"
	} else if c.Target == "" {
		if c.Channel == upgrade.Stable {
			u.OK("no release on the stable channel yet (%s stays at %s); UPDATE_CHANNEL=testing takes every release of %s", c.Branch, c.Version, c.Upstream)
		} else {
			u.OK("no release of %s yet (%s stays at %s)", c.Upstream, c.Branch, c.Version)
		}
		waiting()
		return nil
	}
	if !c.Kit && c.Channel == upgrade.Stable {
		where += " (stable)"
	}
	if c.Behind == 0 && c.Unfinished {
		u.Warn("the files are at %s, but the last upgrade stopped before the apps started on them", where)
		if err := h.GoAhead(*apply, "Finish it, and start what is not running?"); err != nil {
			return err
		}
		return h.finishUpgrade(ctx)
	}
	// Without the app's files beside it there is nothing to compare with: never "up to date".
	if c.Kit && c.Behind == 0 && c.NewVersion == "" {
		return errors.New("the app's homelab files are not beside this program, so nothing was compared: update Homelab Wizard, then try again")
	}
	if c.Behind == 0 {
		u.OK("up to date with %s (%s)", where, c.Version)
		waiting()
		return nil
	}
	u.Info("%d change(s) on %s:", c.Behind, where)
	for _, ch := range c.Changes {
		u.Printf("    %s %s %s\n", u.Dim(ch.Hash), ch.Subject, u.Dim("("+cli.Ago(ch.When)+")"))
	}
	if c.Behind > len(c.Changes) {
		u.Printf("    %s\n", u.Dim(fmt.Sprintf("and %d older", c.Behind-len(c.Changes))))
	}
	if c.NewVersion != "" && c.NewVersion != c.Version {
		u.Info("version %s → %s", c.Version, c.NewVersion)
	}
	if len(c.Notes) > 0 {
		u.Info("what is new (CHANGELOG.md):")
		for _, n := range c.Notes {
			u.Printf("    • %s\n", n)
		}
	}
	if c.SettingsChanged {
		u.Info("new settings: up adds them to .env, generating any secrets")
	}
	if c.AppChanged {
		u.Info("the desktop app changed too: get the newest build afterwards (docs/Upgrading.md)")
	}
	if len(c.Dirty) > 0 && c.Kit {
		u.Warn("edited here; where the update changes one too, your copy is kept beside it as .local: %s", strings.Join(c.Dirty, ", "))
	} else if len(c.Dirty) > 0 {
		u.Warn("edited here, kept unless the update changes them too (then git stops and nothing changes): %s", strings.Join(c.Dirty, ", "))
	}
	u.Info("before it moves, the release is checked to come from the project's own release build")
	u.Info("docs/Upgrading.md says what each batch of changes asks of you")
	if err := h.GoAhead(*apply, "Get the update, and start what is not running?"); err != nil {
		return err
	}
	// Where to come back to: homelab upgrade --back.
	if _, err := upgrade.Mark(ctx, h.Root, c); err != nil {
		return fmt.Errorf("noting the version to come back to: %w", err)
	}
	if err := upgrade.Begin(h.Root); err != nil {
		return fmt.Errorf("noting that an upgrade is under way: %w", err)
	}
	if c.Kit {
		m, changes, err := kit.Update(c.KitPath, h.Root)
		if err != nil {
			return err
		}
		for _, ch := range changes {
			if strings.HasPrefix(ch.What, "kept") {
				u.Warn("%s: %s", ch.Path, ch.What)
			}
		}
		u.OK("now at %s (%d files changed)", m.Short(), len(changes))
	} else {
		if _, err := upgrade.PullTo(ctx, h.Root, c); err != nil {
			_ = upgrade.Finish(h.Root) // git moves whole or not at all
			return err
		}
		u.OK("now at %s", where)
	}
	return h.finishUpgrade(ctx)
}

// finishUpgrade starts the apps on the files an upgrade brought. Apps an
// update moved to another Compose project move first (with a backup); then
// the new version's up. Both through the launcher, so the CLI is rebuilt
// from the new sources first. What fails here is carried on by running
// homelab upgrade again.
func (h *Cmd) finishUpgrade(ctx context.Context) error {
	u := h.UI
	const again = "the files are updated; homelab upgrade carries on from here"
	mig := h.launcher(ctx, "migrate", "--apply")
	mig.Stdout, mig.Stderr = u.Out, u.Out
	if err := mig.Run(); err != nil {
		return fmt.Errorf("homelab migrate: %w (%s)", err, again)
	}
	cmd := h.launcher(ctx, "up", "--apply")
	cmd.Stdout, cmd.Stderr = u.Out, u.Out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("homelab up: %w (%s)", err, again)
	}
	h.sayChanged(ctx)
	return upgrade.Finish(h.Root)
}

// sayChanged names the running apps whose files the upgrade changed: up
// leaves a running app as it is, so a new line in its compose file waits
// until Fix makes it again (with a copy of its data first).
func (h *Cmd) sayChanged(ctx context.Context) {
	f := &fixRun{h: h, u: h.UI}
	if err := f.find(ctx); err == nil && len(f.changed) > 0 {
		h.UI.Warn("still running as they were before the update: %s. homelab fix (Fix on Home) applies it", cli.Names(f.changed))
	}
}

// upgradeBack returns the folder to where it was before the last upgrade,
// then runs that version's up.
func (h *Cmd) upgradeBack(ctx context.Context, apply bool) error {
	u := h.UI
	p, ok := upgrade.LoadPoint(h.Root)
	if !ok {
		return fmt.Errorf("there is no earlier version to go back to: homelab upgrade notes one each time it updates")
	}
	short := p.Commit
	if len(short) > 7 {
		short = short[:7]
	}
	u.Title("Back to the previous version")
	u.Info("go back to %s (%s), as it was before the upgrade on %s", p.Version, short, p.When.Local().Format("Mon 2 Jan 15:04"))
	u.Info("settings, data, and your own apps stay as they are")
	if err := h.GoAhead(apply, "Go back, and start what is not running?"); err != nil {
		return err
	}
	if err := upgrade.Back(ctx, h.Root, p); err != nil {
		return err
	}
	if err := upgrade.Finish(h.Root); err != nil {
		return err
	}
	u.OK("back at %s (%s)", p.Version, short)
	cmd := h.launcher(ctx, "up", "--apply")
	cmd.Stdout, cmd.Stderr = u.Out, u.Out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("homelab up: %w", err)
	}
	return nil
}

// launcher runs another homelab command: the repository's launcher, which
// rebuilds the CLI when its sources changed, or this binary when Go is not
// installed (the copy that ships with the desktop app).
func (h *Cmd) launcher(ctx context.Context, args ...string) *exec.Cmd {
	if !h.UI.Color {
		args = append(args, "--no-color")
	}
	script := filepath.Join(h.Root, "homelab")
	if runtime.GOOS == "windows" {
		script += ".cmd"
	}
	_, goErr := exec.LookPath("go")
	if _, err := os.Stat(script); err == nil && goErr == nil {
		cmd := procattr.Hide(exec.CommandContext(ctx, script, args...))
		cmd.Dir = h.Root
		return cmd
	}
	self, _ := cli.Program()
	cmd := procattr.Hide(exec.CommandContext(ctx, self, append([]string{"--root", h.Root}, args...)...))
	cmd.Dir = h.Root
	return cmd
}
