package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/appicon"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/explain"
	"github.com/Snooper42/homelab-wizard/internal/logwatch"
	"github.com/Snooper42/homelab-wizard/internal/settings"
)

// Logs is the end of an app's log: its last lines (200 when lines is 0), a line said again and again once (logwatch.Tidy).
func (a *App) Logs(id string, lines int) (string, error) {
	if err := a.container(id); err != nil {
		return "", err
	}
	if lines <= 0 || lines > 5000 {
		lines = 200
	}
	ctx, cancel := a.timed()
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, "logs", id, "--tail", strconv.Itoa(lines)).CombinedOutput()
	if err != nil {
		if tail := strings.TrimSpace(string(out)); tail != "" {
			return "", fmt.Errorf("%w\n%s", err, tail)
		}
		return "", err
	}
	return logwatch.Tidy(string(out)), nil
}

// LogProblems is what went wrong in an app's log over the last day (homelab problems --json), and the text to copy for
// help. It only reads.
func (a *App) LogProblems(id string) (api.LogReport, error) {
	if err := a.container(id); err != nil {
		return api.LogReport{}, err
	}
	ctx, cancel := a.timed()
	defer cancel()
	out, err := core.CLIContext(ctx, a.root, "--json", "problems", id).Output()
	if err != nil {
		return api.LogReport{}, fmt.Errorf("what went wrong in its log: %w", err)
	}
	return core.LogReport(strings.Split(string(out), "\n"))
}

// Explainer is the Ollama model on this machine that can explain a log,
// "" when there is none (the Logs panel then has no Explain).
func (a *App) Explainer() string {
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	model, _ := explain.Model(ctx, core.Env(a.root)["OLLAMA_MODEL"])
	return model
}

// AppIcon is an app's own icon for its page, as a data: URL ("" when it
// has none): asked of the app's page on this machine (its address in the
// last Status, never one from the window) at most once a week, and kept in
// data/icons.
func (a *App) AppIcon(id string) string {
	if a.root == "" {
		return ""
	}
	page := ""
	a.shownMu.Lock()
	for _, s := range a.shown {
		if s.ID == id && s.State == "running" {
			page = s.URL
		}
	}
	a.shownMu.Unlock()
	ctx, cancel := a.timed()
	defer cancel()
	return appicon.Get(ctx, a.root, id, page)
}

// ExplainLogs asks the Ollama on this machine what an app's last lines of
// log say, in plain words; the log stays on this machine.
func (a *App) ExplainLogs(id string) (string, error) {
	log, err := a.Logs(id, 200)
	if err != nil {
		return "", err
	}
	model, err := explain.Model(a.ctx, core.Env(a.root)["OLLAMA_MODEL"])
	if err != nil {
		return "", err
	}
	name := id
	if c, err := a.catalog(); err == nil {
		if app, ok := c.Get(id); ok {
			name = app.Name()
		}
	}
	return explain.Explain(a.ctx, model, name, a.forModel(log))
}

// forModel is an app's log as the model may see it: every secret in .env
// taken out (OLLAMA_HOST may put the model on another computer), then
// anything shaped like a password or token.
func (a *App) forModel(log string) string {
	return explain.Redact(settings.Hide(log, settings.SecretValues(a.root, core.Env(a.root))))
}
