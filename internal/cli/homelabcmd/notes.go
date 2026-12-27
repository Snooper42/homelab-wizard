package homelabcmd

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/explain"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/releases"
)

// notesWait is how long update waits for release notes before going on
// without them.
var notesWait = 10 * time.Second

// previews are the release notes of the running apps among ids that say
// where theirs are published, in ids' order. GitHub not answering leaves
// an app out.
func (h *Homelab) previews(ctx context.Context, ids []string) []releases.Preview {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil
	}
	report := detect.Analyze(h.Catalog, containers)
	ctx, cancel := context.WithTimeout(ctx, notesWait)
	defer cancel()
	out := make([]releases.Preview, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		a, ok := h.Catalog.Get(id)
		if !ok {
			continue
		}
		ctr, running := cli.RunningContainer(report, id)
		if !running {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if p, err := releases.For(ctx, releases.CachePath(h.Root), id, a.Meta.Releases, ctr.Image, ctr.Labels); err == nil && p.Repo != "" {
				out[i] = p
			}
		}()
	}
	wg.Wait()
	var found []releases.Preview
	for _, p := range out {
		if p.App != "" {
			found = append(found, p)
		}
	}
	return found
}

// WhatsNew prints one line per app on what its update brings.
func (h *Homelab) WhatsNew(ctx context.Context, ids []string) {
	ps := h.previews(ctx, ids)
	if len(ps) == 0 {
		return
	}
	h.UI.Printf("What's new:\n")
	for _, p := range ps {
		name := p.App
		if a, ok := h.Catalog.Get(p.App); ok {
			name = a.Name()
		}
		h.UI.Printf("  %s: %s\n", name, p.Summary())
	}
}

// releaseNotes prints what updating one app brings: each newer release
// with the start of its notes (homelab updates notes <app>).
func (h *Homelab) releaseNotes(ctx context.Context, id string) error {
	a, ok := h.Catalog.Get(id)
	if !ok || a.Native() != nil {
		return fmt.Errorf("unknown container app %q", id)
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	ctr, running := cli.RunningContainer(detect.Analyze(h.Catalog, containers), a.ID)
	if !running {
		return fmt.Errorf("%s is not running", a.ID)
	}
	p, err := releases.For(ctx, releases.CachePath(h.Root), a.ID, a.Meta.Releases, ctr.Image, ctr.Labels)
	u := h.UI
	if u.JSON {
		if err != nil {
			return err
		}
		cli.Emit(u, "release-notes", p)
		return nil
	}
	if p.Repo == "" {
		u.Printf("%s's image does not say where its releases are published.\n", a.Name())
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s's releases (%s): %w", a.Name(), p.Page, err)
	}
	u.Printf("%s: %s\n", a.Name(), p.Summary())
	for _, r := range p.Releases {
		title := r.Tag
		if r.Name != "" {
			title += " — " + r.Name
		}
		if !r.When.IsZero() {
			title += " (" + r.When.Format("2 Jan 2006") + ")"
		}
		u.Printf("\n%s\n", u.Bold(title))
		if r.Notes != "" {
			u.Printf("  %s\n", strings.ReplaceAll(r.Notes, "\n", "\n  "))
		}
		u.Printf("  %s\n", r.URL)
	}
	if len(p.Releases) > 0 {
		u.Printf("\nAll releases: %s\n", p.Page)
	}
	return nil
}

// explainLogs asks the Ollama on this machine what a's log says.
func (h *Homelab) explainLogs(ctx context.Context, client *docker.Client, a *catalog.App, logArgs []string) error {
	model, err := explain.Model(ctx, h.EnvMap()["OLLAMA_MODEL"])
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, client.Bin, append(h.Project(a.File).ComposeArgs(a.Profiles), logArgs...)...)
	out, err := procattr.Hide(cmd).CombinedOutput()
	if err != nil {
		return fmt.Errorf("reading %s's log: %w", a.ID, err)
	}
	if there := explain.Elsewhere(ctx); there != "" {
		// Allowed by HOMELAB_OLLAMA_ELSEWHERE=yes, else Model refused it.
		h.UI.Info("asking %s on %s what %s's log says (it goes there, with passwords hidden: %s=yes)", model, there, a.Name(), explain.ElsewhereSetting)
	} else {
		h.UI.Info("asking %s on this machine what %s's log says (it stays here)", model, a.Name())
	}
	// Without .env's values, as the app and a phone send it: a log can print
	// a password that no pattern finds (docs/SRE-Audit-2026-11.md, H4).
	answer, err := explain.Explain(ctx, model, a.Name(), h.ServeCmd().PhoneLog(string(out)))
	if err != nil {
		return err
	}
	h.UI.Printf("\n%s\n", answer)
	return nil
}
