package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/crowdsec"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/digest"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/savings"
	"github.com/Snooper42/homelab-wizard/internal/setup"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
)

// digestTopic is where the weekly summary goes: the topic the watchdog
// reports the homelab's health to, so no new subscription is needed.
const digestTopic = "tunnel-watchdog"

// digestCmd shows this week's summary; --send sends it now.
func (h *homelab) digestCmd(ctx context.Context, args []string) error {
	fs := cli.NewFlags("digest")
	send := fs.Bool("send", false, "")
	// --no-money leaves Finances out: the copy in a diagnostics report, which goes to whoever helps (quality-loop Q3).
	noMoney := fs.Bool("no-money", false, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	title, body, problems := h.weeklyWith(ctx, !*noMoney)
	if h.UI.JSON && !*send {
		cli.Emit(h.UI, "digest", map[string]any{"title": title, "body": body, "problems": problems})
		return nil
	}
	if !*send {
		h.UI.Title(title)
		h.UI.Println(body)
		h.UI.Printf("\n  %s\n", h.UI.Dim("Sent to "+digestTopic+" on Sundays by the nightly backup; --send sends it now."))
		return nil
	}
	if err := h.Ntfy().Publish(ctx, digestTopic, h.digestMessage(title, body)); err != nil {
		return err
	}
	h.UI.OK("sent to %s", digestTopic)
	return nil
}

// sendWeekly sends the weekly summary from the nightly backup: on Sundays,
// once.
func (h *homelab) sendWeekly(ctx context.Context) {
	path := filepath.Join(h.LogsDir(), "digest.json")
	var state struct {
		LastSent time.Time `json:"lastSent"`
	}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &state)
	}
	if !digest.Due(time.Now(), state.LastSent) || h.EnvMap()["NTFY_PUBLISH_TOKEN"] == "" {
		return // not Sunday, sent already, or alerts not set up yet
	}
	title, body, _ := h.weekly(ctx)
	h.UI.Info("sending the weekly summary: %s", title)
	h.Alert(ctx, digestTopic, weeklyAlert(h, title, body))
	state.LastSent = time.Now()
	h.noteSent(path, "the weekly summary", state)
}

// noteSent saves the note that a message went out, whole: one read
// half-written says not sent, and the message would go again. One that
// can't be saved is said, since the next night sends it again.
func (h *homelab) noteSent(path, what string, note any) {
	data, _ := json.Marshal(note)
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err == nil {
		err = lockedfile.Write(path, data, 0o600)
	}
	if err != nil {
		h.UI.Warn("couldn't note that %s went out (%v): it may be sent again", what, err)
	}
}

func (h *homelab) digestMessage(title, body string) notify.Message {
	m := notify.Message{Title: title, Body: body, Priority: 2, Tags: []string{"house"}}
	if title != "Homelab this week: all well" {
		m.Priority, m.Tags = 3, []string{"house", "eyes"}
	}
	return m
}

// weekly gathers what the summary reads.
func (h *homelab) weekly(ctx context.Context) (title, body string, problems int) {
	return h.weeklyWith(ctx, true)
}

// weeklyWith is the summary, with Finances' lines (a bill's payee and amount, what was spent) or without them.
func (h *homelab) weeklyWith(ctx context.Context, money bool) (title, body string, problems int) {
	env := h.EnvMap()
	home, _ := os.UserHomeDir()
	in := digest.Input{Now: time.Now(), Currency: savings.Dollars, Disks: cli.CheckDisks(diskspace.Locations(h.Root, home, env))}
	if money {
		in.Finances = h.financeLines(time.Now())
	}
	// What grew this week (DIGEST_GROWTH), from the nightly readings.
	if !strings.EqualFold(strings.TrimSpace(env[growthKey]), "false") {
		in.Grew = diskspace.Grown(diskspace.LoadGrowth(diskspace.GrowthPath(h.Root)))
	}
	if drives, err := checkDrives(ctx); err == nil {
		in.Drives = drives
	}
	installed := func(a *catalog.App) bool { return !a.Optional() }
	var waiting func(*catalog.App) string
	if client, err := h.Docker(ctx); err == nil {
		if containers, err := client.Containers(ctx); err == nil {
			st := api.StatusOf(ctx, h.Catalog, containers, env, false)
			in.Status = &st
			report := detect.Analyze(h.Catalog, containers)
			if cs, ok := runningContainer(report, crowdsec.App); ok {
				if _, proxy := runningContainer(report, crowdsec.Proxy); proxy {
					run := func(ctx context.Context, args ...string) ([]byte, error) { return client.Exec(ctx, cs.Name, args...) }
					if p, err := crowdsec.Read(ctx, run, time.Now()); err == nil {
						in.Protection = &p
					}
				}
			}
			installed = func(a *catalog.App) bool {
				s, _ := report.State(a.ID)
				return s == detect.Running || s == detect.Stopped
			}
			waiting = func(a *catalog.App) string { return core.WaitingFor(report, a) }
		}
	}
	in.Backups = backup.Read(h.Root, backup.SourcesFor(h.Catalog, installed, waiting), env, time.Now())
	if c, err := h.DuplicatiLogin(ctx); err != nil {
		in.JobsErr = err
	} else {
		in.Jobs, in.JobsErr = c.Jobs(ctx, time.Now())
	}
	if c, err := upgrade.Inspect(ctx, h.Root, false); err == nil {
		in.Behind = c.Behind
	}
	w := health.LoadState(health.StatePath(h.Root)).Summary()
	in.Watchdog = &w
	if since := setup.Started(h.Root); !since.IsZero() && time.Since(since) < setup.Grace {
		in.New = true
	}
	return digest.Summary(in)
}

// weeklyAlert is the weekly summary as an alert; the record of alerts
// keeps only its plain line, since it can carry Finances' amounts.
func weeklyAlert(h *homelab, title, body string) notify.Message {
	m := h.digestMessage(title, body)
	m.Kept = "The weekly summary"
	return m
}
