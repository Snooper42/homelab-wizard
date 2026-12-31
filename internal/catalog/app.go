package catalog

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
)

// App is a compose service, or a native Mac app, plus its x-homelab metadata.
type App struct {
	*compose.Service
	native *compose.Native
}

// Name is the display name (falls back to the service id).
func (a *App) Name() string {
	if a.Meta.Name != "" {
		return a.Meta.Name
	}
	return a.ID
}

// LegacyProjects are Compose projects apps used to belong to: homelab_core
// held every single-container app until each category got its own project
// (compose/<category>.yaml). Their containers still count as the app's own
// until homelab migrate moves them.
var LegacyProjects = map[string]bool{"homelab_core": true}

// LegacyCategories maps the category ids before the regroup in 0.9.0 to
// their nearest new one, so your own apps (stacks/custom) keep validating.
var LegacyCategories = map[string]string{
	"infrastructure": "system",
	"productivity":   "documents",
	"home":           "household",
}

// Category returns the category id ("other" when unset).
func (a *App) Category() string {
	if c, ok := LegacyCategories[a.Meta.Category]; ok {
		return c
	}
	if a.Meta.Category != "" {
		return a.Meta.Category
	}
	return "other"
}

// Internal apps are helpers (databases, caches) pulled in as dependencies.
func (a *App) Internal() bool { return a.Meta.Internal }

// Custom reports whether it is one of your own apps (stacks/custom), which
// stay out of the repository's generated docs.
func (a *App) Custom() bool { return a.File != nil && filepath.Base(a.File.Dir) == "custom" }

// Native apps run on the Mac itself; the CLI proxies and monitors them.
func (a *App) Native() *compose.Native { return a.native }

// Phone is the phone app people use the app with ("" for none).
func (a *App) Phone() string {
	if a.native != nil {
		return a.native.Phone
	}
	return a.Meta.Phone
}

// Optional apps carry a Compose profile and only start when asked for.
func (a *App) Optional() bool { return len(a.Profiles) > 0 }

// Public apps are published through the Cloudflare Tunnel.
func (a *App) Public() bool { return a.Meta.Public }

// Admin apps manage the homelab: every Network and System app, and any
// marked admin. They are never published.
func (a *App) Admin() bool {
	return a.Meta.Admin || a.Category() == "network" || a.Category() == "system"
}

// Local apps are opened on this computer only: they get no tailnet or
// domain address, since they have no sign-in of their own.
func (a *App) Local() bool { return a.Meta.Local }

// TailnetOnly reports whether the app's pages are on the tailnet alone:
// no address on the domain, so no proxy host and no tunnel.
func (a *App) TailnetOnly() bool { return a.Meta.TailnetOnly }

// OnDomain reports whether the app gets an address on the domain
// (https://<subdomain>.<domain>): a web page that is neither internal,
// kept to this computer, nor kept to the tailnet.
func (a *App) OnDomain() bool {
	return a.HasWeb() && !a.Internal() && !a.Local() && !a.TailnetOnly()
}

// Stack is the folder of the app's own stack (stacks/<name>), or "" for an
// app in compose/<category>.yaml.
func (a *App) Stack() string {
	if a.File == nil || a.File.Category != "" || filepath.Base(a.File.Path) != "compose.yaml" || filepath.Base(filepath.Dir(a.File.Dir)) != "stacks" {
		return ""
	}
	return filepath.Base(a.File.Dir)
}

// Project is the Compose project the app belongs to.
func (a *App) Project() string { return a.File.Name }

// HasWeb reports whether the app has a browser UI.
func (a *App) HasWeb() bool {
	if a.Meta.Web.Set {
		return !a.Meta.Web.Disabled
	}
	return len(a.Ports) > 0
}

// WebContainerPort is the container port serving the UI (0 if none).
func (a *App) WebContainerPort(lookup compose.Lookup) int {
	if !a.HasWeb() {
		return 0
	}
	if a.Meta.Web.Port > 0 {
		return a.Meta.Web.Port
	}
	for _, p := range a.Ports {
		if r, err := p.Resolve(lookup); err == nil && p.Protocol == "tcp" {
			return r.Container
		}
	}
	return 0
}

// ProxyTarget is the hostname the proxy and tunnel use to reach the app on
// the shared network (the Mac itself for native apps).
func (a *App) ProxyTarget() string {
	switch {
	case a.native != nil:
		return "host.docker.internal"
	case a.Meta.ProxyHost != "":
		return a.Meta.ProxyHost
	}
	return a.ID
}

// SearchApp is the app that searches the sites for the *arr apps; with
// searching through the VPN it lives in VPNApp's network, as qBittorrent
// always does.
const (
	SearchApp = "prowlarr"
	VPNApp    = "gluetun"
	// SolverApp opens the sites that check for a browser, for SearchApp: it moves with it.
	SolverApp = "flaresolverr"
)

// SearchThroughVPN reports whether Prowlarr's searches go through ProtonVPN
// (the owner, Nov 20: an option, on by default): SEARCH_THROUGH_VPN isn't
// turned off and ProtonVPN's key is set, so Gluetun can start. Then the
// media automation project loads compose/overlays/search-through-vpn.yaml
// (install.ProjectFor), which puts Prowlarr and FlareSolverr in Gluetun's network; without
// the key, Prowlarr searches from the home connection as before.
func SearchThroughVPN(lookup compose.Lookup) bool {
	if lookup == nil {
		return false
	}
	switch v, _ := lookup("SEARCH_THROUGH_VPN"); strings.ToLower(strings.TrimSpace(v)) {
	case "off", "false", "0", "no":
		return false
	}
	key, _ := lookup("PROTONVPN_WIREGUARD_PRIVATE_KEY")
	key = strings.TrimSpace(key)
	return key != "" && !envfile.Placeholder.MatchString(key)
}

// ProxyTargetFor is ProxyTarget with the settings: Prowlarr is reached at
// Gluetun while searching goes through the VPN.
func (a *App) ProxyTargetFor(lookup compose.Lookup) string {
	if a.ID == SearchApp && SearchThroughVPN(lookup) {
		return VPNApp
	}
	return a.ProxyTarget()
}

// Subdomain is the default hostname label for this app.
func (a *App) Subdomain() string {
	if a.Meta.Subdomain != "" {
		return a.Meta.Subdomain
	}
	return a.ID
}

// WebPath is the UI path ("/" by default).
func (a *App) WebPath() string {
	if a.Meta.Path != "" {
		return a.Meta.Path
	}
	return "/"
}

// cacheImage matches small in-memory stores (job queues, caches).
var cacheImage = regexp.MustCompile(`(^|/)(redis|valkey)(:|$)`)

// Memory is about what the app uses in MB on a busy day: x-homelab memory,
// else a typical figure for its kind. Heavy work (indexing a photo library)
// can take more for a while.
func (a *App) Memory() int {
	switch {
	case a.Meta.Memory > 0:
		return a.Meta.Memory
	case a.native != nil:
		return 300
	case cacheImage.MatchString(a.Image):
		return 30
	case databaseImage.MatchString(a.Image):
		return 250
	}
	return 100
}

// databaseImage matches images whose major versions need a dump and restore.
var databaseImage = regexp.MustCompile(`(^|/)(postgres|redis|valkey|mariadb|mysql|mongo|getmeili/meilisearch)(:|$)|immich-app/postgres|(^|/)postgis/postgis:`)

// githubProject is an owner/name on GitHub.
var githubProject = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)

// UpdatePolicy is how the app's image is kept current, and why: "nightly"
// (the agent's nightly update, homelab update --all), "built" (rebuilt by
// homelab update), or "manual": an x-homelab pin, with its reason, or a
// database or cache. Native apps have none.
func (a *App) UpdatePolicy() (how, why string) {
	switch {
	case a.native != nil:
		return "", ""
	case a.BuildContext != "":
		return "built", a.Meta.Pin
	case a.Meta.Pin != "":
		return "manual", a.Meta.Pin
	case databaseImage.MatchString(a.Image):
		return "manual", "A database or cache: a new major version needs a dump and restore (homelab db upgrade for PostgreSQL, else Runbooks)"
	}
	return "nightly", ""
}

// SQLiteMount is the volume or folder the app's SQLite database is in: the
// closest of its mounts above the file its dump names.
func (a *App) SQLiteMount() (compose.Volume, bool) {
	file, ok := strings.CutPrefix(a.Meta.Dump, "sqlite:")
	var in compose.Volume
	for _, v := range a.Volumes {
		if ok && v.Source != "" && strings.HasPrefix(file, strings.TrimSuffix(v.Target, "/")+"/") && len(v.Target) > len(in.Target) {
			in = v
		}
	}
	return in, in.Target != ""
}
