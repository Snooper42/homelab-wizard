package carecmd

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/explain"
	"github.com/Snooper42/homelab-wizard/internal/logwatch"
	"github.com/Snooper42/homelab-wizard/internal/setup"
)

// helpLines is how much of a log's end goes with a call for help; readLines how much is read for its problems.
const (
	helpLines = 250
	readLines = 5000
)

// Problems says what goes wrong in an app's log over the last day (homelab problems <app>), or, without one, what the
// watchdog's last look through every log and at the saved keys found. --copy prints the text to hand to someone who
// helps.
func (h *Cmd) Problems(ctx context.Context, args []string) error {
	fs := cli.NewFlags("problems")
	forHelp := fs.Bool("copy", false, "")
	tokens, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	u := h.UI
	switch len(tokens) {
	case 0:
		h.lastLook()
		return nil
	case 1:
	default:
		return fmt.Errorf("usage: homelab problems [app] [--copy]")
	}
	a, ok := h.Catalog.Get(tokens[0])
	if !ok {
		return fmt.Errorf("unknown app %q", tokens[0])
	}
	report, err := h.logReport(ctx, a)
	if err != nil {
		return err
	}
	switch {
	case u.JSON:
		cli.Emit(u, "problems", report)
	case *forHelp:
		u.Printf("%s", report.Help)
	case len(report.Problems) == 0:
		u.OK("%s: nothing wrong in the last day's log", a.Name())
	default:
		u.Title(a.Name())
		for _, p := range report.Problems {
			u.Warn("%s", problemLine(p))
		}
	}
	return nil
}

// lastLook prints what the watchdog's last look found.
func (h *Cmd) lastLook() {
	found, u := logwatch.Load(h.Root), h.UI
	if found.At.IsZero() {
		u.Info("the watchdog hasn't looked through the logs yet")
		return
	}
	u.Title("Problems that keep coming back, " + found.At.Local().Format("Mon 3:04 PM"))
	if len(found.Apps)+len(found.Keys) == 0 {
		u.OK("none")
	}
	for _, a := range h.Catalog.Apps {
		for _, p := range found.Apps[a.ID] {
			u.Warn("%s: %s", a.Name(), problemLine(p))
		}
	}
	for _, k := range setup.SavedKeys {
		if why := found.Keys[k.Key]; why != "" {
			u.Warn("%s in .env no longer works: %s", k.Key, why)
		}
	}
}

func problemLine(p logwatch.Problem) string {
	line := p.Text
	if p.Title != "" {
		line = p.Title + ": " + p.Text
	}
	if p.Count > 1 {
		line += fmt.Sprintf(" (%d times", p.Count)
		if !p.Last.IsZero() {
			line += ", last " + p.Last.Local().Format("Mon 3:04 PM")
		}
		line += ")"
	}
	return line
}

// logReport reads an app's log of the last day.
func (h *Cmd) logReport(ctx context.Context, a *catalog.App) (api.LogReport, error) {
	report := api.LogReport{App: a.ID, Name: a.Name(), Problems: []logwatch.Problem{}}
	if a.Native() != nil {
		return report, fmt.Errorf("%s runs as its own program, not in a container; see its own logs", a.Name())
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return report, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return report, err
	}
	_, m := detect.Analyze(h.Catalog, containers).State(a.ID)
	if m == nil || m.Container.Name == "" {
		return report, fmt.Errorf("%s has no container, so no log", a.Name())
	}
	log, err := jobscmd.ContainerLog(ctx, client, m.Container.Name, readLines)
	if err != nil {
		return report, fmt.Errorf("reading %s's log: %w", a.Name(), err)
	}
	log = h.withoutSecrets(log)
	now := time.Now()
	report.Problems = logwatch.Load(h.Root).Still(a.ID, logwatch.Read(log))
	for i := range report.Problems {
		p := &report.Problems[i]
		p.Repeating = p.Repeats(now)
		// The proxy's token is the certificate's: a new one goes in with the renewal, so one button does both.
		if a.ID == cli.NpmID && p.Known == "cloudflare-token" {
			p.Fix = nil
			if !slices.ContainsFunc(report.Problems, func(p logwatch.Problem) bool { return p.Known == "certificate-renewal" }) {
				p.Fix = &logwatch.Fix{Label: "Renew", Go: "renew"}
			}
		}
	}

	var b strings.Builder
	c := m.Container
	state := c.State
	if c.Health != "" {
		state += ", " + c.Health
	}
	if c.Restarts > 0 {
		state += fmt.Sprintf(", restarted %d times by Docker", c.Restarts)
	}
	fmt.Fprintf(&b, "%s: %s\nImage: %s\nHomelab Wizard %s, %s\n", a.Name(), state, c.Image, cli.Version, now.Format("2006-01-02 15:04 MST"))
	if len(report.Problems) > 0 {
		b.WriteString("\nWrong in the last day:\n")
		for _, p := range report.Problems {
			b.WriteString("- " + problemLine(p) + "\n")
		}
	}
	lines := strings.Split(strings.TrimRight(logwatch.Tidy(log), "\n"), "\n")
	lines = lines[max(0, len(lines)-helpLines):]
	fmt.Fprintf(&b, "\nLast %d lines of its log:\n%s\n", len(lines), strings.Join(lines, "\n"))
	report.Help = h.anyones(b.String())
	return report, nil
}

func (h *Cmd) withoutSecrets(text string) string {
	return explain.Redact(cli.Redact(text, h.SecretValues()))
}

var (
	tailnetName = regexp.MustCompile(`(?i)\b(?:[a-z0-9-]+\.)+ts\.net\b`)
	tailnetIP   = regexp.MustCompile(`\b100\.(?:6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.\d{1,3}\.\d{1,3}\b`)
)

// anyones takes out what says whose homelab it is: the account, email addresses, the domain and the tailnet, so that it
// can be posted anywhere.
func (h *Cmd) anyones(text string) string {
	text = Personal(text)
	if dom := h.EnvMap()["HOMELAB_DOMAIN"]; dom != "" {
		text = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(dom)).ReplaceAllString(text, "example.com")
	}
	text = tailnetName.ReplaceAllString(text, "tailnet.ts.net")
	return tailnetIP.ReplaceAllString(text, "[tailnet address]")
}
