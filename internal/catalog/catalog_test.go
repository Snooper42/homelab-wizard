package catalog

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"gopkg.in/yaml.v3"
)

func repoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func load(t *testing.T) *Catalog {
	t.Helper()
	c, err := Load(repoRoot())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRepoCatalogIsValid(t *testing.T) {
	c := load(t)
	example, err := envfile.Load(filepath.Join(repoRoot(), ".env.example"))
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]bool{}
	for _, k := range example.Keys() {
		declared[k] = true
	}
	for _, issue := range c.Validate(declared) {
		if issue.Error {
			t.Error(issue)
		}
	}
}

func TestStacksAndProjects(t *testing.T) {
	c := load(t)
	if len(c.Files) < 5 || c.Files[0].Name != "homelab_core" {
		t.Fatalf("expected compose.yaml plus the stacks, got %d files", len(c.Files))
	}
	want := map[string]string{
		"nginx-proxy-manager": "homelab_network",
		"vaultwarden":         "homelab_security",
		"qbittorrent":         "homelab_media_automation",
		"immich-server":       "homelab_immich",
		"paperless":           "homelab_paperless",
		"moneymatter-db":      "homelab_budget_tracker",
		"cloudflared":         "homelab_cloudflare",
	}
	for id, project := range want {
		a, ok := c.Get(id)
		if !ok || a.Project() != project {
			t.Errorf("%s: project %v", id, a)
		}
	}
	if c.SharedNetwork() != "homelab" {
		t.Fatalf("shared network = %q", c.SharedNetwork())
	}
	immich, _ := c.Get("immich")
	if immich.ID != "immich-server" || !immich.Public() || immich.ProxyTarget() != "immich-server" {
		t.Fatalf("immich alias/public/proxy: %+v", immich.Meta)
	}
	if got := c.ExternalNetworks([]*App{immich}); len(got) != 1 || got[0] != "homelab" {
		t.Fatalf("external networks = %v", got)
	}
}

func TestBaselineAndOptional(t *testing.T) {
	c := load(t)
	base := map[string]bool{}
	for _, a := range c.Baseline() {
		base[a.ID] = true
	}
	for _, id := range []string{"nginx-proxy-manager", "crowdsec", "adguard-home", "vaultwarden", "immich-database", "paperless", "moneymatter-frontend", "cloudflared"} {
		if !base[id] {
			t.Errorf("%s should be in the baseline", id)
		}
	}
	for _, id := range []string{"sonarr", "qbittorrent", "homarr", "jellyfin"} {
		if base[id] {
			t.Errorf("%s should not be in the baseline", id)
		}
	}
	jf, ok := c.Get("jellyfin")
	if !ok || jf.Native() == nil || jf.ProxyTarget() != "host.docker.internal" || jf.WebContainerPort(nil) != 8096 {
		t.Fatalf("jellyfin native app: %+v", jf)
	}
	if qb, _ := c.Get("qbittorrent"); qb.ProxyTarget() != "gluetun" || !qb.Optional() {
		t.Fatal("qbittorrent should be optional and proxied through gluetun")
	}
	if npm, _ := c.Get("nginx-proxy-manager"); func() string { how, _ := npm.UpdatePolicy(); return how }() != "built" {
		t.Fatal("npm must be built, never pulled by the nightly update")
	}
	if mm, _ := c.Get("moneymatter-db"); func() string { how, _ := mm.UpdatePolicy(); return how }() != "manual" {
		t.Fatal("a database must be left out of the nightly update")
	}
}

func TestDocPaths(t *testing.T) {
	c := load(t)
	for id, want := range map[string]string{
		"sonarr":   "services/media automation/Sonarr.md",
		"jellyfin": "services/media/Jellyfin.md",
		"crowdsec": "services/security/CrowdSec.md",
	} {
		a, _ := c.Get(id)
		if got := c.DocPath(a); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}

func TestLookupByAlias(t *testing.T) {
	c := load(t)
	for alias, id := range map[string]string{"overseerr": "seerr", "Jellyseerr": "seerr", "moneymatter": "moneymatter-frontend", "paperless-ngx": "paperless"} {
		a, ok := c.Get(alias)
		if !ok || a.ID != id {
			t.Errorf("Get(%q) = %v, want %s", alias, a, id)
		}
	}
}

func TestValidateCatchesProblems(t *testing.T) {
	core, err := compose.Parse("/r/compose.yaml", []byte(`
name: homelab_core
x-homelab-categories: {media: Media, network: Network}
networks:
  default: {name: homelab, external: true}
services:
  app:
    image: a
    ports: ["${X_PORT}:80"]
    x-homelab: {name: App, category: media, web: 80, requires: [MISSING], dump: mysql}
  pub:
    image: p
    x-homelab: {name: Pub, category: media, web: false, public: true, releases: "https://github.com/o/r"}
  proxy:
    image: x
    x-homelab: {name: Proxy, category: network, web: 81, public: true}
  monitor:
    image: m
    x-homelab: {name: Monitor, category: media, web: 3001, public: true, admin: true}
  cams:
    image: c
    volumes:
      - type: tmpfs
        target: /tmp/cache
    x-homelab: {name: Cams, category: media, web: false, dump: "sqlite:/config/cams.db"}
  helper:
    image: h
    x-homelab: {name: Helper, category: media, web: false, goes_with: {app: "Helps it.", ghost: "Gone.", helper: "Itself.", monitor: ""}}
  twin:
    image: t
    x-homelab: {name: Twin, category: media, web: false, same_job: {app: "Both do it.", ghost: "Gone.", twin: "Itself.", monitor: " "}}
  keyed:
    image: k
    x-homelab: {name: Keyed, category: media, web: false, keys: [NO_SUCH_KEY], recovery: [NO_SUCH_PASS], keyfile: ../outside.xml}
  keeper:
    image: v
    volumes: [forgotten:/data, index:/index, both:/both, ./bound:/bound, "${DATA_ROOT}/x:/x"]
    x-homelab: {name: Keeper, category: media, web: false, archive: [both], rebuilds: [index, both, ghostvol]}
  covered:
    image: cv
    volumes: ["copied:/data", "near:/data/deep"]
    x-homelab: {name: Covered, category: media, web: false, dump: "sqlite:/data/deep/a.db"}
  db:
    image: postgres
    volumes: [db-data:/var/lib/postgresql/data]
    x-homelab: {name: DB, category: media, web: false, dump: postgres}
  hidden:
    image: hd
    x-homelab: {name: Hidden, category: media, web: 80, subdomain: hidden, tailnet_only: true, public: true}
  kept:
    image: kp
    x-homelab: {name: Kept, category: media, web: 80, subdomain: kept, tailnet_only: true, local: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	stack, err := compose.Parse("/r/stacks/s/compose.yaml", []byte(`
name: homelab_core
services:
  app:
    image: dup
    x-homelab: {name: Dup, category: media, web: false}
  lonely:
    image: l
    x-homelab: {name: Lonely, category: nope, web: 80, subdomain: app}
`))
	if err != nil {
		t.Fatal(err)
	}
	c := New(core, stack)
	var msgs []string
	for _, i := range c.Validate(map[string]bool{}) {
		msgs = append(msgs, i.String())
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{
		"defined in both compose.yaml and stacks/s/compose.yaml",
		"use the same project name",
		"requires MISSING",
		`dump "mysql"`,
		"X_PORT has no default",
		"pub: public apps need a web UI",
		`releases "https://github.com/o/r" is not a GitHub project`,
		"proxy is an admin app and must not be public",
		"monitor is an admin app and must not be public",
		"cams: its tmpfs volume at /tmp/cache stops the backup's SQLite copy",
		`category "nope"`,
		`joins neither the shared "homelab" network nor homelab-front`,
		`helper: goes_with names "ghost", not another app`,
		`helper: goes_with names "helper", not another app`,
		"helper: goes_with monitor says nothing on what it brings",
		`twin: same_job names "ghost", not another app`,
		`twin: same_job names "twin", not another app`,
		"twin: same_job monitor says nothing on why",
		"keyed: keys NO_SUCH_KEY is not in .env.example",
		"keyed: recovery NO_SUCH_PASS is not in .env.example",
		`keyed: keyfile "../outside.xml" must be a file in its own /config`,
		// Quality-loop D2: a named volume nothing backs up or rebuilds is said; a bind, a dump's, an archived or a
		// rebuilt one is not.
		`keeper: named volume "forgotten" is in no backup`,
		// A SQLite copy goes back into the closest mount above its file, so only that volume is covered; and one in no
		// mount could not be put back.
		`covered: named volume "copied" is in no backup`,
		"cams: dump /config/cams.db is in none of its volumes, so its copy could not be put back",
		`keeper: rebuilds lists "ghostvol", which is not a named volume of this service`,
		`keeper: "both" is both archived and rebuilt`,
		"hidden is kept to the tailnet (tailnet_only) and cannot also be public or local",
		"kept is kept to the tailnet (tailnet_only) and cannot also be public or local",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in:\n%s", want, all)
		}
	}
	for _, not := range []string{`"index" is in no backup`, `"near" is in no backup`, `"db-data" is in no backup`, `"./bound"`, `x" is in no backup`} {
		if strings.Contains(all, not) {
			t.Errorf("%s said, but it is backed up, rebuilt or a folder:\n%s", not, all)
		}
	}
}

// What goes with what: each suggestion names an app the catalog has, and
// says what it brings it.
func TestGoesWithPairs(t *testing.T) {
	c := load(t)
	n := 0
	for _, a := range c.Apps {
		for other, why := range a.Meta.GoesWith {
			n++
			if c.byID[other] == nil || strings.TrimSpace(why) == "" {
				t.Errorf("%s: goes_with %q: %q", a.ID, other, why)
			}
		}
	}
	if n < 13 {
		t.Errorf("only %d suggestions read from the compose files", n)
	}
}

// Two apps that do the same job are named from one side, with why, and
// each names an app the catalog has.
func TestSameJobPairs(t *testing.T) {
	c := load(t)
	n := 0
	for _, a := range c.Apps {
		for other := range a.Meta.SameJob {
			n++
			if c.byID[other] == nil {
				t.Errorf("%s: same_job %q is not in the catalog", a.ID, other)
			}
			if o := c.byID[other]; o != nil && o.Meta.SameJob[a.ID] != "" {
				t.Errorf("%s and %s name each other: say it once, from one side", a.ID, other)
			}
		}
	}
	if n < 8 {
		t.Errorf("only %d pairs read from the compose files", n)
	}
}

func TestNewerFormatIsRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("name: homelab_core\nx-homelab-format: 99\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); !errors.Is(err, ErrNewerFormat) {
		t.Fatalf("a newer layout: %v", err)
	}
}

func TestSmallBaseline(t *testing.T) {
	full := load(t)
	c := load(t)
	c.Shrink()
	got := map[string]bool{}
	for _, a := range c.Baseline() {
		got[a.ID] = true
	}
	for _, id := range []string{"duplicati", "ntfy", "uptime-kuma"} {
		if !got[id] {
			t.Errorf("%s left the small baseline", id)
		}
	}
	for _, id := range []string{"immich-server", "paperless", "vaultwarden", "nginx-proxy-manager", "adguard-home"} {
		if got[id] {
			t.Errorf("%s is still in the small baseline", id)
		}
	}
	if len(got) >= len(full.Baseline()) {
		t.Errorf("small baseline has %d apps, full %d", len(got), len(full.Baseline()))
	}

	dir := t.TempDir()
	if SmallBaseline(dir) {
		t.Error("a folder without the kit manifest is full")
	}
	os.WriteFile(filepath.Join(dir, ".homelab-kit.json"), []byte(`{"commit":"abc"}`), 0o644)
	if !SmallBaseline(dir) {
		t.Error("a kit folder before its .env is small")
	}
	os.WriteFile(filepath.Join(dir, ".env"), []byte("TZ=UTC\n"), 0o600)
	if SmallBaseline(dir) {
		t.Error("an existing .env without HOMELAB_BASELINE keeps the full baseline")
	}
	os.WriteFile(filepath.Join(dir, ".env"), []byte("HOMELAB_BASELINE=small\n"), 0o600)
	if !SmallBaseline(dir) {
		t.Error("HOMELAB_BASELINE=small")
	}
}

func TestOnSteamOSJellyfinIsTheContainer(t *testing.T) {
	c := load(t)
	native, ok := c.Get("jellyfin")
	if !ok || native.Native() == nil {
		t.Fatal("jellyfin is the native app off SteamOS")
	}
	if !conflicting(native, "jellyfin-container") {
		t.Error("the native Jellyfin and its container are not alternatives")
	}
	if a, ok := c.Get("jellyfin-container"); !ok || a.Native() != nil {
		t.Fatal("the container is in the catalog everywhere")
	}

	c.ForSteamOS()
	a, ok := c.Get("jellyfin")
	if !ok || a.ID != "jellyfin-container" || a.Native() != nil {
		t.Fatalf("on SteamOS jellyfin is %v, not the container", a)
	}
	for _, a := range c.Apps {
		if a.ID == "jellyfin" {
			t.Error("the native Jellyfin is still listed on SteamOS")
		}
	}
	b, _ := c.Bundle("movies")
	if b.Apps[0] != "jellyfin" {
		t.Fatalf("the movies pick is %v", b.Apps)
	}
	if a, _ := c.Get(b.Apps[0]); a.ID != "jellyfin-container" {
		t.Errorf("the movies pick installs %s on SteamOS", a.ID)
	}
	for _, issue := range c.Validate(nil) {
		if issue.Error && strings.Contains(issue.Message, "jellyfin") {
			t.Error(issue)
		}
	}

	// Load swaps them by itself on SteamOS.
	defer func(f func() bool) { onSteamOS = f }(onSteamOS)
	onSteamOS = func() bool { return true }
	if a, _ := load(t).Get("jellyfin"); a.ID != "jellyfin-container" {
		t.Errorf("Load on SteamOS: jellyfin is %s", a.ID)
	}
}

// A library folder from a folder setting (the media folder, downloads,
// photos, Kiwix's) may be on a drive, and Docker on Linux makes a missing
// bind folder empty where the drive should be, then starts the app on it.
// Each such bind says create_host_path: false, so the app waits for the
// drive (A drive comes back), and the install makes the folder instead.
// Backup sources (/source/...) are left: a missing one is only nothing to
// copy, and Duplicati must not wait on Jellyfin's folder.
func TestLibraryFoldersAreNotMadeByDocker(t *testing.T) {
	keys := []string{"${MEDIA_ROOT", "${DOWNLOADS_ROOT", "${IMMICH_UPLOAD_LOCATION", "${KIWIX_ZIM_ROOT"}
	n := 0
	for _, a := range load(t).Apps {
		for _, v := range a.Volumes {
			fromSetting := false
			for _, k := range keys {
				fromSetting = fromSetting || strings.HasPrefix(v.Source, k)
			}
			if !fromSetting || strings.HasPrefix(v.Target, "/source/") {
				continue
			}
			n++
			if !v.NoCreate {
				t.Errorf("%s: %s is made empty by Docker while its drive is away; write it as type: bind with bind.create_host_path: false", a.ID, v.Raw)
			}
		}
	}
	if n < 20 {
		t.Errorf("only %d library binds found: the test no longer sees the compose files' volumes", n)
	}
}

// Searching through the VPN (SEARCH_THROUGH_VPN, on unless off): while
// ProtonVPN's key is set, Prowlarr lives in Gluetun's network, so the proxy
// and the tailnet reach it there; off, or with no key, it is where it was.
func TestSearchThroughVPN(t *testing.T) {
	c := load(t)
	p, _ := c.Get("prowlarr")
	son, _ := c.Get("sonarr")
	for _, tc := range []struct {
		name string
		env  map[string]string
		vpn  bool
	}{
		{"key set, on by default", map[string]string{"PROTONVPN_WIREGUARD_PRIVATE_KEY": "k"}, true},
		{"key set, on", map[string]string{"PROTONVPN_WIREGUARD_PRIVATE_KEY": "k", "SEARCH_THROUGH_VPN": "on"}, true},
		{"turned off", map[string]string{"PROTONVPN_WIREGUARD_PRIVATE_KEY": "k", "SEARCH_THROUGH_VPN": "off"}, false},
		{"no key", map[string]string{}, false},
		{"key not filled in", map[string]string{"PROTONVPN_WIREGUARD_PRIVATE_KEY": "__REPLACE_ME__"}, false},
	} {
		lookup := compose.MapLookup(tc.env)
		want := map[bool]string{true: "gluetun", false: "prowlarr"}[tc.vpn]
		if SearchThroughVPN(lookup) != tc.vpn || p.ProxyTargetFor(lookup) != want || son.ProxyTargetFor(lookup) != "sonarr" {
			t.Errorf("%s: vpn %v, prowlarr at %q", tc.name, SearchThroughVPN(lookup), p.ProxyTargetFor(lookup))
		}
	}
	if SearchThroughVPN(nil) || p.ProxyTargetFor(nil) != "prowlarr" {
		t.Error("no settings at all: searching from home, as before")
	}
}

// DroppedNeedle refuses its SQLite database on a folder shared from the Mac (OrbStack's virtiofs: "SQLite needs a
// local disk", Dec 18 on the Mac), so its /app/cache is a named volume on the runtime's own disk, and its database
// there is dumped each night.
func TestDroppedNeedlesDatabaseIsOnAVolume(t *testing.T) {
	c, err := Load(repoRoot())
	if err != nil {
		t.Fatal(err)
	}
	a, ok := c.Get("droppedneedle")
	if !ok {
		t.Fatal("no droppedneedle")
	}
	found := false
	for _, v := range a.Volumes {
		if v.Target == "/app/cache" {
			found = true
			if !namedVolume(v) {
				t.Fatalf("/app/cache is %q, a folder shared from the host", v.Source)
			}
		}
	}
	if !found || a.Meta.Dump != "sqlite:/app/cache/library.db" {
		t.Fatalf("its database: volume %v, dump %q", found, a.Meta.Dump)
	}
}

// RomM showed a question mark for every game on the owner's Mac (Dec 21): with
// no IGDB or ScreenScraper account it had no source of covers at all. It now
// asks LaunchBox and Hasheous, which need none, and keeps LaunchBox's games
// database (SQLite) in a volume it can fetch again, not a folder shared from
// the Mac, and out of the backup.
func TestRommFetchesCoversWithoutAnAccount(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(), "stacks", "romm", "compose.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Services map[string]struct {
			Environment map[string]string `yaml:"environment"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	env := f.Services["romm"].Environment
	for _, k := range []string{"LAUNCHBOX_API_ENABLED", "ENABLE_SCHEDULED_UPDATE_LAUNCHBOX_METADATA", "HASHEOUS_API_ENABLED"} {
		if env[k] != "true" {
			t.Errorf("%s is %q", k, env[k])
		}
	}
	c, err := Load(repoRoot())
	if err != nil {
		t.Fatal(err)
	}
	a, ok := c.Get("romm")
	if !ok {
		t.Fatal("no romm")
	}
	for _, v := range a.Volumes {
		if v.Target == "/romm/launchbox" {
			if !namedVolume(v) || !slices.Contains(a.Meta.Rebuilds, v.Source) {
				t.Fatalf("LaunchBox's database: %q, rebuilds %v", v.Source, a.Meta.Rebuilds)
			}
			return
		}
	}
	t.Fatal("LaunchBox's database is inside the container: gone at every update")
}

// intelOnly are the images made for Intel alone (asked of the registries in
// December 2026). Each names its platform: Docker on ARM (Apple Silicon)
// refuses to download it otherwise, and a move there names its app by it.
var intelOnly = regexp.MustCompile(`postgis/postgis:|letehaha/budget-tracker-`)

func TestIntelOnlyImagesNameTheirPlatform(t *testing.T) {
	found := 0
	for _, a := range load(t).Apps {
		if !intelOnly.MatchString(a.Image) {
			continue
		}
		found++
		if !strings.Contains(a.Platform, "linux/amd64") {
			t.Errorf("%s: %s is made for Intel only, with no platform: linux/amd64", a.ID, a.Image)
		}
	}
	if found != 3 {
		t.Errorf("%d Intel-only images, want 3: an image that changed may not be one any more", found)
	}
}
