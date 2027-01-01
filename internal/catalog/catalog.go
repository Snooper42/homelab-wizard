// Package catalog turns compose files into installable apps. compose.yaml and
// stacks/*/compose.yaml are the single source of truth: an app exists if and
// only if a service exists (or a native app is declared), so the catalog
// cannot drift from what Compose can run.
package catalog

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/kit"
	"github.com/Snooper42/homelab-wizard/internal/outside"
	"github.com/Snooper42/homelab-wizard/internal/stacks"
)

// Catalog is every app across the compose files, with categories and bundles.
type Catalog struct {
	Root       string
	Files      []*compose.File // compose.yaml first, then stacks in name order
	Apps       []*App
	helpers    []*App // the homelab's own helpers (compose.Native.On)
	Categories []compose.Category
	Bundles    []compose.Bundle
	// Outside are the Compose projects of stacks run outside the homelab
	// (data/outside.json, internal/outside): their containers are never
	// taken for the homelab's own apps running elsewhere.
	Outside    map[string]bool
	byID       map[string]*App
	byAlias    map[string]*App
	loadIssues []Issue
}

// Format is the layout of the compose files this program understands:
// 2 is one compose/<category>.yaml per category. A homelab folder with a
// newer one needs a newer CLI and app.
const Format = 2

// ErrNewerFormat means the homelab folder is newer than this program.
var ErrNewerFormat = errors.New("this homelab folder is newer than this copy of the homelab: get the newest Homelab Wizard (GitHub › Actions › Release › the latest green run), or run ./homelab, which rebuilds itself")

// Load reads root/compose.yaml and root/stacks/*/compose.yaml.
func Load(root string) (*Catalog, error) {
	core, err := compose.Load(filepath.Join(root, "compose.yaml"))
	if err != nil {
		return nil, err
	}
	if core.Format > Format {
		return nil, ErrNewerFormat
	}
	files := []*compose.File{core}
	// compose/<category>.yaml: one project per category, run from the
	// homelab folder, in the order the categories are declared.
	parts, _ := filepath.Glob(filepath.Join(root, "compose", "*.yaml"))
	rank := map[string]int{}
	for i, c := range core.Categories {
		rank[c.ID] = i + 1
	}
	sort.SliceStable(parts, func(i, j int) bool {
		ri, rj := rank[strings.TrimSuffix(filepath.Base(parts[i]), ".yaml")], rank[strings.TrimSuffix(filepath.Base(parts[j]), ".yaml")]
		if ri == 0 || rj == 0 {
			return ri != 0 || parts[i] < parts[j] && rj == 0
		}
		return ri < rj
	})
	for _, p := range parts {
		f, err := compose.Load(p)
		if err != nil {
			return nil, err
		}
		f.Dir, f.Category = root, strings.TrimSuffix(filepath.Base(p), ".yaml")
		files = append(files, f)
	}
	stacks, _ := filepath.Glob(filepath.Join(root, "stacks", "*", "compose.yaml"))
	sort.Strings(stacks)
	for _, p := range stacks {
		f, err := compose.Load(p)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	c := New(files...)
	c.Root = root
	c.Outside = outside.Projects(root)
	c.addOwnStacks(root)
	if SmallBaseline(root) {
		c.Shrink()
	}
	c.TakeOut(applist.Removed.Load(root, nil))
	if onSteamOS() {
		c.ForSteamOS()
	}
	return c, nil
}

// SmallBaseline reports whether `up` starts only the small baseline, so a
// new household picks its apps instead of getting the author's:
// HOMELAB_BASELINE=small in .env, which a folder the desktop app made gets
// when its .env is created. Before that, a kit folder counts as small; an
// existing .env without the setting keeps the full baseline.
func SmallBaseline(root string) bool {
	env, err := envfile.Load(filepath.Join(root, ".env"))
	if err == nil && env.Exists() {
		v, _ := env.Get("HOMELAB_BASELINE")
		return strings.EqualFold(v, "small")
	}
	_, kitFolder := kit.Installed(root)
	return kitFolder
}

// Shrink makes every container app optional except the small baseline
// (x-homelab-small-baseline) and what it depends on.
func (c *Catalog) Shrink() {
	if len(c.Files) == 0 {
		return
	}
	keep := map[string]bool{}
	var walk func(id string)
	walk = func(id string) {
		a, ok := c.byID[id]
		if !ok || keep[id] {
			return
		}
		keep[id] = true
		for _, d := range a.DependsOn {
			walk(d)
		}
	}
	for _, id := range c.Files[0].SmallBaseline {
		walk(id)
	}
	for _, a := range c.Apps {
		if a.native == nil && !a.Optional() && !keep[a.ID] {
			a.Profiles = []string{"optional"}
		}
	}
}

// TakeOut makes the standard apps ids optional: the household removed them
// (applist.Removed), so `up` leaves them out and none counts as missing.
func (c *Catalog) TakeOut(ids []string) {
	for _, id := range ids {
		if a, ok := c.byID[id]; ok && a.native == nil && !a.Optional() {
			a.Profiles = []string{"optional"}
		}
	}
}

// New builds a catalog. The first file holds the catalog-wide blocks
// (categories, bundles, native apps).
func New(files ...*compose.File) *Catalog {
	c := &Catalog{Files: files, byID: map[string]*App{}, byAlias: map[string]*App{}}
	if len(files) == 0 {
		return c
	}
	root := files[0]
	c.Categories, c.Bundles = root.Categories, root.Bundles
	add := func(a *App) {
		if prev, ok := c.byID[a.ID]; ok {
			c.loadIssues = append(c.loadIssues, Issue{true, fmt.Sprintf("%s is defined in both %s and %s; service names must be unique across stacks", a.ID, rel(prev.Source), rel(a.Source))})
			return
		}
		c.Apps = append(c.Apps, a)
		c.byID[a.ID] = a
	}
	for _, f := range files {
		for _, id := range f.Order {
			add(&App{Service: f.Services[id]})
		}
	}
	for i := range root.Natives {
		n := &root.Natives[i]
		a := &App{native: n, Service: &compose.Service{ID: n.ID, File: root, Labels: map[string]string{}, Meta: compose.Meta{
			Name: n.Name, Category: n.Category, Description: n.Description, Subdomain: n.Subdomain,
			Web: compose.WebPort{Set: true, Port: n.Port}, Public: n.Public, Doc: n.Doc, Conflicts: standIn(n),
		}}}
		if n.On != "" {
			c.helpers = append(c.helpers, a)
			continue
		}
		add(a)
	}
	for _, a := range c.Apps {
		for _, alias := range a.Meta.Aliases {
			c.byAlias[strings.ToLower(alias)] = a
		}
	}
	return c
}

// addOwnStacks reads the stacks you made (internal/stacks) in after the
// catalog's own sets, so they show and install alike. One whose ID is an
// app's or a set's is left out; an app it names that is gone (your own app,
// removed) is dropped from it, never an error. A file that can't be read is
// said by validate and leaves the catalog as it was.
func (c *Catalog) addOwnStacks(root string) {
	own, err := stacks.Load(root)
	if err != nil {
		c.loadIssues = append(c.loadIssues, Issue{false, err.Error()})
		return
	}
	for _, s := range own {
		if _, ok := c.Get(s.ID); ok {
			c.loadIssues = append(c.loadIssues, Issue{false, fmt.Sprintf("your stack %s is left out: %s is an app's name", s.Name, s.ID)})
			continue
		}
		if _, ok := c.Bundle(s.ID); ok {
			c.loadIssues = append(c.loadIssues, Issue{false, fmt.Sprintf("your stack %s is left out: %s is a set's name", s.Name, s.ID)})
			continue
		}
		b := compose.Bundle{ID: s.ID, Name: s.Name, Description: s.Description, Own: true, Apps: []string{}}
		for _, id := range s.Apps {
			if _, ok := c.byID[id]; ok {
				b.Apps = append(b.Apps, id)
			}
		}
		c.Bundles = append(c.Bundles, b)
	}
}

// standIn is the container app that stands in for n, as a conflict: the
// two are alternatives, sharing a subdomain.
func standIn(n *compose.Native) []string {
	if n.Container == "" {
		return nil
	}
	return []string{n.Container}
}

// onSteamOS reports whether this machine runs SteamOS; tests replace it.
var onSteamOS = func() bool { return host.Current().SteamOS }

// ForSteamOS puts each native app's container (its `container`) in its
// place: SteamOS's system is read-only and takes no packages, so a native
// app has no install there. The container answers to the native app's
// name, so `homelab install jellyfin` and the bundles that name it get the
// container; the native app leaves the catalog.
func (c *Catalog) ForSteamOS() {
	kept := c.Apps[:0]
	for _, a := range c.Apps {
		if n := a.native; n != nil && n.Container != "" {
			if stand, ok := c.byID[n.Container]; ok && stand.native == nil {
				c.byID[a.ID] = stand
				continue
			}
		}
		kept = append(kept, a)
	}
	c.Apps = kept
}

// rel shortens a compose file path to compose.yaml or stacks/<name>/compose.yaml.
func rel(file string) string {
	dir := filepath.Dir(file)
	if filepath.Base(filepath.Dir(dir)) == "stacks" {
		return path.Join("stacks", filepath.Base(dir), filepath.Base(file))
	}
	return filepath.Base(file)
}

// Get returns an app by id or alias.
func (c *Catalog) Get(name string) (*App, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	if a, ok := c.byID[n]; ok {
		return a, true
	}
	a, ok := c.byAlias[n]
	return a, ok
}

// Bundle returns a bundle by id.
func (c *Catalog) Bundle(id string) (compose.Bundle, bool) {
	for _, b := range c.Bundles {
		if strings.EqualFold(b.ID, id) {
			return b, true
		}
	}
	return compose.Bundle{}, false
}

// BundleByAlias returns the bundle that declares token as an alias.
func (c *Catalog) BundleByAlias(token string) (compose.Bundle, bool) {
	for _, b := range c.Bundles {
		for _, a := range b.Aliases {
			if strings.EqualFold(a, token) {
				return b, true
			}
		}
	}
	return compose.Bundle{}, false
}

// CategoryLabel returns the display label for a category id.
func (c *Catalog) CategoryLabel(id string) string {
	for _, cat := range c.Categories {
		if cat.ID == id {
			return cat.Label
		}
	}
	return id
}

// Baseline returns the apps `homelab up` starts: every container app without
// a profile (helpers included; they are dependencies of the others).
func (c *Catalog) Baseline() []*App {
	var out []*App
	for _, a := range c.Apps {
		if a.native == nil && !a.Optional() {
			out = append(out, a)
		}
	}
	return out
}

// SharedNetwork is the external network every project joins (the core
// file's default network).
func (c *Catalog) SharedNetwork() string {
	if len(c.Files) == 0 {
		return ""
	}
	if nw, ok := c.Files[0].Networks["default"]; ok && nw.External {
		return nw.Name
	}
	return ""
}

// ExternalNetworks lists every external network the given apps' projects use.
func (c *Catalog) ExternalNetworks(apps []*App) []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range apps {
		if a.native != nil {
			continue
		}
		keys := make([]string, 0, len(a.File.Networks))
		for k := range a.File.Networks {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			nw := a.File.Networks[k]
			if nw.External && nw.Name != "" && !seen[nw.Name] {
				seen[nw.Name] = true
				out = append(out, nw.Name)
			}
		}
	}
	return out
}

// DocsDir is the services/ folder for a category ("services/media automation",
// "services/cloud and files"), with forward slashes on every system: it is
// a path in the repository, as the docs link it.
func (c *Catalog) DocsDir(category string) string {
	return path.Join("services", strings.ReplaceAll(strings.ToLower(c.CategoryLabel(category)), " & ", " and "))
}

// DocPath is the app's note, relative to the repository root.
func (c *Catalog) DocPath(a *App) string {
	if a.Meta.Doc != "" {
		return a.Meta.Doc
	}
	return path.Join(c.DocsDir(a.Category()), a.Name()+".md")
}

// Grouped returns visible apps grouped by category, in category order.
func (c *Catalog) Grouped(includeInternal bool) []Group {
	var groups []Group
	index := map[string]int{}
	for _, cat := range c.Categories {
		index[cat.ID] = len(groups)
		groups = append(groups, Group{ID: cat.ID, Label: cat.Label})
	}
	for _, a := range c.Apps {
		if a.Internal() && !includeInternal {
			continue
		}
		i, ok := index[a.Category()]
		if !ok {
			index[a.Category()] = len(groups)
			i = len(groups)
			groups = append(groups, Group{ID: a.Category(), Label: a.Category()})
		}
		groups[i].Apps = append(groups[i].Apps, a)
	}
	out := groups[:0]
	for _, g := range groups {
		if len(g.Apps) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// Group is a category with its apps.
type Group struct {
	ID    string
	Label string
	Apps  []*App
}
