package carecmd

import (
	"context"
	"errors"
	"fmt"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
	"regexp"
	"runtime"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/awake"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/battery"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/explain"
	"github.com/Snooper42/homelab-wizard/internal/setup"
)

// SetupChecklist shows the first-time bring-up as a checklist with live
// checks (internal/setup). The desktop app's Setup screen shows the same.
func (h *Cmd) SetupChecklist(ctx context.Context, args []string) error {
	if _, err := cli.ParseFlags(cli.NewFlags("setup"), args); err != nil {
		return err
	}
	steps := setup.Steps(ctx, h.setupInputs(ctx))
	u := h.UI
	if u.JSON {
		cli.Emit(u, "setup", steps)
		return nil
	}
	u.Title("First-time setup")
	done, counted, later := 0, 0, 0
	for i, s := range steps {
		// A step that can wait, or an optional one (stage 3), counts once it is done.
		switch {
		case s.Skipped:
		case (!s.Later && s.Stage < setup.StageMore) || s.State == "done":
			counted++
		default:
			later++
		}
		if s.Skipped { // optional, and marked not needed on the app's Setup screen
			u.Printf("  %s %2d. %s %s\n", u.Dim("–"), i+1, s.Title, u.Dim("(not needed)"))
			continue
		}
		mark := u.Yellow("•")
		switch s.State {
		case "done":
			mark, done = u.Green("✓"), done+1
			u.Printf("  %s %2d. %s\n", mark, i+1, s.Title)
			continue
		case "waiting":
			mark = u.Dim("·")
		}
		state := s.State
		switch {
		case s.Later:
			state += ", can wait a week"
		case s.Stage == setup.StageMore:
			state += ", optional"
		}
		u.Printf("  %s %2d. %s %s\n", mark, i+1, s.Title, u.Dim("("+state+")"))
		if s.Detail != "" {
			u.Printf("        %s\n", u.Dim(s.Detail))
		}
		if s.State == "waiting" {
			continue
		}
		if len(s.Settings) > 0 {
			u.Printf("        %s %s\n", u.Dim("settings:"), strings.Join(s.Settings, ", "))
		}
		for _, r := range s.Run {
			u.Printf("        %s homelab %s\n", u.Dim("run:"), strings.Join(r, " "))
		}
		for _, c := range s.Choices {
			for _, r := range c.Run {
				u.Printf("        %s homelab %s\n", u.Dim(strings.ToLower(c.Label[:1])+c.Label[1:]+":"), strings.Join(quoteArgs(r), " "))
			}
		}
		if s.Open != "" {
			u.Printf("        %s %s\n", u.Dim("open:"), u.Cyan(s.Open))
		}
		if s.Manual {
			u.Printf("        %s\n", u.Dim("mark it done on the app's Setup screen"))
		}
	}
	summary := fmt.Sprintf("%d of %d steps done", done, counted)
	if later > 0 {
		summary += fmt.Sprintf("; %d more optional or can wait a week", later)
	}
	u.Printf("\n  %s\n", u.Dim(summary+"."))
	return nil
}

// setupInputs gathers what the checklist reads; a stopped runtime or a
// missing scheduler just leaves those steps to do.
func (h *Cmd) setupInputs(ctx context.Context) setup.Inputs {
	env := h.EnvMap()
	in := setup.Inputs{Env: env, Host: h.Host, Done: setup.LoadDone(h.Root), Skipped: setup.LoadSkipped(h.Root), Since: setup.FirstSeen(h.Root), Probe: setup.NetProbe{}, Backups: setup.DuplicatiJobs(ctx, env), Power: battery.Power,
		Ollama: func() bool { return explain.Up(ctx) }, OllamaModel: func() bool { _, err := explain.Model(ctx, ""); return !errors.Is(err, explain.ErrNoModel) }, AwakeRefused: func() bool { return awake.Refused(ctx) }}
	in.ThisMac = domain.FindsByName
	in.Brew, in.HostTailscale = host.BrewHere(), func() bool { return tailnet.HostConnected(ctx) }
	restore := backup.LoadRestoreLog(h.Backup().RestoreLogPath())
	in.Restore = &restore
	if runtime.GOOS == "darwin" {
		in.ThisMac = setup.MacFinds
	}
	if client, err := h.Docker(ctx); err == nil {
		if containers, err := client.Containers(ctx); err == nil {
			st := api.StatusOf(ctx, h.Catalog, containers, env, false)
			in.Status = &st
		}
	} else {
		in.RuntimeErr = err
	}
	if l, err := h.Jobs().Scheduler(); err == nil {
		in.Jobs = func() (int, int) {
			n := 0
			for _, j := range jobscmd.Jobs() {
				if l.Status(j.Label).Loaded {
					n++
				}
			}
			return n, len(jobscmd.Jobs())
		}
	}
	return in
}

// plainArg is an argument the shell reads as it is.
var plainArg = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`).MatchString

// quoteArgs quotes the arguments the shell would read as something else, so
// a line can be pasted.
func quoteArgs(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if !plainArg(a) {
			a = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
		out[i] = a
	}
	return out
}
