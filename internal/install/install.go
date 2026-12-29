// Package install plans and applies app installs: skip what already runs or
// cannot start yet, fix port conflicts, prepare .env, folders, and the shared
// network, then `compose up` each project.
package install

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/kept"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/ports"
	"github.com/Snooper42/homelab-wizard/internal/selector"
	"github.com/Snooper42/homelab-wizard/internal/sysmem"
)

// Skip records an app that will not be started.
type Skip struct {
	App    *catalog.App
	Reason string
}

// Plan is everything an install will do.
type Plan struct {
	Selection *selector.Selection
	Start     []*catalog.App
	// Native are the apps that run on the machine itself and that Homebrew
	// installs here (Jellyfin on a Mac); one already here is a skip.
	Native     []*catalog.App
	Skips      []Skip
	Ports      *ports.Plan
	EnvChanges []envfile.Change
	Dirs       []string // folders to create for bind mounts
	Seeds      []Seed   // starter files to copy into new data folders
	Logins     []Login  // settings files that give a new app its login before it first starts
	Networks   []string // external networks the projects need
	Warnings   []string
	Problems   []string
	Env        *envfile.File
	// HomeOnly are the public apps this install brings new: they start
	// home only (applist.HomeOnly), off the internet until turned on.
	HomeOnly []*catalog.App
	// Memory is what every app running after the install uses, against
	// the room this machine has for them, in MB (Room 0: not known).
	Memory Memory

	brew string
}

// Memory is the plan's memory check.
type Memory struct {
	Use, Room int
}

// Seed is starter files for an app's data folder (x-homelab seed).
type Seed struct {
	App      string
	From, To string
	Files    []string // only those not in To yet
}

// Login is a settings file written before an app first starts, so its
// login is the one in .env from the start (arr-loop item 1d). Data holds
// a password hash, so it's never shown or sent anywhere.
type Login struct {
	App  string `json:"app"`
	Path string `json:"path"`
	Dir  string `json:"-"` // the app's own folder, Path in it
	Data []byte `json:"-"`
}

// Options control planning.
type Options struct {
	// IncludeExisting starts apps even if they already run outside the homelab.
	IncludeExisting bool
}

// Inputs are the collaborators a plan needs.
type Inputs struct {
	Catalog    *catalog.Catalog
	EnvFile    string
	EnvExample string
	Containers []docker.Container
	Prober     ports.Prober
	Identity   envfile.Identity
	Home       string // expands ~ in bind mounts
	Options    Options
	// Set holds settings entered in a form (KEY: value). They go into .env
	// when the plan is applied and are never echoed back.
	Set map[string]string
	// Host is the machine the apps run on; the zero value means this one.
	Host host.Profile
	// Brew is Homebrew's brew (host.BrewHere), which installs a native app
	// on a Mac; "" leaves that to the person.
	Brew string
	// MemoryMB is this machine's memory (sysmem.TotalMB); 0 skips the
	// check that the apps fit.
	MemoryMB int
}

// ProjectFor is how the CLI runs Compose for one file: its own directory and
// project name, with the shared .env for interpolation.
//
// The media automation project also loads overlays/search-through-vpn.yaml
// while searching goes through the VPN (catalog.SearchThroughVPN, read from
// that .env), which puts Prowlarr in Gluetun's network.
func ProjectFor(f *compose.File, envFile string) docker.Project {
	p := docker.Project{Dir: f.Dir, ComposeFile: f.Path, EnvFile: envFile, Name: f.Name}
	if filepath.Base(f.Path) == "media-automation.yaml" {
		env := map[string]string{}
		if e, err := envfile.Load(envFile); err == nil {
			env = e.Map()
		}
		if catalog.SearchThroughVPN(compose.MapLookup(env)) {
			p.Overlays = []string{filepath.Join(filepath.Dir(f.Path), "overlays", SearchOverlay)}
		}
	}
	return p
}

// SearchOverlay is the compose overlay that puts Prowlarr in Gluetun's
// network (compose/overlays).
const SearchOverlay = "search-through-vpn.yaml"

// Build creates a plan for a selection.
func Build(in Inputs, sel *selector.Selection) (*Plan, error) {
	env, changes, err := envfile.Prepare(in.EnvFile, in.EnvExample, in.Identity)
	if err != nil {
		return nil, err
	}
	if len(in.Set) > 0 {
		changes = applySettings(env, changes, in.Set)
	}
	plan := &Plan{Selection: sel, Env: env, EnvChanges: changes}
	report := detect.Analyze(in.Catalog, in.Containers)
	envMap := env.Map()
	lookup := compose.MapLookup(envMap)
	mediaRoot := filepath.Clean(expandHome(envMap["MEDIA_ROOT"], in.Home))
	// A media folder in the home folder, not on an external drive, is
	// made when missing rather than waited for, as on Linux and Windows.
	mediaMounted := envMap["MEDIA_ROOT"] != "" && (exists(mediaRoot) ||
		diskspace.ExternalDrive(mediaRoot) == "" && in.Home != "" && within(mediaRoot, in.Home))

	if in.Host.OS == "" {
		in.Host = host.Current()
	}
	held := map[string]string{} // apps that cannot start, with the reason
	plan.brew = in.Brew
	for _, a := range sel.Apps {
		if byBrew(a, in.Host, in.Brew) {
			plan.Native = append(plan.Native, a)
			continue
		}
		if why := blocker(a, sel, held, envMap, in.Home, mediaRoot, mediaMounted, lookup, in.Host); why != "" {
			held[a.ID] = why
			plan.Skips = append(plan.Skips, Skip{a, why})
			continue
		}
		state, m := report.State(a.ID)
		switch state {
		case detect.Running:
			plan.Skips = append(plan.Skips, Skip{a, "already running"})
			continue
		case detect.External:
			where := fmt.Sprintf("container %q (%s, %s)", m.Container.Name, m.Container.Image, m.How)
			if parent, isDep := sel.RequiredBy[a.ID]; isDep {
				plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s also runs as %s; %s needs its own copy, so one will be started", a.ID, where, parent))
			} else if !in.Options.IncludeExisting {
				// Compose would start the homelab's own copy for anything
				// that depends on it, so dependents wait as well.
				held[a.ID] = "it runs outside the homelab"
				plan.Skips = append(plan.Skips, Skip{a, "already running as " + where})
				continue
			}
		}
		plan.Start = append(plan.Start, a)
		if state == detect.NotInstalled && a.Public() {
			plan.HomeOnly = append(plan.HomeOnly, a)
		}
		if a.Meta.Warning != "" {
			plan.Warnings = append(plan.Warnings, a.Name()+": "+a.Meta.Warning)
		}
	}

	plan.Start = dropUnneededHelpers(in.Catalog, plan)

	// Alternatives that are already running block their counterparts.
	for _, a := range plan.Start {
		for _, other := range a.Meta.Conflicts {
			if st, _ := report.State(other); st == detect.Running {
				plan.Problems = append(plan.Problems, fmt.Sprintf("%s cannot run alongside %s, which is already running; stop it first (homelab stop %s)", a.ID, other, other))
			}
		}
	}

	plan.Ports = ports.Resolve(ports.Input{Apps: plan.Start, Env: envMap, Report: report, Prober: in.Prober, Reserved: nativePorts(in.Catalog, plan.Start)})
	plan.Problems = append(plan.Problems, plan.Ports.Problems...)
	for _, ch := range plan.Ports.Changes {
		env.Set(ch.Var, strconv.Itoa(ch.To))
		envMap[ch.Var] = strconv.Itoa(ch.To)
	}

	// Bind-mount folders inside the homelab or on the media drive, and the
	// ones an app writes in your home folder (Jellyfin's container keeps
	// its library in JELLYFIN_DATA_DIR), are created up front, so they
	// belong to you rather than to the container runtime.
	root := filepath.Clean(in.Catalog.Root)
	seen := map[string]bool{}
	for _, a := range plan.Start {
		for _, v := range a.Volumes {
			r, err := v.Resolve(lookup, a.File.Dir, in.Home)
			if err != nil || !r.Bind {
				continue
			}
			// A folder it fills (x-homelab stores): where it is and the room
			// its drive has, in words (usability task 3, item 18).
			for key, what := range a.Meta.Stores {
				if strings.Contains(v.Source, "${"+key) {
					plan.Warnings = append(plan.Warnings, storesWords(a, what, r.Source))
				}
			}
			if seen[r.Source] {
				continue
			}
			seen[r.Source] = true
			inside := within(r.Source, root) || mediaMounted && within(r.Source, mediaRoot) ||
				!v.ReadOnly && in.Home != "" && within(r.Source, in.Home)
			// A folder from a folder setting, which Docker is told not to
			// make (it would make it empty in place of an unplugged drive),
			// is made here instead, wherever it is, while its drive is in.
			if v.NoCreate {
				drive := diskspace.ExternalDrive(r.Source)
				inside = inside || drive == "" || diskspace.Mounted(drive)
			}
			if inside && !exists(r.Source) && filepath.Ext(r.Source) == "" {
				plan.Dirs = append(plan.Dirs, r.Source)
			}
		}
	}
	sort.Strings(plan.Dirs)
	for _, a := range plan.Start {
		if s, ok := seedFor(a, root, lookup, in.Home); ok {
			plan.Seeds = append(plan.Seeds, s)
		}
	}
	if err := planLogins(plan, root, lookup, in.Home); err != nil {
		return nil, err
	}
	plan.Networks = in.Catalog.ExternalNetworks(plan.Start)
	plan.Memory = memoryCheck(in, report, plan)
	return plan, nil
}

// memoryCheck adds up what the apps running after the install use, and
// warns when it is more than this machine has room for beside the system
// and everyday apps: it would slow down and swap.
func memoryCheck(in Inputs, report *detect.Report, plan *Plan) Memory {
	var apps []*catalog.App
	seen := map[string]bool{}
	for _, a := range plan.Start {
		apps, seen[a.ID] = append(apps, a), true
	}
	for _, a := range in.Catalog.Apps {
		if st, _ := report.State(a.ID); st == detect.Running && !seen[a.ID] {
			apps, seen[a.ID] = append(apps, a), true
		}
	}
	m := Memory{}
	for _, a := range apps {
		m.Use += a.Memory()
	}
	if in.MemoryMB <= 0 {
		return m
	}
	m.Room = sysmem.Room(in.MemoryMB)
	if m.Use <= m.Room || len(plan.Start) == 0 {
		return m
	}
	// The heaviest of what this install starts, to leave out first.
	start := append([]*catalog.App(nil), plan.Start...)
	sort.SliceStable(start, func(i, j int) bool { return start[i].Memory() > start[j].Memory() })
	var heavy []string
	for _, a := range start[:min(3, len(start))] {
		heavy = append(heavy, fmt.Sprintf("%s %s", a.Name(), GB(a.Memory())))
	}
	plan.Warnings = append(plan.Warnings, fmt.Sprintf("Memory: with these, the apps use about %s, and this machine has %s, which leaves room for about %s beside the system and everyday apps. It would slow down: leave out the heaviest (%s), or add apps one at a time later.",
		GB(m.Use), GB(in.MemoryMB), GB(m.Room), strings.Join(heavy, ", ")))
	return m
}

// GB writes MB as gigabytes to one decimal ("1.2 GB"), or MB below one.
func GB(mb int) string {
	if mb < 1024 {
		return fmt.Sprintf("%d MB", mb)
	}
	return strconv.FormatFloat(float64(mb)/1024, 'f', 1, 64) + " GB"
}

// applySettings writes form values into env. A value replaces any change
// Prepare planned for the same key and is marked secret so plans hide it.
func applySettings(env *envfile.File, changes []envfile.Change, set map[string]string) []envfile.Change {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []envfile.Change
	for _, c := range changes {
		if _, ok := set[c.Key]; !ok {
			out = append(out, c)
		}
	}
	for _, k := range keys {
		// An empty value (an unset shell variable in --set-stdin) never
		// clears what is stored.
		if strings.TrimSpace(set[k]) == "" {
			continue
		}
		if old, ok := env.Get(k); ok && old == set[k] {
			continue
		}
		env.Set(k, set[k])
		out = append(out, envfile.Change{Key: k, Reason: "entered in the form", Secret: true})
	}
	return out
}

// dropUnneededHelpers skips helpers (databases, caches, APIs) that only
// serve apps which are not starting, such as a stack's database when the
// stack's app already runs outside the homelab. Helpers nothing depends on
// are kept.
func dropUnneededHelpers(c *catalog.Catalog, plan *Plan) []*catalog.App {
	needed := map[string]bool{}
	var need func(id string)
	need = func(id string) {
		if needed[id] {
			return
		}
		needed[id] = true
		if a, ok := c.Get(id); ok {
			for _, d := range a.DependsOn {
				need(d)
			}
		}
	}
	for _, a := range plan.Start {
		if !a.Internal() {
			need(a.ID)
		}
	}
	dependent := map[string]string{} // helper -> the first app that uses it
	for _, a := range c.Apps {
		for _, d := range a.DependsOn {
			if _, ok := dependent[d]; !ok {
				dependent[d] = a.ID
			}
		}
	}
	var start []*catalog.App
	for _, a := range plan.Start {
		if by, ok := dependent[a.ID]; ok && a.Internal() && !needed[a.ID] {
			plan.Skips = append(plan.Skips, Skip{a, "only needed by " + by + ", which is not starting"})
			continue
		}
		start = append(start, a)
	}
	return start
}

// seedFor plans an app's starter files: those in its seed folder that its
// first data folder inside the homelab does not have yet.
func seedFor(a *catalog.App, root string, lookup compose.Lookup, home string) (Seed, bool) {
	if a.Meta.Seed == "" {
		return Seed{}, false
	}
	from := filepath.Join(root, a.Meta.Seed)
	entries, err := os.ReadDir(from)
	if err != nil {
		return Seed{}, false
	}
	for _, v := range a.Volumes {
		r, err := v.Resolve(lookup, a.File.Dir, home)
		if err != nil || !r.Bind || !within(r.Source, root) {
			continue
		}
		s := Seed{App: a.ID, From: from, To: r.Source}
		for _, e := range entries {
			if !e.IsDir() && !exists(filepath.Join(r.Source, e.Name())) {
				s.Files = append(s.Files, e.Name())
			}
		}
		return s, len(s.Files) > 0
	}
	return Seed{}, false
}

// NativeState reports whether a native app is installed on this machine,
// and whether it answers; api sets it (it reads the disk and the app's
// port), and nil leaves both unknown.
var NativeState func(n *compose.Native) (installed, up bool)

// byBrew reports whether Homebrew installs a native app here; it can't, or
// needn't, when: not a Mac, no Homebrew, no cask in the
// catalog, or on the machine already.
func byBrew(a *catalog.App, hp host.Profile, brew string) bool {
	n := a.Native()
	if n == nil || hp.OS != "darwin" || brew == "" || !strings.HasPrefix(n.Install, caskPrefix) {
		return false
	}
	if NativeState != nil {
		if installed, up := NativeState(n); installed || up {
			return false
		}
	}
	return true
}

// caskPrefix starts the install command of an app Homebrew has.
const caskPrefix = "brew install --cask "

// Installs lists every app the plan brings: the ones Compose starts, then
// the ones Homebrew installs.
func (p *Plan) Installs() []*catalog.App {
	return append(append([]*catalog.App{}, p.Start...), p.Native...)
}

// blocker explains why an app cannot start yet, or returns "".
func blocker(a *catalog.App, sel *selector.Selection, held map[string]string, env map[string]string, home, mediaRoot string, mediaMounted bool, lookup compose.Lookup, hp host.Profile) string {
	if n := a.Native(); n != nil {
		if NativeState != nil {
			switch installed, up := NativeState(n); {
			case up:
				return "already running"
			case installed:
				return "is installed on " + hp.Machine + ": open it there, and Status shows it"
			}
		}
		how := n.Install
		switch hp.OS {
		case "linux":
			how = n.InstallLinux
		case "windows":
			how = n.InstallWindows
		default:
			// The cask is no use to a Mac without Homebrew.
			if n.Download != "" {
				how = "see " + n.Download
			}
		}
		if how != "" {
			return "runs natively on " + hp.Machine + ", so you install it yourself: " + how
		}
		return "runs natively on " + hp.Machine
	}
	for _, dep := range a.DependsOn {
		if why, ok := held[dep]; ok && sel.Has(dep) {
			if why == "it runs outside the homelab" {
				return "uses " + dep + ", which runs outside the homelab (stop it there, or add --include-existing)"
			}
			return "waits for " + dep
		}
	}
	var missing []string
	for _, v := range a.Meta.Requires {
		if strings.TrimSpace(env[v]) == "" {
			missing = append(missing, v)
		}
	}
	if len(missing) > 0 {
		return "set " + strings.Join(missing, ", ") + " in .env first"
	}
	if !mediaMounted {
		for _, v := range a.Volumes {
			r, err := v.Resolve(lookup, a.File.Dir, home)
			if err == nil && r.Bind && mediaRoot != "." && within(r.Source, mediaRoot) {
				return "the media drive " + mediaRoot + " is not mounted"
			}
		}
	}
	return ""
}

func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func expandHome(p, home string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		return filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return p
}

// Ready reports whether the plan can be applied.
func (p *Plan) Ready() bool { return len(p.Problems) == 0 }

// Event reports progress while a plan is applied. Each step is sent when it
// begins and again when it ends (Done, with Error on failure).
type Event struct {
	Step    int      `json:"step"`
	Steps   int      `json:"steps"`
	Name    string   `json:"name"`              // "env", "folders", "networks", or "start"
	Project string   `json:"project,omitempty"` // the Compose project for "start"
	Apps    []string `json:"apps,omitempty"`
	Done    bool     `json:"done"`
	Error   string   `json:"error,omitempty"`
}

// Apply writes .env, creates folders and networks, and starts the apps one
// Compose project at a time (core first, then the stacks).
func Apply(ctx context.Context, p *Plan, client *docker.Client, c *catalog.Catalog, envFile string) error {
	return ApplyWithProgress(ctx, p, client, c, envFile, nil)
}

// ApplyWithProgress is Apply that reports each step to progress (may be nil).
func ApplyWithProgress(ctx context.Context, p *Plan, client *docker.Client, c *catalog.Catalog, envFile string, progress func(Event)) error {
	if !p.Ready() {
		return fmt.Errorf("plan has unresolved problems")
	}
	type step struct {
		name          string
		file          *compose.File
		ids, profiles []string
		native        *catalog.App
	}
	steps := []step{{name: "env"}, {name: "folders"}, {name: "networks"}}
	for _, f := range c.Files {
		s := step{name: "start", file: f}
		seen := map[string]bool{}
		for _, a := range p.Start {
			if a.File != f {
				continue
			}
			s.ids = append(s.ids, a.ID)
			for _, prof := range a.Profiles {
				if !seen[prof] {
					seen[prof] = true
					s.profiles = append(s.profiles, prof)
				}
			}
		}
		if len(s.ids) > 0 {
			steps = append(steps, s)
		}
	}
	// Last, so a download that fails leaves the containers running.
	for _, a := range p.Native {
		steps = append(steps, step{name: "start", native: a, ids: []string{a.ID}})
	}
	run := func(s step) error {
		if s.native != nil {
			n := s.native.Native()
			if err := client.Runner.Stream(ctx, "", p.brew, "install", "--cask", strings.TrimPrefix(n.Install, caskPrefix)); err != nil {
				return fmt.Errorf("installing %s: %w", n.Name, err)
			}
			// Open it, as its icon would: its own first page then answers.
			if err := client.Runner.Stream(ctx, "", "open", "-g", "-a", n.Name); err != nil {
				return fmt.Errorf("opening %s: %w", n.Name, err)
			}
			return nil
		}
		switch s.name {
		case "env":
			// Lists the app writes, kept in data/ now, leave .env.
			if c.Root != "" {
				for _, l := range applist.Moved {
					if _, err := l.Carry(c.Root, p.Env); err != nil {
						return fmt.Errorf("moving %s into data: %w", l.Key, err)
					}
				}
			}
			if err := p.Env.Save(); err != nil {
				return fmt.Errorf("writing .env: %w", err)
			}
			// A password made anew isn't the one saved in the password
			// manager, so its Saved tick goes (arr-loop item 1b).
			if c.Root != "" {
				var made []string
				for _, ch := range p.EnvChanges {
					if ch.Secret && ch.Reason == "generated secret" {
						made = append(made, ch.Key)
					}
				}
				if len(made) > 0 {
					if err := kept.Forget(c.Root, made); err != nil {
						return fmt.Errorf("clearing the Saved ticks: %w", err)
					}
				}
			}
			// A public app new here starts home only: it goes on the
			// internet only once someone turns Reach it away from home on.
			if c.Root != "" {
				for _, a := range p.HomeOnly {
					if err := applist.HomeOnly.Set(c.Root, a.ID, true); err != nil {
						return fmt.Errorf("keeping %s home only: %w", a.Name(), err)
					}
				}
			}
			// An app the household had removed is one of its own again.
			if c.Root != "" {
				removed := applist.Removed.Load(c.Root, nil)
				for _, a := range p.Start {
					if !slices.Contains(removed, a.ID) {
						continue
					}
					if err := applist.Removed.Set(c.Root, a.ID, false); err != nil {
						return fmt.Errorf("adding %s back: %w", a.Name(), err)
					}
				}
			}
		case "folders":
			for _, d := range p.Dirs {
				if err := os.MkdirAll(d, 0o755); err != nil {
					return err
				}
			}
			for _, sd := range p.Seeds {
				if err := os.MkdirAll(sd.To, 0o755); err != nil {
					return err
				}
				for _, f := range sd.Files {
					data, err := os.ReadFile(filepath.Join(sd.From, f))
					if err != nil {
						return err
					}
					if err := lockedfile.CreateIn(sd.To, f, data, 0o644, 0); err != nil {
						return fmt.Errorf("%s's first files: %w", sd.App, err)
					}
				}
			}
			for _, l := range p.Logins {
				if err := writeLogin(l); err != nil {
					return fmt.Errorf("giving %s its login: %w", l.App, err)
				}
			}
		case "networks":
			for _, n := range p.Networks {
				if _, err := client.EnsureNetwork(ctx, n); err != nil {
					return fmt.Errorf("creating the %s network: %w", n, err)
				}
			}
		case "start":
			args := append([]string{"up", "--detach", "--no-recreate"}, s.ids...)
			if err := client.Compose(ctx, ProjectFor(s.file, envFile), s.profiles, args...); err != nil {
				return fmt.Errorf("starting %s: %w", s.file.Name, err)
			}
		}
		return nil
	}
	for i, s := range steps {
		ev := Event{Step: i + 1, Steps: len(steps), Name: s.name, Apps: s.ids}
		if s.file != nil {
			ev.Project = s.file.Name
		}
		if progress != nil {
			progress(ev)
		}
		err := run(s)
		ev.Done = true
		if err != nil {
			ev.Error = err.Error()
		}
		if progress != nil {
			progress(ev)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// nativePorts are the fixed ports of the apps that run on the machine
// itself, which no container may take, whether or not they run now. A
// container that stands in for one (Jellyfin in a container) takes its
// port instead, so that port is left out.
func nativePorts(c *catalog.Catalog, start []*catalog.App) map[int]string {
	out := map[int]string{}
	for _, n := range c.Apps {
		nat := n.Native()
		if nat == nil || nat.Port == 0 {
			continue
		}
		standIn := false
		for _, a := range start {
			standIn = standIn || slices.Contains(a.Meta.Conflicts, n.ID) || slices.Contains(n.Meta.Conflicts, a.ID)
		}
		if !standIn {
			out[nat.Port] = n.Name()
		}
	}
	return out
}

// storesWords says where an app keeps what it fills, and how much room the
// drive under it has (its nearest folder that exists, the folder itself
// being made at install): "Frigate's recordings go to /Volumes/Media/frigate,
// on a drive with 1.6 TB free; Settings › Frigate picks another folder."
func storesWords(a *catalog.App, what, folder string) string {
	room := ""
	for dir := folder; dir != "" && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if vols := diskspace.Check([]diskspace.Location{{Name: what, Path: dir}}); len(vols) == 1 {
			room = ", on a drive with " + diskspace.Size(vols[0].Free) + " free"
			break
		}
	}
	return fmt.Sprintf("%s's %s go to %s%s; Settings › %s picks another folder.", a.Name(), what, folder, room, a.Name())
}
