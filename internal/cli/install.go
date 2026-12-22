package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/install"
	"github.com/Snooper42/homelab-wizard/internal/ports"
	"github.com/Snooper42/homelab-wizard/internal/selector"
)

// NewProber checks whether host ports are free when planning an install.
// Tests replace it so plans do not depend on the machine running them.
var NewProber = func() ports.Prober { return ports.NewHostProber() }

// Brew is Homebrew's brew here, "" without it. Tests replace it, so none
// installs an app on the machine running them.
var Brew = host.BrewHere

// InstallApps runs the normal install flow for a few apps without prompting.
func (h *Homelab) InstallApps(ctx context.Context, client *docker.Client, containers []docker.Container, ids []string) error {
	sel, err := selector.Resolve(h.Catalog, ids, nil)
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	plan, err := install.Build(install.Inputs{
		Catalog: h.Catalog, EnvFile: h.EnvFile, EnvExample: filepath.Join(h.Root, ".env.example"),
		Containers: containers, Prober: NewProber(), Identity: domain.HostIdentity(), Home: home,
	}, sel)
	if err != nil {
		return err
	}
	if !plan.Ready() {
		h.ShowPlan("Starting "+strings.Join(ids, ", "), plan)
		return fmt.Errorf("cannot start %s", strings.Join(ids, ", "))
	}
	return install.Apply(ctx, plan, client, h.Catalog, h.EnvFile)
}

// ShowPlan shows an install plan: what starts, what is skipped and why.
func (h *Homelab) ShowPlan(title string, p *install.Plan) {
	u := h.UI
	u.Title(title)
	for _, n := range p.Selection.Notes {
		u.Info("%s", n)
	}
	env := p.Env.Map()
	if all := p.Installs(); len(all) > 0 {
		u.Printf("\n  %s\n", u.Bold(fmt.Sprintf("Start (%d)", len(all))))
		var rows [][]string
		for _, a := range all {
			why := a.Meta.Description
			if parent, ok := p.Selection.RequiredBy[a.ID]; ok {
				why = "needed by " + parent
			}
			project := "on " + host.Current().Machine
			if n := a.Native(); n != nil {
				why = n.Install
			} else {
				project = a.Project()
			}
			rows = append(rows, []string{u.Green("+"), a.ID, u.Dim(project), u.Dim(why), u.Cyan(ports.WebURL(a, p.Ports.Bindings, compose.MapLookup(env)))})
		}
		u.Table(nil, rows)
	}
	if len(p.Skips) > 0 {
		u.Printf("\n  %s\n", u.Bold(fmt.Sprintf("Skip (%d)", len(p.Skips))))
		var rows [][]string
		for _, s := range p.Skips {
			rows = append(rows, []string{u.Dim("="), s.App.ID, u.Dim(s.Reason)})
		}
		u.Table(nil, rows)
	}
	if len(p.Ports.Changes) > 0 {
		u.Printf("\n  %s\n", u.Bold("Port changes"))
		for _, c := range p.Ports.Changes {
			u.Info("%s %d → %d (%s)", c.Var, c.From, c.To, c.Reason)
		}
	}
	var created bool
	secrets := 0
	var other []envfile.Change
	for _, c := range p.EnvChanges {
		switch {
		case c.Key == ".env":
			created = true
		case c.Secret:
			secrets++
		default:
			other = append(other, c)
		}
	}
	if created || secrets > 0 || len(other) > 0 || len(p.Dirs) > 0 || len(p.Networks) > 0 || len(p.Seeds) > 0 {
		u.Printf("\n  %s\n", u.Bold("Setup"))
		if created {
			u.Info("create .env from .env.example")
		}
		if secrets > 0 {
			u.Info("generate %d secret(s) in .env (save the passwords in your password manager: each app's ⚙ on Home)", secrets)
		}
		added := 0
		for _, c := range other {
			if c.Reason == "added from .env.example" {
				added++
				continue
			}
			u.Info("%s: %s %s", c.Key, c.Reason, u.Dim(c.Value))
		}
		if added > 0 {
			u.Info("add %d new setting(s) from .env.example", added)
		}
		if len(p.Dirs) > 0 {
			u.Info("create %d data folder(s)", len(p.Dirs))
		}
		for _, sd := range p.Seeds {
			u.Info("give %s its starter files: %s", sd.App, strings.Join(sd.Files, ", "))
		}
		for _, n := range p.Networks {
			u.Info("make sure the %s network exists", n)
		}
	}
	if len(p.Warnings) > 0 {
		u.Printf("\n  %s\n", u.Bold("Warnings"))
		for _, w := range p.Warnings {
			u.Warn("%s", w)
		}
	}
	if len(p.Problems) > 0 {
		u.Printf("\n  %s\n", u.Bold("Problems"))
		for _, pr := range p.Problems {
			u.Fail("%s", pr)
		}
	}
}

// ImageRef is the image an app's compose file names now, which the container
// it runs in may not be from yet: the catalog moved it to another image
// (Calibre-Web to Calibre-Web Automated), or its version was set since. The
// container's own when the file's can't be read.
func (h *Homelab) ImageRef(a *catalog.App, ctr docker.Container) string {
	if ref, err := compose.Interpolate(a.Image, compose.MapLookup(h.EnvMap())); err == nil && ref != "" {
		return ref
	}
	return ctr.Image
}

// RunningContainer returns the running container for an app, if any.
func RunningContainer(report *detect.Report, id string) (docker.Container, bool) {
	if st, m := report.State(id); st == detect.Running && m != nil {
		return m.Container, true
	}
	return docker.Container{}, false
}

// BaselineIDs are the apps a homelab starts with: the catalog's baseline.
func (h *Homelab) BaselineIDs() []string {
	var ids []string
	for _, a := range h.Catalog.Baseline() {
		ids = append(ids, a.ID)
	}
	return ids
}
