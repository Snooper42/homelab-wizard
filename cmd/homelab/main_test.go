package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/battery"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/diskhealth"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/npm"
	"github.com/Snooper42/homelab-wizard/internal/npm/npmtest"
	"github.com/Snooper42/homelab-wizard/internal/ports"
	"github.com/Snooper42/homelab-wizard/internal/releases"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// freePorts reports every host port as free, so end-to-end plans are the
// same on any machine (CI runners hold port 53 and refuse 80 and 443).
type freePorts struct{}

func (freePorts) Free(string, int, string) bool { return true }

func TestMain(m *testing.M) {
	if asFakeCommand() {
		return
	}
	newProber = func() ports.Prober { return freePorts{} }
	desktopNotify = func(context.Context, string, string) error { return nil }
	installJobs = func(context.Context, *homelab) error { return nil }
	releases.API = "http://127.0.0.1:1" // never GitHub
	// The internet's DNS, never 1.1.1.1: every name is unknown unless
	// FAKE_PUBLIC_DNS says otherwise (host=ip,ip;host=ip), which commands
	// this binary starts inherit.
	publicLookup = fakePublicLookup
	// The tests' stand-in docker answers every read, never a real engine's
	// socket (a CI runner has one); the commands they start inherit it.
	os.Setenv("DOCKER_API", "off")
	// The stand-ins this binary starts (docker, the CLI) are this test binary again. Under -race each one waits a
	// second as it exits, the race runtime's default (atexit_sleep_ms), which was most of the package's time (an
	// hour and more, at about a second a docker call). A race in one is still reported as it happens.
	os.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
	// A command that runs another through this binary (upgrade's up, the
	// phone's actions) gets the test binary: with this set, it answers as
	// the CLI.
	if os.Getenv(asCLI) == "1" {
		os.Exit(run(context.Background(), ui.New(), os.Args[1:]))
	}
	os.Exit(m.Run())
}

// asCLI makes this test binary answer as the homelab CLI (TestMain).
const asCLI = "HOMELAB_TEST_AS_CLI"

// fakeDocker puts a `docker` on PATH that serves the given containers,
// keeps networks in a folder, answers pg_dumpall, and records every call
// (fakeDockerMain, in fakebin_test.go).
func fakeDocker(t *testing.T, ctrs []docker.FakeContainer) (callsLog string) {
	t.Helper()
	dir := t.TempDir()
	fake := &docker.FakeRunner{Containers: ctrs}
	ids, _ := fake.Output(context.Background(), "docker", "ps")
	inspect, _ := fake.Output(context.Background(), "docker", "inspect")
	info, _ := fake.Output(context.Background(), "docker", "info")
	for name, data := range map[string][]byte{"ids.txt": ids, "inspect.json": inspect, "info.json": info} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(fakeBinDir, dir)
	installFake(t, dir, "docker")
	return filepath.Join(dir, "calls.log")
}

func repoDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

// repoCopy makes a throwaway homelab with the real compose files, an .env
// built from the given lines, and a mounted "media drive".
func repoCopy(t *testing.T, env ...string) (root, media string) {
	t.Helper()
	src := repoDir()
	root, media = t.TempDir(), t.TempDir()
	files, _ := filepath.Glob(filepath.Join(src, "stacks", "*", "compose.yaml"))
	parts, _ := filepath.Glob(filepath.Join(src, "compose", "*.yaml"))
	files = append(files, parts...)
	files = append(files, filepath.Join(src, "compose.yaml"), filepath.Join(src, ".env.example"), filepath.Join(src, "VERSION"), filepath.Join(src, "config", "crowdsec", "acquis.yaml"), filepath.Join(src, "config", "kiwix", "library.xml"), filepath.Join(src, "config", "frigate", "config.yml"))
	for _, f := range files {
		rel, _ := filepath.Rel(src, f)
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755)
		if err := os.WriteFile(filepath.Join(root, rel), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env = append([]string{"MEDIA_ROOT=" + media, "IMMICH_UPLOAD_LOCATION=" + filepath.Join(media, "photos"), "DOWNLOADS_ROOT=" + filepath.Join(media, "downloads"), "BACKUP_DESTINATION=" + t.TempDir()}, env...)
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte(strings.Join(env, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, media
}

func homelabCmd(t *testing.T, root, input string, args ...string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	u := &ui.UI{Out: &out, In: bufio.NewReader(strings.NewReader(input))}
	code := run(context.Background(), u, append([]string{"--root", root}, args...))
	return out.String(), code
}

func readCalls(t *testing.T, path string) string {
	t.Helper()
	data, _ := os.ReadFile(path)
	return string(data)
}

// A homelab from before the agent ran the nightly updates still has
// Watchtower's container: up removes it, and its image.
func TestUpRemovesWatchtower(t *testing.T) {
	calls := fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_system-watchtower-1", Image: "nickfedor/watchtower:1.23.2", Running: true, Project: "homelab_system", Service: "watchtower"},
	})
	root, _ := repoCopy(t)
	out, code := homelabCmd(t, root, "", "up", "--apply")
	if code != 0 || !strings.Contains(out, "removed homelab_system-watchtower-1: the background agent runs the nightly updates now") {
		t.Fatalf("up (exit %d):\n%s", code, out)
	}
	if log := readCalls(t, calls); !strings.Contains(log, "rm --force id0") || !strings.Contains(log, "image rm nickfedor/watchtower:1.23.2") {
		t.Errorf("docker calls:\n%s", log)
	}
	// A preview removes nothing.
	calls = fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_system-watchtower-1", Image: "nickfedor/watchtower:1.23.2", Running: true, Project: "homelab_system", Service: "watchtower"},
	})
	homelabCmd(t, root, "", "up")
	if strings.Contains(readCalls(t, calls), "rm --force") {
		t.Error("a preview removed Watchtower")
	}
}

// The agent's nightly run: update --all --nightly updates without asking
// GitHub for each app's notes, and tells the phone what it did.
func TestNightlyUpdateAlerts(t *testing.T) {
	var shown []string
	saved := desktopNotify
	desktopNotify = func(_ context.Context, title, body string) error { shown = append(shown, title+": "+body); return nil }
	t.Cleanup(func() { desktopNotify = saved })
	fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "ntfy"},
	})
	root, _ := repoCopy(t, "TUNNEL_TOKEN=")
	if out, code := homelabCmd(t, root, "", "update", "ntfy", "--nightly", "--apply"); code == 0 || !strings.Contains(out, "--nightly goes with --all") {
		t.Fatalf("--nightly without --all (exit %d):\n%s", code, out)
	}
	out, code := homelabCmd(t, root, "", "update", "--all", "--nightly", "--apply")
	if code != 0 {
		t.Fatalf("update --all --nightly (exit %d):\n%s", code, out)
	}
	if strings.Contains(out, "What is new") {
		t.Errorf("the nightly run asked for release notes:\n%s", out)
	}
	// The fake gives ntfy a new image: it was updated, and the alert says so.
	if len(shown) != 1 || !strings.Contains(shown[0], "apps updated tonight: Updated: ntfy.") {
		t.Fatalf("the night's alert: %q", shown)
	}
	shown = nil
	h := &homelab{root: root, envFile: filepath.Join(root, ".env"), ui: &ui.UI{Out: io.Discard}, catalog: catalogOf(t)}
	h.nightlyAlert(context.Background(), nil, nil)
	h.nightlyAlert(context.Background(), []string{"ntfy", "vikunja"}, nil)
	h.nightlyAlert(context.Background(), []string{"ntfy"}, []string{"immich-server"})
	if len(shown) != 2 || !strings.Contains(shown[0], "apps updated tonight: Updated: ntfy, Vikunja.") ||
		!strings.Contains(shown[1], "did not finish") || !strings.Contains(shown[1], "Not updated: Immich.") {
		t.Errorf("alerts (a night with nothing new sends none): %q", shown)
	}
}

func TestUpStartsTheBaselineAcrossProjects(t *testing.T) {
	calls := fakeDocker(t, nil)
	root, media := repoCopy(t)

	out, code := homelabCmd(t, root, "", "up")
	if code != 0 || !strings.Contains(out, "Preview only") {
		t.Fatalf("up without --apply outside a terminal must only preview (exit %d):\n%s", code, out)
	}
	if strings.Contains(readCalls(t, calls), "compose --project-directory") {
		t.Fatal("a preview must not start anything")
	}

	out, code = homelabCmd(t, root, "", "up", "--apply")
	if code != 0 {
		t.Fatalf("up exit %d:\n%s", code, out)
	}
	if !strings.Contains(out, "cloudflared") || !strings.Contains(out, "set TUNNEL_TOKEN in .env first") {
		t.Errorf("the tunnel should wait for its token:\n%s", out)
	}
	log := readCalls(t, calls)
	for _, want := range []string{
		"network create homelab",
		"-p homelab_network --env-file " + filepath.Join(root, ".env") + " up --detach --no-recreate nginx-proxy-manager adguard-home",
		"-p homelab_security --env-file " + filepath.Join(root, ".env") + " up --detach --no-recreate crowdsec vaultwarden uptime-kuma ntfy",
		"-p homelab_media --env-file " + filepath.Join(root, ".env") + " up --detach --no-recreate navidrome feishin audiobookshelf calibre-web komga",
		"-p homelab_budget_tracker",
		"-p homelab_immich",
		"-p homelab_paperless",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in docker calls:\n%s", want, log)
		}
	}
	if strings.Contains(log, "homelab_cloudflare") || strings.Contains(log, "--profile optional") {
		t.Errorf("only the baseline should start:\n%s", log)
	}
	for _, dir := range []string{filepath.Join(root, "data", "appdata", "vaultwarden"), filepath.Join(root, "appdata", "paperless", "consume"), filepath.Join(media, "music")} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("%s was not created", dir)
		}
	}
	env, _ := envfile.Load(filepath.Join(root, ".env"))
	if v, _ := env.Get("PAPERLESS_SECRET_KEY"); envfile.Placeholder.MatchString(v) || len(v) != 64 {
		t.Fatalf("secrets should be generated, got %q", v)
	}
}

func TestInstallSkipsRunningApps(t *testing.T) {
	calls := fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_media_automation-sonarr-1", Image: "lscr.io/linuxserver/sonarr", Running: true, Project: "homelab_media_automation", Service: "sonarr"},
		{Name: "radarr", Image: "hotio/radarr", Running: true},
	})
	root, _ := repoCopy(t)
	out, code := homelabCmd(t, root, "", "install", "sonarr", "radarr", "overseerr", "lidarr", "--apply")
	if code != 0 {
		t.Fatalf("install exit %d:\n%s", code, out)
	}
	for _, want := range []string{"overseerr is provided by seerr", "already running", `already running as container "radarr"`} {
		if !strings.Contains(out, want) {
			t.Errorf("output is missing %q:\n%s", want, out)
		}
	}
	if log := readCalls(t, calls); !strings.Contains(log, "--profile optional up --detach --no-recreate lidarr seerr") {
		t.Fatalf("compose was not called as expected:\n%s", log)
	}
}

func TestDomainSetupEndToEnd(t *testing.T) {
	fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_network-nginx-proxy-manager-1", Image: "homelab/nginx-proxy-manager-crowdsec", Running: true, Project: "homelab_network", Service: "nginx-proxy-manager"},
		{Name: "homelab_network-adguard-home-1", Image: "adguard/adguardhome", Running: true, Project: "homelab_network", Service: "adguard-home"},
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server", Running: true, Project: "homelab_security", Service: "vaultwarden"},
		{Name: "homelab_immich-immich-server-1", Image: "ghcr.io/immich-app/immich-server:v3", Running: true, Project: "homelab_immich", Service: "immich-server"},
		{Name: "homelab_security-uptime-kuma-1", Image: "louislam/uptime-kuma:2", Running: true, Project: "homelab_security", Service: "uptime-kuma"},
	})
	npmSrv := npmtest.NewFakeServer("homelab@example.com", "npm-pw")
	defer npmSrv.Close()

	rewrites := map[string]string{}
	agSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, _ := r.BasicAuth(); u != "admin" || p != "ag-pw" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/control/rewrite/list":
			var list []map[string]string
			for d, a := range rewrites {
				list = append(list, map[string]string{"domain": d, "answer": a})
			}
			_ = json.NewEncoder(w).Encode(list)
		case "/control/rewrite/add":
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			rewrites[in["domain"]] = in["answer"]
		}
	}))
	defer agSrv.Close()

	var ingress []map[string]any
	dns := map[string]string{}
	home := map[string]map[string]any{} // the DNS-only *.domain record
	cfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok := func(v any) { _ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": v}) }
		body, _ := io.ReadAll(r.Body)
		switch {
		case strings.HasSuffix(r.URL.Path, "/configurations") && r.Method == http.MethodGet:
			ok(map[string]any{"config": map[string]any{"ingress": ingress}})
		case strings.HasSuffix(r.URL.Path, "/configurations") && r.Method == http.MethodPut:
			var in struct {
				Config struct {
					Ingress []map[string]any `json:"ingress"`
				} `json:"config"`
			}
			_ = json.Unmarshal(body, &in)
			ingress = in.Config.Ingress
			ok(nil)
		case r.URL.Path == "/zones":
			ok([]map[string]string{{"id": "z1"}})
		case r.URL.Path == "/zones/z1/dns_records" && r.Method == http.MethodGet:
			name := r.URL.Query().Get("name")
			if rec, ok2 := home[name]; ok2 {
				ok([]map[string]any{rec})
				return
			}
			if target, ok2 := dns[name]; ok2 {
				ok([]map[string]any{{"id": name, "type": "CNAME", "content": target, "proxied": true}})
				return
			}
			ok([]any{})
		case r.URL.Path == "/zones/z1/dns_records" && r.Method == http.MethodPost:
			var rec map[string]any
			_ = json.Unmarshal(body, &rec)
			if rec["type"] == "A" {
				rec["id"] = "home"
				home[rec["name"].(string)] = rec
			} else {
				dns[rec["name"].(string)] = rec["content"].(string)
			}
			ok(rec)
		default:
			w.WriteHeader(404)
		}
	}))
	defer cfSrv.Close()
	cloudflareAPI = cfSrv.URL
	defer func() { cloudflareAPI = "https://api.cloudflare.com/client/v4" }()

	npmURL, _ := url.Parse(npmSrv.URL)
	agURL, _ := url.Parse(agSrv.URL)
	// Immich already has its administrator, so it may go on the internet
	// (an Immich no one has signed up to stays off it: claim.go).
	immichSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"isInitialized":true}`))
	}))
	defer immichSrv.Close()
	immichURL, _ := url.Parse(immichSrv.URL)
	token := base64.StdEncoding.EncodeToString([]byte(`{"a":"acct","t":"tun-1","s":"c2VjcmV0"}`))
	root, _ := repoCopy(t, "IMMICH_PORT="+immichURL.Port(),
		"NPM_ADMIN_PORT="+npmURL.Port(), "NPM_API_EMAIL=homelab@example.com", "NPM_API_PASSWORD=npm-pw",
		"ADGUARD_PORT="+agURL.Port(), "ADGUARD_USER=admin", "ADGUARD_PASSWORD=ag-pw",
		"TUNNEL_TOKEN="+token, "CLOUDFLARE_API_TOKEN=cf-token", "HOMELAB_DOMAIN=example.com")

	out, code := homelabCmd(t, root, "", "domain", "setup", "Example.com", "--ip", "192.168.1.10", "--dry-run", "--ssl=false")
	if code != 0 || !strings.Contains(out, "http://photos.example.com") || !strings.Contains(out, "AdGuard Home: *.example.com → 192.168.1.10") {
		t.Fatalf("dry run exit %d:\n%s", code, out)
	}
	// With a Cloudflare token the certificate comes along by default.
	if out, _ = homelabCmd(t, root, "", "domain", "setup", "example.com", "--ip", "192.168.1.10", "--dry-run"); !strings.Contains(out, "https://photos.example.com") || !strings.Contains(out, "Cloudflare DNS: *.example.com → 192.168.1.10") {
		t.Fatalf("dry run with a Cloudflare token should plan https and the home record:\n%s", out)
	}
	if len(npmSrv.Hosts) != 0 || len(rewrites) != 0 || len(dns) != 0 || len(home) != 0 {
		t.Fatal("a dry run must not change anything")
	}

	// After an install, --auto waits for Set up the domain (no certificate yet).
	if out, code = homelabCmd(t, root, "", "domain", "setup", "--auto", "--apps", "vaultwarden"); code != 0 || !strings.Contains(out, "once Setup › Set up the domain has run") || len(npmSrv.Hosts) != 0 {
		t.Fatalf("auto before setup (exit %d, %d hosts):\n%s", code, len(npmSrv.Hosts), out)
	}

	// The household keeps Vaultwarden home only: no hostname of it in the tunnel.
	if err := applist.HomeOnly.Set(root, "vaultwarden", true); err != nil {
		t.Fatal(err)
	}
	// Mealie was installed once: its address, as setup made it, is left
	// over and answers 502 (the owner's Mac, Dec 2).
	npmClient := npm.New(npmSrv.URL)
	if err := npmClient.Login(context.Background(), "homelab@example.com", "npm-pw"); err != nil {
		t.Fatal(err)
	}
	mealieApp, _ := catalogOf(t).Get("mealie")
	for _, r := range domain.Routes([]*catalog.App{mealieApp}, "example.com", compose.MapLookup(nil)) {
		if _, err := npmClient.CreateProxyHost(context.Background(), npm.ProxyHost{DomainNames: []string{r.Host}, ForwardHost: r.ForwardHost, ForwardPort: r.ForwardPort}); err != nil {
			t.Fatal(err)
		}
	}
	out, code = homelabCmd(t, root, "", "domain", "setup", "example.com", "--ip", "192.168.1.10", "--apply")
	if code != 0 || !strings.Contains(out, "home only, kept off the internet: Vaultwarden") {
		t.Fatalf("domain setup exit %d:\n%s", code, out)
	}
	if !strings.Contains(out, "removed mealie.example.com: that app is no longer installed") {
		t.Errorf("Mealie's leftover address not removed:\n%s", out)
	}
	for _, h := range npmSrv.Hosts {
		if h.DomainNames[0] == "mealie.example.com" {
			t.Errorf("Mealie's address is still there: %+v", h)
		}
	}
	hosts := map[string]string{}
	for _, h := range npmSrv.Hosts {
		hosts[h.DomainNames[0]] = h.ForwardHost
		if h.CertificateID == 0 || !h.SSLForced {
			t.Errorf("%s should use the wildcard certificate", h.DomainNames[0])
		}
		if h.DomainNames[0] == "homelab.example.com" {
			// The phone companion's host vouches for https itself (N25): the
			// tunnel never carries it, so it trusts no client's word, and it
			// sends the key now saved in .env.
			key := envValue(t, root, "COMPANION_PROXY_KEY")
			if h.TrustForwardedProto || len(key) < 24 || !strings.Contains(h.AdvancedConfig, `"`+key+`"`) {
				t.Errorf("the companion's host should carry the key saved in .env (%q), not trust X-Forwarded-Proto: %+v", key, h)
			}
			continue
		}
		if !h.TrustForwardedProto {
			t.Errorf("%s should trust X-Forwarded-Proto from the tunnel", h.DomainNames[0])
		}
	}
	if _, ok := hosts["homelab.example.com"]; !ok {
		t.Errorf("no proxy host for the phone companion (all: %v)", hosts)
	}
	for host, target := range map[string]string{
		"photos.example.com":    "immich-server",
		"passwords.example.com": "vaultwarden",
		"uptime.example.com":    "uptime-kuma",
		"npm.example.com":       "nginx-proxy-manager",
		"jellyfin.example.com":  "host.docker.internal",
	} {
		if hosts[host] != target {
			t.Errorf("%s -> %q, want %s (all: %v)", host, hosts[host], target, hosts)
		}
	}
	if rewrites["*.example.com"] != "192.168.1.10" {
		t.Errorf("AdGuard rewrites: %v", rewrites)
	}
	public := map[string]bool{}
	for _, r := range ingress {
		if h, ok := r["hostname"].(string); ok {
			public[h] = true
			if r["service"] != "http://nginx-proxy-manager:80" {
				t.Errorf("%s should go through the proxy, got %v", h, r["service"])
			}
		}
	}
	if !public["photos.example.com"] || public["passwords.example.com"] || public["uptime.example.com"] || public["npm.example.com"] {
		t.Errorf("only public apps not kept home only belong in the tunnel: %v", public)
	}
	if hosts["passwords.example.com"] != "vaultwarden" {
		t.Error("a home-only app still opens at home through the proxy")
	}
	if dns["photos.example.com"] != "tun-1.cfargotunnel.com" {
		t.Errorf("dns: %v", dns)
	}
	// Every name leads home from any DNS server, a VPN's too.
	if rec := home["*.example.com"]; rec["content"] != "192.168.1.10" || rec["proxied"] != false {
		t.Errorf("home record: %v", home)
	}
	if saved := domain.LoadHome(domain.HomePath(root)); saved.Address != "192.168.1.10" || !saved.AdGuard || !saved.Cloudflare {
		t.Errorf("the watchdog should know the home address: %+v", saved)
	}

	// Re-running changes nothing.
	out, code = homelabCmd(t, root, "", "domain", "setup", "example.com", "--ip", "192.168.1.10", "--apply")
	if code != 0 || strings.Contains(out, "created") || !strings.Contains(out, "unchanged") || !strings.Contains(out, "ingress unchanged") {
		t.Fatalf("second run exit %d:\n%s", code, out)
	}

	// A home-only list that can't be read publishes nothing: it isn't taken
	// as an empty one, and it isn't overwritten.
	list := applist.HomeOnly.Path(root)
	saved, _ := os.ReadFile(list)
	if err := os.WriteFile(list, []byte(`{"apps": ["vaultwar`), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code = homelabCmd(t, root, "", "domain", "setup", "example.com", "--ip", "192.168.1.10", "--apply")
	for _, r := range ingress {
		if r["hostname"] == "passwords.example.com" {
			t.Errorf("a home-only app was published while its list couldn't be read (exit %d):\n%s", code, out)
		}
	}
	if code == 0 || !strings.Contains(out, "home-only.json") {
		t.Errorf("an unreadable home-only list should stop Set up the domain (exit %d):\n%s", code, out)
	}
	if out, code = homelabCmd(t, root, "", "away", "off", "immich"); code == 0 {
		t.Errorf("away off over an unreadable list (exit %d):\n%s", code, out)
	}
	if data, _ := os.ReadFile(list); string(data) != `{"apps": ["vaultwar` {
		t.Errorf("the unreadable list was overwritten: %s", data)
	}
	if err := os.WriteFile(list, saved, 0o600); err != nil {
		t.Fatal(err)
	}

	// A newly installed app gets its host by itself, without a prompt.
	n := len(npmSrv.Hosts)
	for id, h := range npmSrv.Hosts {
		if h.DomainNames[0] == "uptime.example.com" {
			delete(npmSrv.Hosts, id)
		}
	}
	out, code = homelabCmd(t, root, "", "domain", "setup", "--auto", "--apps", "uptime-kuma")
	if code != 0 || len(npmSrv.Hosts) != n || !strings.Contains(out, "https://uptime.example.com") {
		t.Fatalf("auto after setup (exit %d, %d of %d hosts):\n%s", code, len(npmSrv.Hosts), n, out)
	}
}

func TestBackupWritesVerifiedFiles(t *testing.T) {
	calls := fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_paperless-paperless-db-1", Image: "postgres:18", Running: true, Project: "homelab_paperless", Service: "paperless-db"},
		{Name: "homelab_budget_tracker-moneymatter-backend-1", Image: "letehaha/budget-tracker-be:sha-f862f3d", Running: true, Project: "homelab_budget_tracker", Service: "moneymatter-backend"},
	})
	root, _ := repoCopy(t)
	// The homelab's own records, outside every Duplicati source.
	for rel, content := range map[string]string{"phones.json": `{"phones":[]}`, "sso/karakeep.env": "OAUTH_CLIENT_SECRET=s"} {
		p := filepath.Join(root, "data", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, code := homelabCmd(t, root, "", "backup", "--apply")
	if code != 0 {
		t.Fatalf("backup exit %d:\n%s", code, out)
	}
	for _, rel := range []string{"phones.json", "sso/karakeep.env"} {
		if _, err := os.Stat(filepath.Join(root, "recovery-staging", "secrets", "data", filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s should be copied into recovery-staging/secrets/data: %v\n%s", rel, err, out)
		}
	}
	dumps, _ := filepath.Glob(filepath.Join(root, "recovery-staging", "databases", "paperless-db", "paperless-db-*.sql.gz"))
	if len(dumps) != 1 || !strings.Contains(out, "immich-database (not installed, skipped)") {
		t.Fatalf("dumps %v\n%s", dumps, out)
	}
	if _, err := os.Stat(filepath.Join(root, "recovery-staging", "secrets", "homelab.env")); err != nil {
		t.Fatal(".env should be copied into recovery-staging/secrets")
	}
	archives, _ := filepath.Glob(filepath.Join(root, "recovery-staging", "volumes", "moneymatter-attachments", "moneymatter-attachments-*.tar.gz"))
	if len(archives) != 1 || !strings.Contains(readCalls(t, calls), "run --rm --cpu-shares 256 -v homelab_budget_tracker_moneymatter-attachments:/data:ro alpine:3 tar czf - -C /data .") {
		t.Fatalf("attachments archive: %v\n%s", archives, out)
	}
	// Tonight, for Backups' fourteen nights (quality-loop Q4 (a)): each app copied says so; one not installed isn't there.
	nights := backup.LoadNights(backup.NightsPath(root))
	if len(nights) != 1 || nights[0].Apps["paperless-db"] != backup.NightCopied || nights[0].Apps["moneymatter-attachments"] != "" {
		t.Errorf("tonight's results: %+v", nights)
	}
	if _, ok := nights[0].Apps["immich-database"]; ok {
		t.Errorf("an app not installed has a result: %+v", nights[0].Apps)
	}
}

func TestBackupFailsWhenADatabaseIsStopped(t *testing.T) {
	fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_paperless-paperless-db-1", Image: "postgres:18", Running: false, Project: "homelab_paperless", Service: "paperless-db"},
	})
	root, _ := repoCopy(t)
	out, code := homelabCmd(t, root, "", "backup", "--apply")
	if code == 0 || !strings.Contains(out, "paperless-db is not running: not backed up") {
		t.Fatalf("a stopped database must fail the backup, exit %d:\n%s", code, out)
	}
	if nights := backup.LoadNights(backup.NightsPath(root)); len(nights) != 1 || nights[0].Apps["paperless-db"] != backup.NightStopped {
		t.Errorf("a stopped database's night: %+v", nights)
	}
	if _, code := homelabCmd(t, root, "", "backup", "--apply", "--keep", "0"); code == 0 {
		t.Fatal("--keep 0 would delete the dump just made")
	}
}

func TestValidateAndUsage(t *testing.T) {
	root := repoDir()
	if out, code := homelabCmd(t, root, "", "validate"); code != 0 {
		t.Fatalf("validate failed:\n%s", out)
	}
	if out, code := homelabCmd(t, root, "", "frobnicate"); code != 2 || !strings.Contains(out, "unknown command") {
		t.Fatalf("unknown command: %d %s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "apps", "--category", "media-automation"); code != 0 || !strings.Contains(out, "sonarr") || strings.Contains(out, "jellyfin") {
		t.Fatalf("apps --category media-automation:\n%s", out)
	}
}

func TestJSONInstallWithFormSettings(t *testing.T) {
	calls := fakeDocker(t, nil)
	root, _ := repoCopy(t)
	out, code := homelabCmd(t, root, "# from the form\nPROTONVPN_WIREGUARD_PRIVATE_KEY=s3cret\n", "--json", "install", "qbittorrent", "--set-stdin", "--apply")
	if code != 0 {
		t.Fatalf("install exit %d:\n%s", code, out)
	}
	if strings.Contains(out, "s3cret") {
		t.Fatalf("output echoes the secret:\n%s", out)
	}
	var types []string
	var plan struct {
		Data struct {
			Start []string `json:"start"`
			Added map[string]string
			Env   []struct{ Key, Value string }
		}
	}
	steps := 0
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var msg struct {
			Type string
			Data json.RawMessage
		}
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("not JSON: %q", line)
		}
		types = append(types, msg.Type)
		switch msg.Type {
		case "plan":
			_ = json.Unmarshal([]byte(line), &plan)
		case "progress":
			steps++
		}
	}
	if types[0] != "plan" || types[len(types)-1] != "done" || steps != 8 {
		t.Fatalf("message types %v", types)
	}
	if strings.Join(plan.Data.Start, ",") != "gluetun,qbittorrent" || plan.Data.Added["gluetun"] != "qbittorrent" {
		t.Fatalf("plan %+v", plan.Data)
	}
	env, _ := os.ReadFile(filepath.Join(root, ".env"))
	if !strings.Contains(string(env), "PROTONVPN_WIREGUARD_PRIVATE_KEY=s3cret") {
		t.Fatalf(".env is missing the setting:\n%s", env)
	}
	if log := readCalls(t, calls); !strings.Contains(log, "up --detach --no-recreate gluetun qbittorrent") {
		t.Fatalf("compose was not called as expected:\n%s", log)
	}

	out, code = homelabCmd(t, root, "", "--json", "apps")
	if code != 0 || !strings.Contains(out, `"token":"stack:immich"`) || !strings.Contains(out, `"token":"@arr"`) {
		t.Fatalf("apps exit %d, presets missing:\n%.400s", code, out)
	}
	out, code = homelabCmd(t, root, "", "--json", "install", "stack:paperless")
	if code != 0 || !strings.HasSuffix(strings.TrimSpace(out), `{"schema":1,"type":"preview"}`) || !strings.Contains(out, `"requested":["paperless"`) {
		t.Fatalf("install without --apply exit %d:\n%s", code, out)
	}
}

func TestAdoptStopsTheOldContainerAndStartsTheApp(t *testing.T) {
	calls := fakeDocker(t, []docker.FakeContainer{
		{Name: "vaultwarden", Image: "vaultwarden/server:latest", Running: true},
	})
	root, _ := repoCopy(t)
	out, code := homelabCmd(t, root, "", "adopt", "vaultwarden")
	if code != 0 || !strings.Contains(out, "from container vaultwarden") || !strings.Contains(out, "Preview only") {
		t.Fatalf("preview exit %d:\n%s", code, out)
	}
	if log := readCalls(t, calls); strings.Contains(log, "stop") {
		t.Fatalf("the preview stopped something:\n%s", log)
	}
	out, code = homelabCmd(t, root, "", "adopt", "vaultwarden", "--apply")
	if code != 0 || !strings.Contains(out, "To go back: homelab remove vaultwarden --apply, then docker start vaultwarden") {
		t.Fatalf("adopt exit %d:\n%s", code, out)
	}
	// The fake keeps reporting the old container as running, so the install
	// that follows skips it; on a real engine the stopped container frees it.
	if log := readCalls(t, calls); !strings.Contains(log, "stop vaultwarden") || !strings.Contains(out, "Start in the homelab") {
		t.Fatalf("docker was not called as expected:\n%s\n%s", log, out)
	}
}

func TestParseSize(t *testing.T) {
	for in, want := range map[string]float64{"512KiB": 512 << 10, "1.5GiB": 1.5 * (1 << 30), "300MB": 300e6, " 20MiB ": 20 << 20, "0B": 0, "junk": 0} {
		if got := parseSize(in); got != want {
			t.Errorf("parseSize(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestSignupsCloseRecreatesVaultwarden(t *testing.T) {
	calls := fakeDocker(t, nil)
	root, _ := repoCopy(t, "VAULTWARDEN_SIGNUPS_ALLOWED=true")
	if out, code := homelabCmd(t, root, "", "signups", "close"); code != 0 {
		t.Fatalf("close exit %d:\n%s", code, out)
	}
	env, _ := os.ReadFile(filepath.Join(root, ".env"))
	if !strings.Contains(string(env), "VAULTWARDEN_SIGNUPS_ALLOWED=false") {
		t.Fatalf(".env:\n%s", env)
	}
	if log := readCalls(t, calls); !strings.Contains(log, "up --detach vaultwarden") {
		t.Fatalf("vaultwarden was not recreated:\n%s", log)
	}
	if out, _ := homelabCmd(t, root, "", "signups"); !strings.Contains(out, "closed") {
		t.Fatalf("status: %s", out)
	}
}

func TestCleanupRemovesOnlyReplacedContainers(t *testing.T) {
	calls := fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Project: "homelab_security", Service: "vaultwarden"},
		{Name: "vaultwarden", Image: "vaultwarden/server:latest"},
		{Name: "kavita", Image: "jvmilazz0/kavita:latest"}, // not moved yet: kept
	})
	root, _ := repoCopy(t)
	out, code := homelabCmd(t, root, "", "cleanup", "--apply")
	if code != 0 || !strings.Contains(out, "remove container vaultwarden") || strings.Contains(out, "container kavita") {
		t.Fatalf("cleanup exit %d:\n%s", code, out)
	}
	log := readCalls(t, calls)
	if !strings.Contains(log, "rm vaultwarden\n") || strings.Contains(log, "kavita") {
		t.Fatalf("docker calls:\n%s", log)
	}
}

func TestNotifySetupUsesAToken(t *testing.T) {
	calls := fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Project: "homelab_security", Service: "ntfy"},
	})
	root, _ := repoCopy(t)
	out, code := homelabCmd(t, root, "", "notify", "setup", "--apply")
	if code != 0 {
		t.Fatalf("notify setup exit %d:\n%s", code, out)
	}
	env, _ := os.ReadFile(filepath.Join(root, ".env"))
	if !strings.Contains(string(env), "NTFY_PUBLISH_TOKEN=tk_abc123def") || !strings.Contains(string(env), "NTFY_PUBLISH_AUTH=QmVhcmVyIHRrX2FiYzEyM2RlZg") {
		t.Fatalf(".env:\n%s", env)
	}
	log := readCalls(t, calls)
	for _, want := range []string{"access homelab watchtower write-only", "access --reset * watchtower", "token add --label=homelab homelab"} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	if strings.Contains(out, "NTFY_PASSWORD=") {
		t.Fatal("the publisher password was printed")
	}
	// The phone's account: its generated password in .env, passed to docker
	// through the environment only.
	phone := regexp.MustCompile(`NTFY_PHONE_PASSWORD=(\S{32})`).FindStringSubmatch(string(env))
	if phone == nil {
		t.Fatalf("no phone password in .env:\n%s", env)
	}
	if !strings.Contains(log, "exec -e NTFY_PASSWORD homelab_security-ntfy-1 ntfy user add phone") || !strings.Contains(log, "access phone duplicati-alerts read-only") {
		t.Errorf("phone user not made:\n%s", log)
	}
	if strings.Contains(log, phone[1]) || strings.Contains(out, phone[1]) {
		t.Error("the phone password reached a command line or the output")
	}
	// Run again: the password is kept, not regenerated.
	if out, code := homelabCmd(t, root, "", "notify", "setup", "--apply"); code != 0 {
		t.Fatalf("second run exit %d:\n%s", code, out)
	}
	if env2, _ := os.ReadFile(filepath.Join(root, ".env")); !strings.Contains(string(env2), "NTFY_PHONE_PASSWORD="+phone[1]) {
		t.Error("the phone password changed on a second run")
	}
}

func TestWatchdogChecksEveryApp(t *testing.T) {
	fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "unhealthy", Project: "homelab_security", Service: "vaultwarden"},
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "ntfy"},
	})
	root, _ := repoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, code := homelabCmd(t, root, "", "watchdog")
	if code == 0 {
		t.Fatalf("watchdog passed with failures:\n%s", out)
	}
	for _, want := range []string{"vaultwarden: container unhealthy", "nginx-proxy-manager: not running", "✓ ntfy"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"watchtower", "cloudflared", "sonarr", "moneymatter-db"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("%s should not be checked:\n%s", unwanted, out)
		}
	}
}

// An app that stopped by itself (out of memory here) is a failing check,
// with why, so the household hears of it and Status's watchdog line counts
// it; before, every stopped app was skipped as stopped by hand. It is not
// restarted. One stopped cleanly, or stopped on purpose, is still left.
func TestWatchdogSaysWhenAnAppStoppedByItself(t *testing.T) {
	fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Project: "homelab_security", Service: "vaultwarden", ExitCode: 137, OOMKilled: true},
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Project: "homelab_security", Service: "ntfy", ExitCode: 143},
		{Name: "homelab_household-mealie-1", Image: "mealie", Project: "homelab_household", Service: "mealie", ExitCode: 1},
	})
	root, _ := repoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	if err := (stopped.Record{"mealie": {Since: time.Now()}}).Save(stopped.Path(root)); err != nil {
		t.Fatal(err)
	}
	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, "vaultwarden: stopped: it ran out of memory") {
		t.Errorf("an app out of memory isn't a failing check:\n%s", out)
	}
	for _, unwanted := range []string{"ntfy: stopped", "mealie", "restarted Vaultwarden"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("%q:\n%s", unwanted, out)
		}
	}
}

// An app stopped cleanly by nothing the homelab did is a failing check
// after strayGrace (the owner's Dec 2 drill: AdGuard Home stopped, every
// device lost DNS, and the watchdog said nothing). One stopped with homelab
// stop, paused by the battery saver, or stopped moments ago is left; none
// is restarted.
func TestWatchdogSaysWhenAnAppWasStoppedOutsideTheHomelab(t *testing.T) {
	hourAgo, justNow := time.Now().Add(-time.Hour), time.Now().Add(-2*time.Minute)
	fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_network-adguard-home-1", Image: "adguard/adguardhome:latest", Project: "homelab_network", Service: "adguard-home", FinishedAt: hourAgo},
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Project: "homelab_security", Service: "vaultwarden", ExitCode: 143, FinishedAt: hourAgo},
		{Name: "homelab_security-ntfy-1", Image: "binwiederhier/ntfy:latest", Project: "homelab_security", Service: "ntfy", ExitCode: 143, FinishedAt: justNow},
		{Name: "homelab_household-mealie-1", Image: "mealie", Project: "homelab_household", Service: "mealie", FinishedAt: hourAgo},
		{Name: "homelab_media_automation-sonarr-1", Image: "lscr.io/linuxserver/sonarr:latest", Project: "homelab_media_automation", Service: "sonarr", FinishedAt: hourAgo},
	})
	root, _ := repoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	// Vaultwarden by homelab stop, Sonarr resting for Library.
	if err := (stopped.Record{"vaultwarden": {Since: hourAgo}, "sonarr": {Since: hourAgo, Why: whyTidy}}).Save(stopped.Path(root)); err != nil {
		t.Fatal(err)
	}
	out, code := homelabCmd(t, root, "", "watchdog")
	if code == 0 {
		t.Fatalf("watchdog passed with AdGuard Home stopped:\n%s", out)
	}
	for _, want := range []string{
		"adguard-home: stopped at " + hourAgo.Local().Format("3:04 PM") + ", not by the homelab: every device using it has no DNS (homelab start adguard-home starts it)",
		"mealie: stopped at " + hourAgo.Local().Format("3:04 PM") + ", not by the homelab (homelab start mealie starts it",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"vaultwarden: stopped", "ntfy: stopped", "sonarr: stopped", "Started", "restarted"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("%q:\n%s", unwanted, out)
		}
	}
}

// strayStops leaves an app the battery saver paused, any app after homelab
// quit, one waiting for its drive, one that stopped by itself (that is its
// own check), and one whose stop time Docker doesn't know.
func TestStrayStopsLeavesTheHomelabsOwnStops(t *testing.T) {
	root := t.TempDir()
	h := &homelab{root: root, envFile: filepath.Join(root, ".env"), ui: &ui.UI{Out: io.Discard}, catalog: catalogOf(t)}
	long := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	app := func(id string) api.AppStatus { return api.AppStatus{ID: id, State: "stopped", StoppedAt: long} }
	if !h.strayStops()(app("mealie")) {
		t.Fatal("an app stopped an hour ago by nothing the homelab did should count")
	}
	if err := (battery.State{Paused: []string{"tdarr"}}).Save(battery.Path(root)); err != nil {
		t.Fatal(err)
	}
	stray := h.strayStops()
	drive, crashed, unknown := app("immich-server"), app("paperless"), app("mealie")
	drive.WaitingFor, crashed.StoppedWhy, unknown.StoppedAt = "/Volumes/Photos", "it quit with an error", ""
	for name, s := range map[string]api.AppStatus{"paused by the battery saver": app("tdarr"), "waiting for its drive": drive, "stopped by itself": crashed, "no stop time": unknown} {
		if stray(s) {
			t.Errorf("%s counted as stopped outside the homelab", name)
		}
	}
	if err := os.MkdirAll(h.logsDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := h.saveStopped(stoppedApps{At: time.Now(), Containers: []string{"homelab_household-mealie-1"}}); err != nil {
		t.Fatal(err)
	}
	if !h.quitted() {
		t.Fatal("homelab quit's record isn't read as a quit")
	}
	if h.strayStops()(app("mealie")) {
		t.Error("after homelab quit, a stopped app counted as stopped outside the homelab")
	}
}

// An app whose alerts are off (homelab notify off) is still checked and
// shown, but left out of the watchdog's alerts.
func TestWatchdogLeavesQuietAppsOutOfItsAlerts(t *testing.T) {
	var bodies []string
	saved := desktopNotify
	desktopNotify = func(_ context.Context, title, body string) error {
		bodies = append(bodies, title+": "+body)
		return nil
	}
	t.Cleanup(func() { desktopNotify = saved })
	fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Health: "unhealthy", Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := repoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=", "AUTO_HEAL=false")
	if out, code := homelabCmd(t, root, "", "notify", "off", "vaultwarden"); code != 0 || !strings.Contains(out, "no longer alerts about Vaultwarden") {
		t.Fatalf("notify off (exit %d):\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "notify", "off", "nothing-like-it"); code == 0 {
		t.Fatalf("notify off of an unknown app passed:\n%s", out)
	}
	for range 3 { // a failure is confirmed on a later check
		out, _ := homelabCmd(t, root, "", "watchdog")
		if !strings.Contains(out, "vaultwarden: container unhealthy") {
			t.Fatalf("a quiet app was not checked:\n%s", out)
		}
	}
	all := strings.Join(bodies, "\n")
	if !strings.Contains(all, "something is down") || !strings.Contains(all, "nginx-proxy-manager") {
		t.Fatalf("no alert for the other apps: %q", all)
	}
	if strings.Contains(all, "vaultwarden") {
		t.Errorf("the quiet app was alerted about: %q", all)
	}
	// On again: alerted about.
	if _, code := homelabCmd(t, root, "", "notify", "on", "vaultwarden"); code != 0 {
		t.Fatal("notify on failed")
	}
	if env, _ := envfile.Load(filepath.Join(root, ".env")); env.Map()["ALERTS_OFF"] != "" {
		t.Errorf("ALERTS_OFF=%q after notify on", env.Map()["ALERTS_OFF"])
	}
	// Kept in data/, not in .env.
	if quiet := notify.LoadQuiet(root, nil); len(quiet) != 0 {
		t.Errorf("still quiet after notify on: %v", quiet)
	}
	if _, code := homelabCmd(t, root, "", "notify", "off", "vaultwarden"); code != 0 {
		t.Fatal("notify off failed")
	}
	if env, _ := envfile.Load(filepath.Join(root, ".env")); env.Map()["ALERTS_OFF"] != "" {
		t.Errorf("notify off wrote .env: ALERTS_OFF=%q", env.Map()["ALERTS_OFF"])
	}
	if quiet := notify.LoadQuiet(root, nil); len(quiet) != 1 || quiet[0] != "vaultwarden" {
		t.Errorf("data/alerts-off.json: %v", quiet)
	}
}

func TestWatchdogNoticesACrashLoop(t *testing.T) {
	// Docker reports a container waiting to be restarted as running; its
	// health check may still say starting.
	fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_security-vaultwarden-1", Image: "vaultwarden/server:latest", Running: true, Status: "restarting", Health: "starting", Project: "homelab_security", Service: "vaultwarden"},
	})
	root, _ := repoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, "vaultwarden: keeps restarting (homelab logs vaultwarden says why)") {
		t.Errorf("the crash loop was not reported:\n%s", out)
	}
}

func TestWatchdogNoticesStaleBouncer(t *testing.T) {
	fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_network-nginx-proxy-manager-1", Image: "homelab/nginx-proxy-manager-crowdsec:2.16.0", Running: true, Health: "healthy", Project: "homelab_network", Service: "nginx-proxy-manager"},
		{Name: "homelab_security-crowdsec-1", Image: "crowdsecurity/crowdsec:latest", Running: true, Health: "healthy", Project: "homelab_security", Service: "crowdsec"},
	})
	root, _ := repoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, "crowdsec bouncer: the proxy's bouncer last pulled CrowdSec's decisions") {
		t.Errorf("stale bouncer not reported:\n%s", out)
	}
}

func TestWatchdogNoticesALowDisk(t *testing.T) {
	fakeDocker(t, nil)
	root, _ := repoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	var asked []diskspace.Location
	checkDisks = func(locs []diskspace.Location) []diskspace.Volume {
		asked = locs
		return []diskspace.Volume{
			{Names: []string{"homelab folder", "backups"}, Path: root, Free: 6_000_000_000, Total: 494_000_000_000},
			{Names: []string{"photos", "media"}, Path: "/Volumes/Media", Free: 900 << 30, Total: 4000 << 30},
		}
	}
	t.Cleanup(func() { checkDisks = diskspace.Check })
	out, code := homelabCmd(t, root, "", "watchdog")
	if code == 0 || !strings.Contains(out, "disk space (homelab folder): "+root+" holds homelab folder, backups, 6.0 GB free of 494 GB (1%)") {
		t.Errorf("the low disk was not reported (exit %d):\n%s", code, out)
	}
	if !strings.Contains(out, "docker image prune -a would free 12.3GB of unused images") {
		t.Errorf("the low disk's alert should say what pruning images frees:\n%s", out)
	}
	if !strings.Contains(out, "✓ disk space (photos)") {
		t.Errorf("the roomy disk should pass:\n%s", out)
	}
	if len(asked) == 0 || asked[0] != (diskspace.Location{Name: "homelab folder", Path: root}) {
		t.Errorf("asked about %+v", asked)
	}
}

func TestDriveHealth(t *testing.T) {
	fakeDocker(t, nil)
	root, _ := repoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	saved := checkDrives
	checkDrives = func(context.Context) ([]diskhealth.Disk, error) {
		return []diskhealth.Disk{
			{Device: "/dev/disk0", Model: "APPLE SSD", Readable: true, Passed: true, TempC: 38},
			{Device: "/dev/disk4", Model: "WDC WD40EFRX", Readable: true, Passed: false},
			{Device: "/dev/disk5", Why: "Unknown USB bridge"},
		}, nil
	}
	t.Cleanup(func() { checkDrives = saved })
	out, code := homelabCmd(t, root, "", "watchdog")
	if code == 0 || !strings.Contains(out, "drive health (WDC WD40EFRX): WDC WD40EFRX (/dev/disk4) FAILING") || !strings.Contains(out, "✓ drive health (APPLE SSD)") || strings.Contains(out, "disk5") {
		t.Errorf("watchdog (exit %d):\n%s", code, out)
	}
	out, _ = homelabCmd(t, root, "", "doctor")
	if !strings.Contains(out, "WDC WD40EFRX (/dev/disk4): FAILING") || !strings.Contains(out, "/dev/disk5): no health report: Unknown USB bridge") {
		t.Errorf("doctor:\n%s", out)
	}
	checkDrives = func(context.Context) ([]diskhealth.Disk, error) { return nil, diskhealth.ErrNoSmartctl }
	if out, _ := homelabCmd(t, root, "", "doctor"); !strings.Contains(out, diskhealth.Install(runtime.GOOS, false)) {
		t.Errorf("doctor without smartctl:\n%s", out)
	}
}

func TestCustomAppLifecycle(t *testing.T) {
	calls := fakeDocker(t, nil)
	root, _ := repoCopy(t)
	// The test copy has no docs; give it the folder the generator writes into.
	out, code := homelabCmd(t, root, "", "custom", "add", "whiteboard", "--image", "docker.io/excalidraw/excalidraw:latest", "--port", "80", "--name", "Whiteboard", "--volume", "/data", "--apply")
	if code != 0 || !strings.Contains(out, "added whiteboard") {
		t.Fatalf("add exit %d:\n%s", code, out)
	}
	if out, code := homelabCmd(t, root, "", "custom"); code != 0 || !strings.Contains(out, "whiteboard") {
		t.Fatalf("list exit %d:\n%s", code, out)
	}
	out, code = homelabCmd(t, root, "", "install", "whiteboard", "--apply")
	if code != 0 || !strings.Contains(readCalls(t, calls), "up --detach --no-recreate whiteboard") {
		t.Fatalf("install exit %d:\n%s\n%s", code, out, readCalls(t, calls))
	}
	if out, code := homelabCmd(t, root, "", "custom", "remove", "whiteboard", "--apply"); code != 0 || !strings.Contains(out, "removed whiteboard") {
		t.Fatalf("remove exit %d:\n%s", code, out)
	}
}

// custom add --env-stdin reads your own app's settings as KEY=value lines,
// as the desktop app and the web page send them, off the command line.
func TestCustomAddReadsSettingsFromItsInput(t *testing.T) {
	fakeDocker(t, nil)
	root, _ := repoCopy(t)
	out, code := homelabCmd(t, root, "DB_PASSWORD=s3cret-pw\n\n# a note\nTZ=Europe/Lisbon\n", "custom", "add", "whiteboard", "--image", "docker.io/excalidraw/excalidraw:latest", "--port", "80", "--env-stdin", "--apply")
	if code != 0 || !strings.Contains(out, "added whiteboard") {
		t.Fatalf("add exit %d:\n%s", code, out)
	}
	data, err := os.ReadFile(filepath.Join(root, "stacks", "custom", "compose.yaml"))
	// The password is kept in .env (rule 5, Security.md N80); the compose file only names it.
	if err != nil || !strings.Contains(string(data), "DB_PASSWORD: ${OWN_WHITEBOARD_DB_PASSWORD}") || strings.Contains(string(data), "s3cret-pw") || !strings.Contains(string(data), "Europe/Lisbon") {
		t.Fatalf("the settings were not kept as they should be: %v\n%s", err, data)
	}
	if env, _ := os.ReadFile(filepath.Join(root, ".env")); !strings.Contains(string(env), "OWN_WHITEBOARD_DB_PASSWORD=s3cret-pw") {
		t.Fatalf("the password is not in .env:\n%s", env)
	}
	if _, code := homelabCmd(t, root, "not a setting\n", "custom", "add", "other", "--image", "docker.io/library/nginx:latest", "--env-stdin", "--apply"); code == 0 {
		t.Error("a line that is no KEY=value was taken")
	}
}

func TestTailscaleVerdict(t *testing.T) {
	cases := []struct {
		status, routes string
		names          bool
		v              tsVerdict
		want           string
	}{
		{`{"BackendState":"NeedsLogin","Self":{}}`, "192.168.1.0/24", false, tsBad, "needslogin, not connected"},
		{`{"BackendState":"Running","Self":{}}`, "192.168.1.0/24", false, tsBad, "route 192.168.1.0/24 is not approved"},
		{`{"BackendState":"Running","Self":{"PrimaryRoutes":["10.10.0.0/24"]}}`, "10.10.0.0/24,192.168.1.0/24", false, tsBad, "route 192.168.1.0/24 is not approved"},
		{`{"BackendState":"Running","Self":{"PrimaryRoutes":["192.168.1.0/24"]}}`, "192.168.1.0/24", false, tsGood, "192.168.1.0/24 is approved"},
		{`not json`, "", false, tsBad, "could not be read"},
		// TAILSCALE_ROUTES empty in .env: the container offers no route
		// (compose/network.yaml), so there is nothing to approve.
		{`{"BackendState":"Running","Self":{}}`, "", false, tsGood, "offers no home-network route"},
		{`{"BackendState":"Running","Self":{}}`, " , ", true, tsGood, "offers no home-network route"},
		// Logged out is still a warning with no route.
		{`{"BackendState":"Stopped","Self":{}}`, "", true, tsBad, "stopped, not connected"},
		// The apps' names on this Mac's own Tailscale: the unapproved route
		// isn't needed, so a note with the way to stop offering it.
		{`{"BackendState":"Running","Self":{}}`, "192.168.1.0/24", true, tsNote, "isn't needed: the apps' names go through this machine's own Tailscale. To stop offering it, set TAILSCALE_ROUTES= (empty)"},
		// An approved route with the names on the tailnet stays fine.
		{`{"BackendState":"Running","Self":{"PrimaryRoutes":["192.168.1.0/24"]}}`, "192.168.1.0/24", true, tsGood, "is approved"},
	}
	for _, c := range cases {
		v, msg := tailscaleVerdict([]byte(c.status), c.routes, c.names)
		if v != c.v || !strings.Contains(msg, c.want) {
			t.Errorf("tailscaleVerdict(%s, %q, %v) = %v, %q; want %v, …%s…", c.status, c.routes, c.names, v, msg, c.v, c.want)
		}
		if c.v == tsNote && strings.Contains(msg, "admin console") {
			t.Errorf("a route that isn't needed should not send the owner to approve it: %q", msg)
		}
	}
}

func TestPersonal(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir on Windows
	t.Setenv("USER", "andrea")
	in := "use Proton Drive: " + home + "/Library/CloudStorage/ProtonDrive-andrea@proton.me-folder\nandrea@Andreas-Mac ~ % ls\nNPM_API_EMAIL=homelab@example.com\nsandreas stays"
	out := personal(in)
	for _, gone := range []string{home, "andrea@proton.me", "homelab@example.com", "andrea@Andreas"} {
		if strings.Contains(out, gone) {
			t.Errorf("%q is still in:\n%s", gone, out)
		}
	}
	if !strings.Contains(out, "~/Library/CloudStorage/ProtonDrive-[email]-folder") || !strings.Contains(out, "sandreas stays") {
		t.Errorf("%s", out)
	}
}

func TestRedact(t *testing.T) {
	secrets := map[string]string{"NPM_API_PASSWORD": "hunter2-long", "TUNNEL_TOKEN": "eyJhIjoiYWNjdCIsInQiOiJ0dW4tMSJ9"}
	in := strings.Join([]string{
		"password hunter2-long in a log",
		"token eyJhIjoiYWNjdCIsInQiOiJ0dW4tMSJ9",
		"other jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjMifQ.abc_def",
		"ntfy tk_AbCdEf123456789 and ?auth=QmVhcmVyIHRrX2FiY2RlZg",
		"Authorization: Bearer abcdefghijklmnop",
		"ping https://hc-ping.com/1234abcd-5678-90ef",
		"db postgres://immich:s3cret@db:5432/immich",
		"plain words stay",
	}, "\n")
	out := redact(in, secrets)
	for _, leak := range []string{"hunter2-long", "eyJhIjoi", "eyJhbGci", "tk_AbCdEf", "QmVhcmVy", "abcdefghijklmnop", "1234abcd", "s3cret"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q leaked:\n%s", leak, out)
		}
	}
	for _, keep := range []string{"[redacted NPM_API_PASSWORD]", "[redacted TUNNEL_TOKEN]", "Bearer [redacted]", "hc-ping.com/[redacted]", "postgres://[redacted]db:5432", "auth=[redacted]", "plain words stay"} {
		if !strings.Contains(out, keep) {
			t.Errorf("want %q in:\n%s", keep, out)
		}
	}
}

func TestTransientPath(t *testing.T) {
	cases := []struct {
		path, appDir string
		want         bool
	}{
		{"/tmp/.mount_HomelaAbC123/usr/bin/homelab", "", true},
		{"/tmp/appimage_extracted_d0f6/usr/bin/homelab", "", true},
		{"/opt/apps/AppDir/usr/bin/homelab", "/opt/apps/AppDir", true},
		{"/private/var/folders/x/AppTranslocation/1234/d/Homelab Wizard.app/Contents/Helpers/homelab", "", true},
		{"/Applications/Homelab Wizard.app/Contents/Helpers/homelab", "", false},
		{"/home/deck/Homelab/bin/homelab", "/opt/apps/AppDir", false},
		{"/usr/bin/homelab", "", false},
	}
	for _, c := range cases {
		if got := transientPath(c.path, c.appDir); got != c.want {
			t.Errorf("transientPath(%q, %q) = %v", c.path, c.appDir, got)
		}
	}
}

func TestScheduleCopiesTransientCLI(t *testing.T) {
	root, _ := repoCopy(t)
	appDir := t.TempDir()
	cli := filepath.Join(appDir, "usr", "bin", "homelab")
	if err := os.MkdirAll(filepath.Dir(cli), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cli, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPDIR", appDir)
	h := &homelab{root: root, ui: &ui.UI{Out: io.Discard}}
	got, err := h.lastingBinary(cli)
	if runtime.GOOS == "windows" {
		// No AppImage or translocated app there: the CLI stays where it is.
		if err != nil || got != cli {
			t.Fatalf("lastingBinary on Windows = %q, %v", got, err)
		}
		return
	}
	if err != nil || got != filepath.Join(root, "bin", "homelab") {
		t.Fatalf("lastingBinary = %q, %v", got, err)
	}
	if fi, err := os.Stat(got); err != nil || fi.Mode().Perm()&0o100 == 0 {
		t.Fatalf("copy missing or not executable: %v", err)
	}
	if same, _ := h.lastingBinary("/usr/bin/homelab"); same != "/usr/bin/homelab" {
		t.Errorf("a lasting path was replaced: %q", same)
	}
}

func TestAlertsShowOnTheDesktop(t *testing.T) {
	var shown []string
	saved := desktopNotify
	desktopNotify = func(_ context.Context, title, _ string) error { shown = append(shown, title); return nil }
	t.Cleanup(func() { desktopNotify = saved })
	for _, c := range []struct {
		env  string
		want int
	}{{"", 1}, {"DESKTOP_ALERTS=false", 0}} {
		shown = nil
		root, _ := repoCopy(t, c.env)
		h := &homelab{root: root, envFile: filepath.Join(root, ".env"), ui: &ui.UI{Out: io.Discard}}
		h.alert(context.Background(), "tunnel-watchdog", notify.Message{Title: "Homelab: something is down"})
		if len(shown) != c.want {
			t.Errorf("%q: shown %v", c.env, shown)
		}
	}
}

func TestFixRestartsThenRecreatesAnUnwellApp(t *testing.T) {
	fixWait = 0
	t.Cleanup(func() { fixWait = 90 * time.Second })
	var ctrs []docker.FakeContainer
	for _, id := range []string{"nginx-proxy-manager", "adguard-home", "crowdsec", "vaultwarden", "uptime-kuma", "ntfy", "duplicati", "navidrome", "feishin", "audiobookshelf", "calibre-web", "komga"} {
		a, _ := catalogOf(t).Get(id)
		ctrs = append(ctrs, docker.FakeContainer{Name: a.Project() + "-" + id + "-1", Image: "x", Running: true, Health: "healthy", Project: a.Project(), Service: id})
	}
	ctrs[7].Health = "unhealthy" // navidrome
	calls := fakeDocker(t, ctrs)
	root, _ := repoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, code := homelabCmd(t, root, "", "fix", "--apply")
	log := readCalls(t, calls)
	// Navidrome stays unwell, so the fix did not work: it says so and fails.
	if code != 1 || !strings.Contains(out, "restart the apps that are unwell") || !strings.Contains(out, "Navidrome") || !strings.Contains(out, "1 of the fixes did not work") || strings.Contains(out, "✓ done") {
		t.Fatalf("fix exit %d:\n%s", code, out)
	}
	if !strings.Contains(log, "restart navidrome") || !strings.Contains(log, "up --detach --force-recreate --no-deps navidrome") {
		t.Errorf("want a restart, then a recreate:\n%s", log)
	}
	if !strings.Contains(log, "up --detach --no-recreate") {
		t.Errorf("the baseline apps that are down should be started:\n%s", log)
	}
	if !strings.Contains(out, "still unwell: Navidrome") {
		t.Errorf("an app that stays unwell should be named:\n%s", out)
	}
	// The fake bouncer last pulled in 2020; each of its entries goes.
	if !strings.Contains(out, "reconnect the proxy to CrowdSec") || !strings.Contains(log, "cscli bouncers delete nginx_proxy_manager nginx_proxy_manager@172.18.0.9") || !strings.Contains(log, "restart nginx-proxy-manager") {
		t.Errorf("a stale bouncer should be reconnected:\n%s\n%s", out, log)
	}
}

func catalogOf(t *testing.T) *catalog.Catalog {
	t.Helper()
	c, err := catalog.Load(repoDir())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMigrateMovesAppsIntoTheirCategoryProjects(t *testing.T) {
	calls := fakeDocker(t, []docker.FakeContainer{
		{Name: "homelab_core-stirling-pdf-1", Image: "stirlingtools/stirling-pdf:latest", Running: true, Project: "homelab_core", Service: "stirling-pdf"},
		{Name: "homelab_core-bazarr-1", Image: "lscr.io/linuxserver/bazarr", Running: false, Project: "homelab_core", Service: "bazarr"},
		{Name: "homelab_media-feishin-1", Image: "ghcr.io/jeffvli/feishin", Running: true, Project: "homelab_media", Service: "feishin"},
	})
	root, _ := repoCopy(t)
	out, code := homelabCmd(t, root, "", "doctor")
	if !strings.Contains(out, "2 app(s) still run in an old Compose project (homelab_core): homelab migrate") {
		t.Errorf("doctor should point at migrate (exit %d):\n%s", code, out)
	}
	if out, _ := homelabCmd(t, root, "", "migrate"); !strings.Contains(out, "homelab_documents: Stirling PDF") || !strings.Contains(out, "homelab_media_automation: Bazarr") || strings.Contains(readCalls(t, calls), "rm --force") {
		t.Fatalf("the preview should list the moves and change nothing:\n%s", out)
	}
	out, code = homelabCmd(t, root, "", "migrate", "--apply")
	log := readCalls(t, calls)
	if code != 0 || !strings.Contains(out, "moved 2 app(s)") {
		t.Fatalf("migrate exit %d:\n%s\n%s", code, out, log)
	}
	for _, want := range []string{"rm --force homelab_core-stirling-pdf-1", "rm --force homelab_core-bazarr-1", "-p homelab_documents --env-file " + filepath.Join(root, ".env") + " --profile optional up --detach --no-recreate stirling-pdf"} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	if strings.Contains(log, "rm --force homelab_media-feishin-1") || strings.Contains(log, "up --detach --no-recreate bazarr") {
		t.Error("an app already in its project, or one that was stopped, must not be started")
	}
	if _, err := os.Stat(filepath.Join(root, "recovery-staging", "secrets", "homelab.env")); err != nil {
		t.Error("the backup should run before anything is removed")
	}
}

// A phone's view of a log keeps out .env's secrets and anything shaped
// like a password or token.
func TestPhoneLogRedacts(t *testing.T) {
	root := t.TempDir()
	env := filepath.Join(root, ".env")
	_ = os.WriteFile(env, []byte("NPM_API_PASSWORD=hunter2-long\n"), 0o600)
	h := &homelab{root: root, envFile: env, ui: &ui.UI{Out: io.Discard}}
	out := h.phoneLog("login with hunter2-long\nDB_PASSWORD=abc123xyz\nAuthorization: Bearer abcdefghijklmnop\nplain words stay")
	for _, leak := range []string{"hunter2-long", "abc123xyz", "abcdefghijklmnop"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q leaked:\n%s", leak, out)
		}
	}
	if !strings.Contains(out, "plain words stay") {
		t.Errorf("lost the log's text:\n%s", out)
	}
}

// After a sign-in the runtime is often not up yet: the startup asks it to
// start once (OrbStack's or Docker Desktop's app, the user's Docker
// service), on every system, then carries on.
func TestStartupAsksTheRuntimeToStart(t *testing.T) {
	fakeDocker(t, nil)
	root, _ := repoCopy(t)
	down := filepath.Join(os.Getenv(fakeBinDir), "down")
	if err := os.WriteFile(down, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	asked := 0
	saved := askRuntime
	askRuntime = func(host.Profile) (bool, error) { asked++; return true, os.Remove(down) }
	t.Cleanup(func() { askRuntime = saved })
	out, code := homelabCmd(t, root, "", "up", "--apply", "--wait-media", "1s")
	if code != 0 || asked != 1 {
		t.Fatalf("asked %d time(s), exit %d:\n%s", asked, code, out)
	}
}

// envValue is key's value in the homelab's .env.
func envValue(t *testing.T, root, key string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, key+"="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

// fakePublicLookup answers as the internet's DNS would from FAKE_PUBLIC_DNS
// (host=ip,ip;host=ip); any other name does not exist.
func fakePublicLookup(_ context.Context, host string) ([]string, error) {
	for _, e := range strings.Split(os.Getenv("FAKE_PUBLIC_DNS"), ";") {
		if name, addrs, ok := strings.Cut(e, "="); ok && strings.EqualFold(name, host) {
			return strings.Split(addrs, ","), nil
		}
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}
