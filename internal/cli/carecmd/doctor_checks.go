package carecmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/awake"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/domaincmd"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/diskhealth"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/explain"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/ports"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
)

// doctorRun is one homelab doctor: each method checks one part, in the order
// the report shows them, and counts the blocking problems it finds.
type doctorRun struct {
	h        *Cmd
	u        *ui.UI
	hp       host.Profile
	home     string
	problems int
	// client is the container runtime, nil when it does not answer.
	client   *docker.Client
	memTotal int64
	// env is .env's settings, as read once Settings has looked at .env.
	env map[string]string
}

func (d *doctorRun) fail(format string, args ...any) { d.problems++; d.u.Fail(format, args...) }

// machine: this machine, where the homelab folder is, and AirPlay's ports.
func (d *doctorRun) machine() {
	h, u, hp := d.h, d.u, d.hp
	u.Title("This machine")
	if hp.Supported {
		u.OK("%s (%s), with %s and %s", hp.Name, runtime.GOARCH, hp.Runtime, hp.Scheduler)
	} else {
		u.Warn("%s: this homelab supports macOS, Linux, and Windows; some checks are skipped", hp.Name)
	}
	for _, risky := range hp.RiskyDirs {
		if strings.HasPrefix(h.Root, filepath.Join(d.home, risky)+string(filepath.Separator)) {
			why := "file syncing (OneDrive) interferes"
			if hp.OS == "darwin" {
				why = "macOS privacy controls or file syncing interfere"
			}
			u.Warn("the homelab folder is inside ~/%s; %s with containers. ~/Homelab is safer", risky, why)
		}
	}
	prober := ports.NewHostProber()
	for _, p := range airPlayPorts(hp) {
		if !prober.Free("0.0.0.0", p, "tcp") {
			u.Info("port %d is in use (usually AirPlay Receiver); no homelab app needs it", p)
		}
	}
}

// runtime: the docker CLI, the engine, and Compose. Sets d.client when the
// engine answers.
func (d *doctorRun) runtime(ctx context.Context) {
	h, u, hp := d.h, d.u, d.hp
	u.Title("Container runtime")
	bin, err := docker.FindCLI()
	if err != nil {
		d.fail("%v", err)
		return
	}
	u.OK("docker CLI: %s", bin)
	c := docker.WithAPI(&docker.Client{Runner: docker.ExecRunner{}, Bin: bin})
	info, err := c.Info(ctx)
	if err != nil {
		d.fail("%s", hp.Unreachable(err))
	} else {
		d.client, d.memTotal = c, info.MemTotal
		u.OK("%s, engine %s, %d CPUs, %.1f GB memory", info.Runtime(), info.ServerVersion, info.NCPU, float64(info.MemTotal)/(1<<30))
		u.OK("reads the containers through %s (DOCKER_API)", c.Reads())
		if f, ok := core.APIFallback(h.Root, time.Now()); ok {
			u.Info("the engine's API last failed %s, reading %s (the docker command answered instead): %s", f.When.Format("2 Jan 15:04"), f.Read, f.Err)
		}
		if hp.OS == "darwin" && info.Runtime() != "OrbStack" {
			u.Info("this homelab is set up for OrbStack; %s works but is untested here", info.Runtime())
		}
		if hp.OS == "linux" && info.SELinux() && selinuxEnforcing() {
			u.Warn("Docker gives containers SELinux labels and SELinux is enforcing, so the apps cannot read their folders in your home folder (Permission denied): turn Docker's SELinux option off (--selinux-enabled in /etc/sysconfig/docker, or \"selinux-enabled\" in /etc/docker/daemon.json) and restart Docker")
		}
	}
	if v, err := c.ComposeVersion(ctx); err != nil {
		d.fail("docker compose is missing: %v", err)
	} else if !versionAtLeast(v, 2, 20) {
		d.fail("docker compose %s is too old; 2.20 or newer is required (%s)", v, hp.UpdateRuntime)
	} else {
		u.OK("docker compose %s", v)
	}
}

// apps: with the runtime up, the shared network, the containers' memory, and
// what the running apps need (Ollama, upstreams, DNS, Tailscale, CrowdSec).
func (d *doctorRun) apps(ctx context.Context) {
	h, u, hp, client := d.h, d.u, d.hp, d.client
	if client == nil {
		return
	}
	if net := h.Catalog.SharedNetwork(); net != "" {
		if _, err := client.Runner.Output(ctx, client.Bin, "network", "inspect", net); err != nil {
			u.Info("the %s network does not exist yet; homelab up creates it", net)
		} else {
			u.OK("shared network %s", net)
		}
	}
	if used, err := containerMemory(ctx, client); err == nil && d.memTotal > 0 {
		share := used / float64(d.memTotal)
		msg := fmt.Sprintf("containers use %.1f GB of %.1f GB", used/(1<<30), float64(d.memTotal)/(1<<30))
		if share > 0.85 {
			u.Warn("%s: %s, or stop apps you do not use", msg, hp.MoreMemory)
		} else {
			u.OK("%s", msg)
		}
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return
	}
	report := detect.Analyze(h.Catalog, containers)
	if st, _ := report.State("open-webui"); st == detect.Running && !explain.Up(ctx) {
		u.Warn("Open WebUI is installed but Ollama does not answer on this machine: %s", hp.InstallOllama)
	}
	h.Domain().DoctorUpstreams(ctx, client, report)
	if st, _ := report.State("adguard-home"); st == detect.Running {
		h.Domain().WarnHostDNS(ctx)
	}
	if ms := cli.Moves(h.Catalog, containers); len(ms) > 0 {
		u.Warn("%d app(s) still run in an old Compose project (%s): homelab migrate moves them into their category's, with a backup first", len(ms), ms[0].Container.Project())
	}
	for _, r := range h.Domain().CertificateCheck(ctx, report, h.EnvMap(), time.Now()) {
		if r.Err != nil {
			d.fail("%v", r.Err)
		}
	}
	d.tailscale(ctx, report)
	if checked, ok, msg := cli.CrowdsecBouncer(ctx, client, report, time.Now()); checked && ok {
		u.OK("%s", msg)
	} else if checked {
		u.Warn("%s", msg)
	}
}

// tailscale: what Tailscale's own status says, and in Home mode (no domain)
// whether the tailnet gives the apps their https addresses.
func (d *doctorRun) tailscale(ctx context.Context, report *detect.Report) {
	h, u := d.h, d.u
	ctr, ok := cli.RunningContainer(report, "tailscale")
	if env := h.EnvMap(); !ok && env["HOMELAB_DOMAIN"] == "" && env[tailnet.ServeKey] == "host" {
		u.OK("Home mode: Tailscale on %s serves the apps' addresses (%s)", h.Host.Machine, env["TAILSCALE_HOST"])
		return
	}
	if !ok {
		if h.EnvMap()["HOMELAB_DOMAIN"] == "" {
			u.Info("Home mode (no domain): the apps get https addresses once Tailscale runs (Setup › Addresses on your tailnet)")
		}
		return
	}
	out, err := d.client.Exec(ctx, ctr.Name, "tailscale", "status", "--json")
	env := h.EnvMap()
	switch v, msg := tailscaleVerdict(out, env["TAILSCALE_ROUTES"], domaincmd.NamesOnTailnet(env)); {
	case err != nil && len(out) == 0:
		u.Info("could not read Tailscale's status: %v", err)
	case v == tsGood:
		u.OK("%s", msg)
	case v == tsNote:
		u.Info("%s", msg)
	default:
		u.Warn("%s", msg)
	}
	if h.EnvMap()["HOMELAB_DOMAIN"] == "" {
		switch self, err := tailnet.ParseStatus(out); {
		case err != nil:
		case !self.HTTPS:
			u.Warn("Home mode: the tailnet gives out no certificates, so the app addresses do not open: Tailscale admin console › DNS › turn on MagicDNS and HTTPS Certificates")
		default:
			u.OK("Home mode: apps at https://%s:<port> (homelab tailnet setup refreshes them)", self.Host)
		}
	}
}

// network: this machine's home-network address, the addresses .env saved for
// it, a VPN, and the domain's names, at home and as the internet sees them.
func (d *doctorRun) network(ctx context.Context) {
	h, u := d.h, d.u
	u.Title("Network")
	lan, lanErr := domain.LANAddress()
	if lanErr != nil {
		u.Warn("%v", lanErr)
	} else {
		u.OK("home-network address %s", lan)
	}
	// AdGuard Home's DNS next to systemd-resolved's stub on 127.0.0.53:53.
	if env := h.EnvMap(); lanErr == nil {
		dnsBind, lanBind := env["ADGUARD_DNS_BIND_IP"], env["LAN_BIND_IP"]
		switch {
		case dnsBind != "" && dnsBind != lan:
			u.Warn("AdGuard Home's DNS listens on %s (ADGUARD_DNS_BIND_IP), but this machine's address is now %s: set it to %s in Settings, then homelab install adguard-home; reserve the address in the router so it stays", dnsBind, lan, lan)
		case dnsBind == "" && (lanBind == "" || lanBind == "0.0.0.0") && domain.ResolvedStub():
			u.Warn("systemd-resolved holds 127.0.0.53:53, so AdGuard Home cannot listen on 0.0.0.0:53: set ADGUARD_DNS_BIND_IP to %s in Settings, then homelab install adguard-home", lan)
		}
		// With Docker run as you, the apps reach this machine's own apps
		// (Jellyfin, the phone companion, Ollama) at the address .env saved.
		if gw := env["HOST_GATEWAY"]; gw != "" && gw != lan {
			u.Warn("the apps reach this machine's own apps (Jellyfin, the phone companion, Ollama) at %s (HOST_GATEWAY), but this machine's address is now %s: set it to %s in Settings, then homelab up; reserve the address in the router so it stays", gw, lan, lan)
		}
	}
	if name, ok := domain.DefaultVPN(); ok {
		u.Warn("a VPN (%s) carries this machine's traffic, so phones and computers may not reach the homelab: turn the VPN off on this machine, or allow LAN connections and turn off its kill switch", name)
	}
	// N25: a domain set up before the companion's proxy key existed.
	if env := h.EnvMap(); env["HOMELAB_DOMAIN"] != "" && env["COMPANION_PROXY_KEY"] == "" {
		u.Warn("phones that open homelab.%s can't yet be told from a device on the Wi-Fi saying it uses https: run Set up the domain once more (homelab domain setup)", env["HOMELAB_DOMAIN"])
	}
	if dom := h.EnvMap()["HOMELAB_DOMAIN"]; dom != "" && lanErr == nil {
		d.homeDNS(ctx, dom, lan)
	}
	if dom := h.EnvMap()["HOMELAB_DOMAIN"]; dom != "" {
		// Kept home only, checked as the internet sees each name.
		for _, r := range h.Domain().HomeOnlyChecks(ctx, dom) {
			if r.Err != nil {
				d.fail("%v", r.Err)
			}
		}
	}
}

// homeDNS: whether this machine finds the apps by name, at its home-network
// address or its own Tailscale one.
func (d *doctorRun) homeDNS(ctx context.Context, dom, lan string) {
	h, u := d.h, d.u
	probe := "npm." + dom
	lctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	addrs, err := net.DefaultResolver.LookupHost(lctx, probe)
	cancel()
	// With the names on this machine's own Tailscale address, AdGuard
	// Home answers with that one: just as right.
	ts := ""
	if domaincmd.NamesOnTailnet(h.EnvMap()) {
		ts = domaincmd.HostTailnetIP(ctx)
	}
	if err == nil && slices.Contains(addrs, lan) {
		u.OK("home DNS: %s → %s", probe, lan)
	} else if err == nil && ts != "" && slices.Contains(addrs, ts) {
		u.OK("home DNS: %s → %s (this machine's own Tailscale address)", probe, ts)
	} else {
		u.Info("%s does not find its apps by name (%s does not resolve to %s): homelab domain resolver --apply (Setup › %s finds its apps by name) fixes it, also with a VPN on", h.Host.Machine, probe, lan, strings.ToUpper(h.Host.Machine[:1])+h.Host.Machine[1:])
	}
}

// settings: the compose files' metadata, .env itself, and the settings in it.
func (d *doctorRun) settings() {
	h, u := d.h, d.u
	u.Title("Settings")
	issues := h.Catalog.Validate(h.declaredVars())
	errs := 0
	for _, i := range issues {
		if i.Error {
			errs++
		}
	}
	if errs > 0 {
		d.fail("the compose files have %d metadata error(s): run homelab validate", errs)
	} else {
		u.OK("%d apps across %d Compose projects", len(h.Catalog.Apps), len(h.Catalog.Files))
	}
	d.envFile()
	d.settingValues()
}

// envFile: .env's placeholders, look-alike secrets, bare dollars, and mode.
func (d *doctorRun) envFile() {
	h, u := d.h, d.u
	env, err := envfile.Load(h.EnvFile)
	switch {
	case err != nil:
		d.fail("reading .env: %v", err)
		return
	case !env.Exists():
		u.Info(".env does not exist yet; homelab up creates it from .env.example")
		return
	}
	placeholders := 0
	var lookalikes []string
	for k, v := range env.Map() {
		switch {
		case v == "__REPLACE_ME__":
			placeholders++
		case envfile.Placeholder.MatchString(v):
			lookalikes = append(lookalikes, k)
		}
	}
	sort.Strings(lookalikes)
	switch {
	case placeholders > 0:
		u.Warn(".env has %d placeholder secret(s); homelab up fills them in", placeholders)
	case len(lookalikes) == 0:
		u.OK(".env is complete")
	}
	if len(lookalikes) > 0 {
		u.Warn("%s still look like placeholders (changeme); set real values in Settings", strings.Join(lookalikes, ", "))
	}
	if keys := env.BareDollars(); len(keys) > 0 {
		u.Warn("%s contain a $ outside quotes, which Compose reads as a variable: save them again in Settings (it quotes them)", strings.Join(keys, ", "))
	}
	if info, err := os.Stat(h.EnvFile); err == nil && info.Mode().Perm()&0o077 != 0 {
		u.Warn(".env is readable by other users; run chmod 600 .env")
	}
}

// expand makes a folder setting a full path: ~/ is the home folder, and a
// relative one is in the homelab folder.
func (d *doctorRun) expand(p string) string {
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(d.home, p[2:])
	}
	if !filepath.IsAbs(p) {
		return filepath.Join(d.h.Root, p)
	}
	return p
}

// settingValues: the media drive, where backups go, Jellyfin's folder, and
// the settings left empty or open.
func (d *doctorRun) settingValues() {
	h, u := d.h, d.u
	d.env = h.EnvMap()
	m := d.env
	// Before .env exists, MEDIA_ROOT is the template's Mac drive, which a new
	// .env off the Mac replaces with a folder in the home folder.
	_, noEnv := os.Stat(h.EnvFile)
	if media := m["MEDIA_ROOT"]; media != "" && (noEnv == nil || h.Host.OS == "darwin") {
		if _, err := os.Stat(media); err != nil {
			u.Warn("media drive %s is not mounted; media apps wait for it", media)
		} else {
			u.OK("media drive %s", media)
		}
	}
	switch dest := m["BACKUP_DESTINATION"]; {
	case dest == "" || dest == "./backups":
		hint := "point it at your Proton Drive folder so backups leave " + h.Host.Machine
		if h.Host.OS != "darwin" {
			hint = "point it at a backup drive or a synced folder so backups leave " + h.Host.Machine + " (Setup › Backups leave this machine offers the ones it finds)"
		}
		if home, err := os.UserHomeDir(); err == nil && len(backup.ProtonDrive(home)) == 1 {
			hint = "Proton Drive is here: homelab duplicati destination (Setup › Use Proton Drive) points it there"
		}
		u.Warn("BACKUP_DESTINATION is the local ./backups folder; %s", hint)
	default:
		if _, err := os.Stat(d.expand(dest)); err != nil {
			u.Warn("BACKUP_DESTINATION %s does not exist (is Proton Drive running?)", dest)
		} else {
			u.OK("backups go to %s", dest)
		}
	}
	// Jellyfin runs outside the containers; its folder matters only once it
	// is installed, or once someone pointed the setting elsewhere.
	if jf := m["JELLYFIN_DATA_DIR"]; jf != "" {
		if _, err := os.Stat(d.expand(jf)); err != nil && jf != exampleValue(h.Root, "JELLYFIN_DATA_DIR") {
			u.Info("Jellyfin's data folder %s was not found; set JELLYFIN_DATA_DIR so Duplicati backs it up", jf)
		} else if err == nil {
			u.OK("Jellyfin data: %s", jf)
		}
	}
	if cli.SignupsOpen(h.Root, m) {
		u.Warn("Vaultwarden sign-ups are open; run homelab signups close once your accounts exist")
	}
	// Without a domain (Home mode) there is no tunnel or AdGuard rewrite to set up.
	domain := m["HOMELAB_DOMAIN"] != ""
	if domain && m["TUNNEL_TOKEN"] == "" {
		u.Info("TUNNEL_TOKEN is empty: nothing is published to the internet")
	}
	if m["HEARTBEAT_URL"] == "" {
		u.Info("HEARTBEAT_URL is empty: nothing outside this machine notices if it, or its runtime, goes down")
	}
	if m["NTFY_PUBLISH_TOKEN"] != "" && m["NTFY_READ_TOKEN"] == "" {
		u.Info("NTFY_READ_TOKEN is empty: run homelab notify setup again so the app can show recent alerts (it keeps the publishers' token)")
	}
	if m["NTFY_PUBLISH_TOKEN"] == "" && !h.Pushes() {
		u.Info("NTFY_PUBLISH_TOKEN is empty: alerts cannot be published (homelab notify setup)")
	}
	if domain && m["ADGUARD_PASSWORD"] == "" {
		u.Info("ADGUARD_PASSWORD is empty: domain setup cannot add the *.domain rewrite to AdGuard")
	}
}

// disks: each place the homelab writes, how full it is, and its runway.
func (d *doctorRun) disks() {
	h, u, m := d.h, d.u, d.env
	u.Title("Disk space")
	diskHist := diskspace.LoadHistory(diskspace.HistoryPath(h.Root))
	warnAt := diskspace.WarnPercent(m)
	grew := diskspace.Grown(diskspace.LoadGrowth(diskspace.GrowthPath(h.Root)))
	for _, v := range cli.CheckDisks(diskspace.Locations(h.Root, d.home, m)) {
		switch {
		case v.Low():
			u.Warn("%s: %s, under %s; %s", v.Label(), v.Describe(), diskspace.Size(diskspace.Threshold(v.Total)), diskspace.Advice)
		case v.Filling(warnAt):
			// Getting full (DISK_WARN_PERCENT): yellow, before Low's red.
			title, body := fillingWords(v, h.Host.Machine, grew)
			u.Warn("%s: %s is getting full: %s", v.Label(), strings.TrimSuffix(title, " is getting full"), body)
		default:
			u.OK("%s: %s", v.Label(), v.Describe())
		}
		// The trend the watchdog keeps a day at a time: weeks ahead of Low.
		if days, per, ok := diskspace.Runway(diskHist[v.Names[0]], time.Now()); ok && days <= diskspace.RunwayNoteDays {
			u.Warn("%s", diskspace.RunwayWords(v.Label(), days, per, time.Now()))
		}
	}
}

// drives: each drive's own health report (SMART), and what the container
// runtime keeps.
func (d *doctorRun) drives(ctx context.Context) {
	h, u := d.h, d.u
	u.Title("Drive health")
	switch drives, err := jobscmd.CheckDrives(ctx); {
	case errors.Is(err, diskhealth.ErrNoSmartctl):
		u.Info("to check each drive's own health report (SMART), install smartctl: %s", diskhealth.Install(h.Host.OS, h.Host.SteamOS))
	case err != nil:
		u.Info("could not read the drives' health: %v", err)
	default:
		for _, dr := range drives {
			switch {
			case dr.Failing():
				d.fail("%s (%s): %s", dr.Label(), dr.Device, dr.Describe())
			case !dr.Readable:
				u.Info("%s (%s): %s", dr.Label(), dr.Device, dr.Describe())
			case len(dr.Warnings) > 0:
				u.Warn("%s (%s): %s; plan to replace it and check the backups are current", dr.Label(), dr.Device, dr.Describe())
			default:
				u.OK("%s (%s): %s", dr.Label(), dr.Device, dr.Describe())
			}
		}
	}
	if d.client != nil {
		dctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		if us, err := d.client.DiskUsage(dctx); err == nil && len(us) > 0 {
			u.Info("%s keeps %s", d.hp.Runtime, cli.DockerUsage(us))
		}
		cancel()
	}
}

// jobs: the scheduled jobs, lingering on Linux, and the machine's sleep.
func (d *doctorRun) jobs(ctx context.Context) {
	h, u := d.h, d.u
	l, err := h.Jobs().Scheduler()
	if err != nil {
		return
	}
	m := d.env
	u.Title("Scheduled jobs")
	for _, j := range jobscmd.Jobs() {
		if l.Status(j.Label).Loaded {
			u.OK("%s (%s)", j.Label, j.When())
		} else {
			u.Warn("%s is not installed: homelab schedule install", j.Label)
		}
	}
	if d.hp.Scheduler == "systemd" && !jobscmd.Lingering() {
		u.Warn("lingering is off, so jobs stop when you log out: loginctl enable-linger %s", jobscmd.LoginName())
	}
	// A sleeping machine takes every app with it.
	if mins, ok := jobscmd.SystemSleep(ctx); ok && mins > 0 {
		switch {
		case strings.EqualFold(m["KEEP_AWAKE"], "false"):
			u.Warn("this machine sleeps after %d minutes and KEEP_AWAKE is false: the apps go away while it sleeps", mins)
		case l.Status("com.homelab.agent").Loaded && awake.Refused(ctx):
			u.Warn("this machine sleeps after %d minutes, and Linux refuses the awake job without your permission (no hold on sleep in systemd-inhibit --list): homelab awake allow --apply, or Setup", mins)
		case l.Status("com.homelab.agent").Loaded:
			u.OK("set to sleep after %d minutes, but the awake job keeps it up while plugged in", mins)
		default:
			u.Warn("this machine sleeps after %d minutes, taking the apps with it: Install the jobs (homelab schedule install) keeps it awake while plugged in", mins)
		}
	}
}

// upgrades: what the last fetch found (the nightly job's, or the app's); no
// network here.
func (d *doctorRun) upgrades(ctx context.Context) {
	c, err := upgrade.Inspect(ctx, d.h.Root, false)
	if err != nil {
		return
	}
	switch {
	case c.Ahead > 0 && c.Behind > 0:
		d.u.Warn("the homelab folder and GitHub have both moved on (%d and %d commits); homelab upgrade needs the local commits pushed or dropped first", c.Ahead, c.Behind)
	case c.Behind > 0:
		d.u.Info("%d homelab update(s) waiting on GitHub: homelab upgrade (or Setup › Update)", c.Behind)
	}
}
