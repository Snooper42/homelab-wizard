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
	v := &validation{
		c: c, declared: declared, issues: append([]Issue(nil), c.loadIssues...),
		subdomains: map[string]string{}, aliases: map[string]string{}, defaults: map[string]string{},
	}
	v.backups()
	v.exposure()
	v.projects()
	for _, a := range c.Apps {
		v.appLinks(a)
		v.appSettings(a)
		v.appVolumes(a)
		v.appWeb(a)
		if a.native != nil {
			continue
		}
		v.appContainer(a)
	}
	v.baselineAndBundles()
	issues := v.issues
	sort.SliceStable(issues, func(i, j int) bool { return issues[i].Error && !issues[j].Error })
	return issues
}

// validation is one Validate: the catalog, the declared variables, the
// issues found so far, and what the apps are checked against one another
// for (subdomains, aliases, default host ports, the shared network).
type validation struct {
	c          *Catalog
	declared   map[string]bool
	issues     []Issue
	shared     string
	cats       map[string]bool
	subdomains map[string]string
	aliases    map[string]string
	defaults   map[string]string
}

func (v *validation) errf(format string, args ...any) {
	v.issues = append(v.issues, Issue{true, fmt.Sprintf(format, args...)})
}

func (v *validation) warnf(format string, args ...any) {
	v.issues = append(v.issues, Issue{false, fmt.Sprintf(format, args...)})
}

func (v *validation) backups() {
	c := v.c
	// No app's data goes unbacked without anyone saying so (quality-loop D2): every named volume is a database's
	// (its service is marked dump), archived by the nightly backup, or marked as rebuilding itself.
	covered := map[string]bool{}
	for _, a := range c.Apps {
		for _, name := range a.Meta.Archive {
			covered[name] = true
		}
		for _, name := range a.Meta.Rebuilds {
			covered[name] = true
		}
		// A dump covers the volume its database lives in: PostgreSQL's data volume, or the one a SQLite file is in,
		// which a rebuild loads the copy back into (restoreSQLite, through the same SQLiteMount).
		if a.Meta.Dump == "postgres" {
			for _, vol := range a.Volumes {
				if namedVolume(vol) {
					covered[vol.Source] = true
				}
			}
		}
		if file, ok := strings.CutPrefix(a.Meta.Dump, "sqlite:"); ok {
			if vol, ok := a.SQLiteMount(); !ok {
				v.errf("%s: dump %s is in none of its volumes, so its copy could not be put back", a.ID, file)
			} else if namedVolume(vol) {
				covered[vol.Source] = true
			}
		}
	}
	unbacked := map[string]string{}
	for _, a := range c.Apps {
		for _, vol := range a.Volumes {
			if namedVolume(vol) && !covered[vol.Source] && unbacked[vol.Source] == "" {
				unbacked[vol.Source] = a.ID
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(unbacked)) {
		v.errf("%s: named volume %q is in no backup: mark its service dump, list it under archive, or under rebuilds if the app makes it again by itself", unbacked[name], name)
	}
}

func (v *validation) exposure() {
	c := v.c
	for _, a := range c.Apps {
		if a.Public() && a.Admin() {
			v.errf("%s is an admin app and must not be public: its pages would face the internet (docs/Security.md: put Cloudflare Access in front first)", a.ID)
		}
		if a.Public() && a.Local() {
			v.errf("%s is kept to this computer (local) and cannot be public", a.ID)
		}
		if a.TailnetOnly() && (a.Public() || a.Local()) {
			v.errf("%s is kept to the tailnet (tailnet_only) and cannot also be public or local", a.ID)
		}
	}
}

// projects checks the shared network and each file's project name, and
// notes the categories declared.
func (v *validation) projects() {
	c := v.c
	v.shared = c.SharedNetwork()
	if v.shared == "" {
		v.errf("compose.yaml: the default network must be external with a name (the shared network every stack joins)")
	}
	projects := map[string]string{}
	for _, f := range c.Files {
		switch prev, dup := projects[f.Name]; {
		case f.Name == "":
			v.errf("%s: set a top-level name: (the Compose project name)", rel(f.Path))
		case dup:
			v.errf("%s and %s use the same project name %q", prev, rel(f.Path), f.Name)
		}
		projects[f.Name] = rel(f.Path)
	}
	v.cats = map[string]bool{}
	for _, cat := range c.Categories {
		v.cats[cat.ID] = true
	}
}

// appLinks checks an app's name, category, and the apps it names.
func (v *validation) appLinks(a *App) {
	c := v.c
	if a.Meta.Name == "" {
		v.errf("%s: missing x-homelab metadata", a.ID)
	}
	if !v.cats[a.Category()] {
		v.errf("%s: category %q is not declared in x-homelab-categories", a.ID, a.Category())
	}
	for _, dep := range a.DependsOn {
		if d, ok := c.byID[dep]; !ok || d.File != a.File {
			v.errf("%s: depends on %q, which is not a service in project %s", a.ID, dep, a.Project())
		}
	}
	for _, other := range a.Meta.Conflicts {
		if _, ok := c.byID[other]; !ok {
			v.errf("%s: conflicts with unknown service %q", a.ID, other)
		}
	}
	for other, why := range a.Meta.GoesWith {
		if _, ok := c.byID[other]; !ok || other == a.ID {
			v.errf("%s: goes_with names %q, not another app", a.ID, other)
		}
		if strings.TrimSpace(why) == "" {
			v.errf("%s: goes_with %s says nothing on what it brings", a.ID, other)
		}
	}
	for other, why := range a.Meta.SameJob {
		if _, ok := c.byID[other]; !ok || other == a.ID {
			v.errf("%s: same_job names %q, not another app", a.ID, other)
		}
		if strings.TrimSpace(why) == "" {
			v.errf("%s: same_job %s says nothing on why", a.ID, other)
		}
	}
	for _, alias := range a.Meta.Aliases {
		l := strings.ToLower(alias)
		if _, ok := c.byID[l]; ok {
			v.errf("%s: alias %q shadows a real service", a.ID, alias)
		}
		if prev, ok := v.aliases[l]; ok {
			v.errf("alias %q is used by both %s and %s", alias, prev, a.ID)
		}
		v.aliases[l] = a.ID
	}
}

// appSettings checks the variables an app needs and its own settings.
func (v *validation) appSettings(a *App) {
	for _, name := range a.Meta.Requires {
		if v.declared != nil && !v.declared[name] {
			v.errf("%s: requires %s, which is not in .env.example", a.ID, name)
		}
	}
	for _, list := range []struct {
		name string
		keys []string
	}{{"login", a.Meta.Login}, {"keys", a.Meta.Keys}, {"recovery", a.Meta.Recovery}} {
		for _, name := range list.keys {
			if v.declared != nil && !v.declared[name] {
				v.errf("%s: %s %s is not in .env.example", a.ID, list.name, name)
			}
		}
	}
	if f := a.Meta.KeyFile; f != "" && (filepath.IsAbs(f) || strings.HasPrefix(f, "/") || slices.Contains(strings.Split(filepath.ToSlash(f), "/"), "..")) {
		v.errf("%s: keyfile %q must be a file in its own /config", a.ID, f)
	}
	if d := a.Meta.Dump; d != "" && d != "postgres" && !(strings.HasPrefix(d, "sqlite:/") && len(d) > len("sqlite:/")) {
		v.errf("%s: dump %q is not supported (use postgres, or sqlite:/path/in/container.db)", a.ID, d)
	}
	if ver := a.Meta.Version; ver != "" {
		switch {
		case a.Meta.Dump != "postgres":
			v.errf("%s: version %s is for PostgreSQL databases (dump: postgres)", a.ID, ver)
		case !strings.Contains(a.Image, "${"+ver+":-"):
			v.errf("%s: version %s is not in its image (postgres:${%s:-<major>})", a.ID, ver, ver)
		case v.declared != nil && !v.declared[ver]:
			v.errf("%s: version %s is not in .env.example", a.ID, ver)
		}
	}
	if r := a.Meta.Releases; r != "" && !githubProject.MatchString(r) {
		v.errf("%s: releases %q is not a GitHub project (owner/name)", a.ID, r)
	}
}

func (v *validation) appVolumes(a *App) {
	for _, vol := range a.Meta.Rebuilds {
		if !slices.ContainsFunc(a.Volumes, func(m compose.Volume) bool { return m.Source == vol }) {
			v.errf("%s: rebuilds lists %q, which is not a named volume of this service", a.ID, vol)
		}
		if slices.Contains(a.Meta.Archive, vol) {
			v.errf("%s: %q is both archived and rebuilt; it is one or the other", a.ID, vol)
		}
	}
	for _, vol := range a.Meta.Archive {
		mounted := false
		for _, m := range a.Volumes {
			if m.Source == vol {
				mounted = true
			}
		}
		if !mounted {
			v.errf("%s: archive lists %q, which is not a named volume of this service", a.ID, vol)
		}
	}
}

func (v *validation) appWeb(a *App) {
	c := v.c
	if a.Meta.ProxyHost != "" {
		if _, ok := c.byID[a.Meta.ProxyHost]; !ok {
			v.errf("%s: proxy_host %q is not a service", a.ID, a.Meta.ProxyHost)
		}
	}
	if a.Public() && !a.HasWeb() {
		v.errf("%s: public apps need a web UI", a.ID)
	}
	if a.HasWeb() && !a.Internal() {
		if prev, ok := v.subdomains[a.Subdomain()]; ok && !conflicting(a, prev) {
			v.errf("subdomain %q is used by both %s and %s", a.Subdomain(), prev, a.ID)
		}
		v.subdomains[a.Subdomain()] = a.ID
		if a.WebContainerPort(compose.MapLookup(nil)) == 0 {
			v.errf("%s: has a web UI but no web port; set x-homelab.web", a.ID)
		}
	}
}

// appContainer checks what only a container app has: image, volumes,
// networks and ports.
func (v *validation) appContainer(a *App) {
	c := v.c
	if a.Image == "" && a.BuildContext == "" {
		v.errf("%s: has neither image nor build", a.ID)
	}
	if strings.HasPrefix(a.Meta.Dump, "sqlite:") {
		for _, vol := range a.Volumes {
			if vol.Type == "tmpfs" {
				v.errf("%s: its tmpfs volume at %s stops the backup's SQLite copy from attaching (docker run --volumes-from); use the service's tmpfs key instead", a.ID, vol.Target)
			}
		}
	}
	// A local app (no sign-in of its own) gets no proxy host, so it
	// needn't join the network every app shares (Dozzle stays off it);
	// one that trusts the proxy's address is on the front network instead.
	if a.File != c.Files[0] && a.HasWeb() && !a.Local() && a.NetworkMode == "" && v.shared != "" && !joins(a, v.shared) && !joins(a, docker.FrontNetwork) {
		v.errf("%s: has a web UI but joins neither the shared %q network nor %s, so the proxy cannot reach it", a.ID, v.shared, docker.FrontNetwork)
	}
	for _, p := range a.Ports {
		for _, part := range []string{p.HostIP, p.Host, p.Container} {
			for _, ref := range compose.Refs(part) {
				if v.declared != nil && !v.declared[ref.Name] && !ref.HasDefault {
					v.errf("%s: port variable %s has no default and is not in .env.example", a.ID, ref.Name)
				}
			}
		}
		if name, def, ok := p.HostVar(); ok && def != "" {
			key := def + "/" + p.Protocol
			if prev, ok := v.defaults[key]; ok && prev != name {
				v.warnf("default host port %s is shared by %s and %s (the installer reassigns on conflict)", key, prev, name)
			}
			v.defaults[key] = name
		}
	}
}

func (v *validation) baselineAndBundles() {
	c := v.c
	if len(c.Files) > 0 {
		for _, id := range c.Files[0].SmallBaseline {
			if a, ok := c.byID[id]; !ok || a.native != nil {
				v.errf("x-homelab-small-baseline: %q is not a container app", id)
			}
		}
	}
	for _, b := range c.Bundles {
		for _, id := range b.Apps {
			if _, ok := c.byID[id]; !ok {
				v.errf("bundle %s: unknown app %q", b.ID, id)
			}
		}
		for _, alias := range b.Aliases {
			if _, ok := c.Get(alias); ok {
				v.errf("bundle %s: alias %q is also an app name", b.ID, alias)
			}
		}
	}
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
