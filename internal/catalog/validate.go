package catalog

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// Issue is a catalog validation finding.
type Issue struct {
	Error   bool
	Message string
}

func (i Issue) String() string {
	if i.Error {
		return "error: " + i.Message
	}
	return "warning: " + i.Message
}

// Validate checks metadata consistency. declared is the set of variables in
// .env.example (nil skips the checks that need it).
func (c *Catalog) Validate(declared map[string]bool) []Issue {
	issues := append([]Issue(nil), c.loadIssues...)
	errf := func(format string, args ...any) { issues = append(issues, Issue{true, fmt.Sprintf(format, args...)}) }
	warnf := func(format string, args ...any) { issues = append(issues, Issue{false, fmt.Sprintf(format, args...)}) }

	// No app's data goes unbacked without anyone saying so (quality-loop D2): every named volume is a database's
	// (its service is marked dump), archived by the nightly backup, or marked as rebuilding itself.
	covered := map[string]bool{}
	for _, a := range c.Apps {
		for _, v := range a.Meta.Archive {
			covered[v] = true
		}
		for _, v := range a.Meta.Rebuilds {
			covered[v] = true
		}
		// A dump covers the volume its database lives in: PostgreSQL's data volume, or the one a SQLite file is in.
		if d := a.Meta.Dump; d != "" {
			for _, v := range a.Volumes {
				file := strings.TrimPrefix(d, "sqlite:")
				if namedVolume(v) && (d == "postgres" || strings.HasPrefix(file, strings.TrimSuffix(v.Target, "/")+"/")) {
					covered[v.Source] = true
				}
			}
		}
	}
	unbacked := map[string]string{}
	for _, a := range c.Apps {
		for _, v := range a.Volumes {
			if namedVolume(v) && !covered[v.Source] && unbacked[v.Source] == "" {
				unbacked[v.Source] = a.ID
			}
		}
	}
	for _, vol := range slices.Sorted(maps.Keys(unbacked)) {
		errf("%s: named volume %q is in no backup: mark its service dump, list it under archive, or under rebuilds if the app makes it again by itself", unbacked[vol], vol)
	}

	for _, a := range c.Apps {
		if a.Public() && a.Admin() {
			errf("%s is an admin app and must not be public: its pages would face the internet (docs/Security.md: put Cloudflare Access in front first)", a.ID)
		}
		if a.Public() && a.Local() {
			errf("%s is kept to this computer (local) and cannot be public", a.ID)
		}
	}

	shared := c.SharedNetwork()
	if shared == "" {
		errf("compose.yaml: the default network must be external with a name (the shared network every stack joins)")
	}
	projects := map[string]string{}
	for _, f := range c.Files {
		switch prev, dup := projects[f.Name]; {
		case f.Name == "":
			errf("%s: set a top-level name: (the Compose project name)", rel(f.Path))
		case dup:
			errf("%s and %s use the same project name %q", prev, rel(f.Path), f.Name)
		}
		projects[f.Name] = rel(f.Path)
	}

	cats := map[string]bool{}
	for _, cat := range c.Categories {
		cats[cat.ID] = true
	}
	subdomains := map[string]string{}
	aliases := map[string]string{}
	defaults := map[string]string{}
	for _, a := range c.Apps {
		if a.Meta.Name == "" {
			errf("%s: missing x-homelab metadata", a.ID)
		}
		if !cats[a.Category()] {
			errf("%s: category %q is not declared in x-homelab-categories", a.ID, a.Category())
		}
		for _, dep := range a.DependsOn {
			if d, ok := c.byID[dep]; !ok || d.File != a.File {
				errf("%s: depends on %q, which is not a service in project %s", a.ID, dep, a.Project())
			}
		}
		for _, other := range a.Meta.Conflicts {
			if _, ok := c.byID[other]; !ok {
				errf("%s: conflicts with unknown service %q", a.ID, other)
			}
		}
		for other, why := range a.Meta.GoesWith {
			if _, ok := c.byID[other]; !ok || other == a.ID {
				errf("%s: goes_with names %q, not another app", a.ID, other)
			}
			if strings.TrimSpace(why) == "" {
				errf("%s: goes_with %s says nothing on what it brings", a.ID, other)
			}
		}
		for other, why := range a.Meta.SameJob {
			if _, ok := c.byID[other]; !ok || other == a.ID {
				errf("%s: same_job names %q, not another app", a.ID, other)
			}
			if strings.TrimSpace(why) == "" {
				errf("%s: same_job %s says nothing on why", a.ID, other)
			}
		}
		for _, alias := range a.Meta.Aliases {
			l := strings.ToLower(alias)
			if _, ok := c.byID[l]; ok {
				errf("%s: alias %q shadows a real service", a.ID, alias)
			}
			if prev, ok := aliases[l]; ok {
				errf("alias %q is used by both %s and %s", alias, prev, a.ID)
			}
			aliases[l] = a.ID
		}
		for _, v := range a.Meta.Requires {
			if declared != nil && !declared[v] {
				errf("%s: requires %s, which is not in .env.example", a.ID, v)
			}
		}
		for _, list := range []struct {
			name string
			keys []string
		}{{"login", a.Meta.Login}, {"keys", a.Meta.Keys}, {"recovery", a.Meta.Recovery}} {
			for _, v := range list.keys {
				if declared != nil && !declared[v] {
					errf("%s: %s %s is not in .env.example", a.ID, list.name, v)
				}
			}
		}
		if f := a.Meta.KeyFile; f != "" && (filepath.IsAbs(f) || strings.HasPrefix(f, "/") || slices.Contains(strings.Split(filepath.ToSlash(f), "/"), "..")) {
			errf("%s: keyfile %q must be a file in its own /config", a.ID, f)
		}
		if d := a.Meta.Dump; d != "" && d != "postgres" && !(strings.HasPrefix(d, "sqlite:/") && len(d) > len("sqlite:/")) {
			errf("%s: dump %q is not supported (use postgres, or sqlite:/path/in/container.db)", a.ID, d)
		}
		if v := a.Meta.Version; v != "" {
			switch {
			case a.Meta.Dump != "postgres":
				errf("%s: version %s is for PostgreSQL databases (dump: postgres)", a.ID, v)
			case !strings.Contains(a.Image, "${"+v+":-"):
				errf("%s: version %s is not in its image (postgres:${%s:-<major>})", a.ID, v, v)
			case declared != nil && !declared[v]:
				errf("%s: version %s is not in .env.example", a.ID, v)
			}
		}
		if r := a.Meta.Releases; r != "" && !githubProject.MatchString(r) {
			errf("%s: releases %q is not a GitHub project (owner/name)", a.ID, r)
		}
		for _, vol := range a.Meta.Rebuilds {
			if !slices.ContainsFunc(a.Volumes, func(v compose.Volume) bool { return v.Source == vol }) {
				errf("%s: rebuilds lists %q, which is not a named volume of this service", a.ID, vol)
			}
			if slices.Contains(a.Meta.Archive, vol) {
				errf("%s: %q is both archived and rebuilt; it is one or the other", a.ID, vol)
			}
		}
		for _, vol := range a.Meta.Archive {
			mounted := false
			for _, v := range a.Volumes {
				if v.Source == vol {
					mounted = true
				}
			}
			if !mounted {
				errf("%s: archive lists %q, which is not a named volume of this service", a.ID, vol)
			}
		}
		if a.Meta.ProxyHost != "" {
			if _, ok := c.byID[a.Meta.ProxyHost]; !ok {
				errf("%s: proxy_host %q is not a service", a.ID, a.Meta.ProxyHost)
			}
		}
		if a.Public() && !a.HasWeb() {
			errf("%s: public apps need a web UI", a.ID)
		}
		if a.HasWeb() && !a.Internal() {
			if prev, ok := subdomains[a.Subdomain()]; ok && !conflicting(a, prev) {
				errf("subdomain %q is used by both %s and %s", a.Subdomain(), prev, a.ID)
			}
			subdomains[a.Subdomain()] = a.ID
			if a.WebContainerPort(compose.MapLookup(nil)) == 0 {
				errf("%s: has a web UI but no web port; set x-homelab.web", a.ID)
			}
		}
		if a.native != nil {
			continue
		}
		if a.Image == "" && a.BuildContext == "" {
			errf("%s: has neither image nor build", a.ID)
		}
		if strings.HasPrefix(a.Meta.Dump, "sqlite:") {
			for _, v := range a.Volumes {
				if v.Type == "tmpfs" {
					errf("%s: its tmpfs volume at %s stops the backup's SQLite copy from attaching (docker run --volumes-from); use the service's tmpfs key instead", a.ID, v.Target)
				}
			}
		}
		// A local app (no sign-in of its own) gets no proxy host, so it
		// needn't join the network every app shares (Dozzle stays off it);
		// one that trusts the proxy's address is on the front network instead.
		if a.File != c.Files[0] && a.HasWeb() && !a.Local() && a.NetworkMode == "" && shared != "" && !joins(a, shared) && !joins(a, docker.FrontNetwork) {
			errf("%s: has a web UI but joins neither the shared %q network nor %s, so the proxy cannot reach it", a.ID, shared, docker.FrontNetwork)
		}
		for _, p := range a.Ports {
			for _, part := range []string{p.HostIP, p.Host, p.Container} {
				for _, ref := range compose.Refs(part) {
					if declared != nil && !declared[ref.Name] && !ref.HasDefault {
						errf("%s: port variable %s has no default and is not in .env.example", a.ID, ref.Name)
					}
				}
			}
			if name, def, ok := p.HostVar(); ok && def != "" {
				key := def + "/" + p.Protocol
				if prev, ok := defaults[key]; ok && prev != name {
					warnf("default host port %s is shared by %s and %s (the installer reassigns on conflict)", key, prev, name)
				}
				defaults[key] = name
			}
		}
	}
	if len(c.Files) > 0 {
		for _, id := range c.Files[0].SmallBaseline {
			if a, ok := c.byID[id]; !ok || a.native != nil {
				errf("x-homelab-small-baseline: %q is not a container app", id)
			}
		}
	}
	for _, b := range c.Bundles {
		for _, id := range b.Apps {
			if _, ok := c.byID[id]; !ok {
				errf("bundle %s: unknown app %q", b.ID, id)
			}
		}
		for _, alias := range b.Aliases {
			if _, ok := c.Get(alias); ok {
				errf("bundle %s: alias %q is also an app name", b.ID, alias)
			}
		}
	}
	sort.SliceStable(issues, func(i, j int) bool { return issues[i].Error && !issues[j].Error })
	return issues
}

// joins reports whether the app joins the network named name.
func joins(a *App, name string) bool {
	keys := a.Networks
	if len(keys) == 0 {
		keys = []string{"default"} // a service without networks joins the default one
	}
	for _, key := range keys {
		if nw, ok := a.File.Networks[key]; ok && (nw.Name == name || nw.Name == "" && key == name) {
			return true
		}
	}
	return false
}

// conflicting apps are alternatives and may share a subdomain.
func conflicting(a *App, otherID string) bool {
	for _, c := range a.Meta.Conflicts {
		if c == otherID {
			return true
		}
	}
	return false
}

// namedVolume is a Docker named volume (a plain name), not a bind of a folder or a tmpfs.
func namedVolume(v compose.Volume) bool {
	if v.Source == "" || v.Type == "bind" || v.Type == "tmpfs" {
		return false
	}
	return !strings.ContainsAny(v.Source[:1], "./~$")
}
