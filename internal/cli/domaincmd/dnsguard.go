package domaincmd

import (
	"context"
	"fmt"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"net"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/dnsguard"
	"github.com/Snooper42/homelab-wizard/internal/dnsrelay"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// The household's devices ask one address for DNS: this machine's address
// at home (or its Tailscale address). The watchdog's look at AdGuard Home
// (dnscheck.go) asks 127.0.0.1 when it listens on every address, which
// answers however the router renumbered this machine; so on the owner's
// Mac every device lost DNS while every check passed (Nov 29, 2026). The
// guard (internal/dnsguard) asks at the address the devices use, records
// it, and says when this machine moved away from it.

// HomeDNSCheck is the watchdog's check of how the devices reach AdGuard
// Home's DNS. Home shows its words across the top.
const HomeDNSCheck = "home dns"

// TailnetSelfIP is this machine's Tailscale address, when Ad blocking on
// the tailnet runs ("" otherwise); the tests answer for it.
var TailnetSelfIP = func(ctx context.Context, client *docker.Client, report *detect.Report) string {
	ts, ok := cli.RunningContainer(report, tailnet.App)
	if _, dnsOK := cli.RunningContainer(report, tailnet.DNSApp); !ok || !dnsOK || client == nil {
		return ""
	}
	out, err := client.Exec(ctx, ts.Name, "tailscale", "status", "--json")
	if err != nil {
		return ""
	}
	self, err := tailnet.ParseStatus(out)
	if err != nil {
		return ""
	}
	return self.IP
}

// TailnetDNS is the Tailscale address to give the tailnet's DNS settings,
// and the other one that reaches AdGuard Home too. This machine's own
// Tailscale (the Mac app) comes first: it connects to the devices directly,
// where the homelab's Tailscale container only reaches them through a
// relay. It reaches AdGuard Home only while AdGuard Home's DNS listens on
// every address (not with the relay on, or bound to one address).
func (h *Cmd) TailnetDNS(ctx context.Context, client *docker.Client, report *detect.Report, env map[string]string) (ip, also string) {
	container := TailnetSelfIP(ctx, client, report)
	if dnsBound(env) == "" {
		if own := HostTailnetIP(ctx); own != "" {
			return own, container
		}
	}
	return container, ""
}

// engineName is the container engine's name (docker.Info.Runtime), "" when
// it can't be asked.
func engineName(ctx context.Context, client *docker.Client) string {
	if client == nil {
		return ""
	}
	info, err := client.Info(ctx)
	if err != nil {
		return ""
	}
	return info.Runtime()
}

// adguardConfDir is AdGuard Home's conf folder (compose/network.yaml).
func (h *Cmd) adguardConfDir(env map[string]string) string {
	return filepath.Join(appdata.Resolve(h.Root, env[appdata.Key]), "adguard-home", "conf")
}

// dnsBound is the one address AdGuard Home's DNS is published on, "" when
// it is every address (compose/network.yaml's port 53).
func dnsBound(env map[string]string) string { return dnsguard.Bound(env) }

// lookWords gives a look this system's words: its name for this machine,
// and where its settings renew the address from the router.
func (h *Cmd) lookWords(l dnsguard.Look) dnsguard.Look {
	l.Machine = h.Host.Machine
	l.NoRelay = dnsrelay.NoPort53
	if runtime.GOOS == "darwin" {
		l.Renew = "System Settings › Network › Details › TCP/IP › Renew DHCP Lease"
	}
	return l
}

// lookNow is what the guard sees: this machine's addresses now, and
// whether AdGuard Home answers at its home-network one.
func (h *Cmd) lookNow(ctx context.Context, client *docker.Client, report *detect.Report, env map[string]string) dnsguard.Look {
	look := h.lookWords(dnsguard.Look{Bound: dnsBound(env)})
	if ip, err := LanAddress(); err == nil {
		look.LAN = ip
		look.Answers = ProbeDNS(ctx, net.JoinHostPort(ip, "53"), dnsProbeTimeout) == nil
	}
	// Answering at the home address, it answers here; only when it doesn't
	// is this machine asked too, to tell "AdGuard Home is down" from "the
	// house can't reach it".
	look.Here = look.Answers || ProbeDNS(ctx, AdguardDNSAddr(env), dnsProbeTimeout) == nil
	look.Tailnet, look.TailnetAlso = h.TailnetDNS(ctx, client, report, env)
	if st, _ := report.State(tailnet.App); st == detect.Stopped {
		look.ContainerStopped = true
	}
	if look.Here && !look.Answers {
		look.Engine = engineName(ctx, client)
	}
	return look
}

// DNSGuard is the watchdog's look at how the devices reach AdGuard Home's
// DNS, run while it runs: its check (HomeDNSCheck), and an alert when
// AdGuard Home's DNS settings changed since the copy before.
func (h *Cmd) DNSGuard(ctx context.Context, client *docker.Client, report *detect.Report, env map[string]string, now time.Time) []health.Result {
	if _, ok := cli.RunningContainer(report, cli.AdguardID); !ok {
		return nil
	}
	path := dnsguard.Path(h.Root)
	rec := dnsguard.Load(path)
	save := false
	if lines, at, kept := h.watchAdguardSettings(&rec, env, now); kept {
		save = true
		if len(lines) > 0 {
			h.Alert(ctx, "tunnel-watchdog", notify.Message{
				Kind:     notify.KindDown,
				Title:    "Homelab: AdGuard Home's DNS settings changed",
				Body:     settingsChangedWords(lines, at),
				Priority: 4,
				Tags:     []string{"globe_with_meridians"},
			})
		}
	}
	look := h.lookNow(ctx, client, report, env)
	recordedAnswers(ctx, rec, &look)
	r := health.Result{Name: HomeDNSCheck, Status: 200}
	if problem := dnsguard.Problem(rec, look); problem != "" {
		r.Err = fmt.Errorf("%s", problem)
	} else if next, changed := rec.Remember(look, now); changed {
		rec, save = next, true
	}
	if save {
		if err := rec.Save(path); err != nil {
			h.UI.Warn("could not keep where the devices find AdGuard Home: %v", err)
		}
	}
	return []health.Result{r}
}

// watchAdguardSettings copies AdGuardHome.yaml when its DNS settings differ
// from the record's (and the first time), and says how they changed since
// the copy before (none the first time). kept is false when nothing was
// copied: the file unchanged, or unreadable (AdGuard Home's first run).
func (h *Cmd) watchAdguardSettings(rec *dnsguard.Record, env map[string]string, now time.Time) (lines []string, before time.Time, kept bool) {
	dir := h.adguardConfDir(env)
	s, err := dnsguard.ReadSettings(dnsguard.ConfigFile(dir))
	if err != nil {
		return nil, time.Time{}, false
	}
	if rec.Settings != nil {
		if lines = dnsguard.Changes(*rec.Settings, s); len(lines) == 0 {
			return nil, time.Time{}, false
		}
	}
	if _, err := dnsguard.Keep(dir, now); err != nil {
		h.UI.Warn("could not keep a copy of AdGuard Home's settings: %v", err)
		return nil, time.Time{}, false
	}
	before = rec.SettingsAt
	rec.Settings, rec.SettingsAt = &s, now
	return lines, before, true
}

// settingsChangedWords is the alert for a change to AdGuard Home's DNS
// settings: what changed, and how to put the copy before back.
func settingsChangedWords(lines []string, before time.Time) string {
	body := "AdGuard Home's DNS settings are not what they were"
	if !before.IsZero() {
		body += " on " + before.Local().Format("Mon Jan 2, 3:04 PM")
	}
	body += ":\n" + strings.Join(lines, "\n")
	return body + "\n\nIf you changed them on AdGuard Home's page, all is well. If not (an update, say), and the house can't look names up: homelab adguard restore shows the copy from before, and homelab adguard restore --apply puts it back."
}

// keepAdguardCopy keeps a copy of AdGuardHome.yaml before the homelab
// changes AdGuard Home's settings itself (the *.domain rewrite). Unreadable
// (AdGuard Home's first run) leaves nothing to keep.
func (h *Cmd) keepAdguardCopy(env map[string]string) {
	_ = dnsguard.KeepBefore(h.adguardConfDir(env))
}

// adguardCheck prints, without changing anything, everything that decides
// whether the devices can look names up through AdGuard Home: this
// machine's addresses, the ones the devices were set up with, where the
// container publishes DNS, AdGuard Home's own DNS settings, and a fresh
// lookup at each address.
func (h *Cmd) adguardCheck(ctx context.Context) error {
	u := h.UI
	env := h.EnvMap()
	rec := dnsguard.Load(dnsguard.Path(h.Root))
	u.Title("AdGuard Home's DNS on this machine")
	var report *detect.Report
	client, err := h.Docker(ctx)
	if err == nil {
		if containers, cerr := client.Containers(ctx); cerr == nil {
			report = detect.Analyze(h.Catalog, containers)
		}
	}
	look := h.lookWords(dnsguard.Look{Bound: dnsBound(env)})
	if ip, lerr := LanAddress(); lerr == nil {
		look.LAN = ip
	} else {
		u.Warn("this machine's home-network address: %v", lerr)
	}
	if report != nil {
		look.Tailnet, look.TailnetAlso = h.TailnetDNS(ctx, client, report, env)
		if st, _ := report.State(tailnet.App); st == detect.Stopped {
			look.ContainerStopped = true
		}
	}
	u.Printf("  This machine's home-network address  %s\n", cmp0(look.LAN, "none found"))
	u.Printf("  Its Tailscale address                %s\n", cmp0(look.Tailnet, "none (Ad blocking on the tailnet not running)"))
	if look.TailnetAlso != "" {
		u.Printf("  (its own Tailscale; the homelab's    %s)\n", look.TailnetAlso)
	}
	if rec.LAN != "" || rec.Tailnet != "" {
		u.Printf("  The devices were set up to ask       %s\n", strings.Join(nonEmpty(rec.LAN, rec.Tailnet), " and "))
	} else {
		u.Printf("  The devices were set up to ask       not recorded yet (the watchdog records it once AdGuard Home answers)\n")
	}
	switch {
	case err != nil:
		u.Warn("the container engine: %v", err)
	case report == nil:
		u.Warn("could not list the containers")
	default:
		if c, ok := cli.RunningContainer(report, cli.AdguardID); ok {
			var ports []string
			for _, p := range c.Ports {
				if p.Port == 53 {
					ports = append(ports, fmt.Sprintf("%s:%d/%s", cmp0(p.HostIP, "0.0.0.0"), p.HostPort, p.Protocol))
				}
			}
			u.OK("AdGuard Home runs (%s); its DNS is published on %s", c.Name, cmp0(strings.Join(ports, ", "), "no port 53"))
		} else {
			u.Warn("AdGuard Home is not running: homelab start adguard-home")
		}
	}
	if look.Bound != "" {
		u.Printf("  Published only on                    %s (ADGUARD_DNS_BIND_IP or LAN_BIND_IP)\n", look.Bound)
	}
	switch {
	case env[RelayKey] == "true":
		u.Printf("  The DNS relay                        on: this machine answers the house on port 53 and passes it to %s\n", dnsguard.HereAddr(env))
	case dnsrelay.NoPort53:
		// macOS keeps port 53 at one address for administrators (ISSUE-0029).
		u.Printf("  The DNS relay                        not on a Mac (homelab adguard names tailnet)\n")
	default:
		u.Printf("  The DNS relay                        off (homelab adguard relay on)\n")
	}
	dir := h.adguardConfDir(env)
	if s, serr := dnsguard.ReadSettings(dnsguard.ConfigFile(dir)); serr != nil {
		u.Warn("AdGuard Home's settings: %v", serr)
	} else {
		u.Printf("  AdGuard Home listens on (bind_hosts)  %s, port %d\n", strings.Join(s.BindHosts, ", "), s.Port)
		u.Printf("  Upstream DNS servers                 %s\n", cmp0(strings.Join(s.Upstream, ", "), "none"))
		if len(s.Bootstrap) > 0 {
			u.Printf("  Bootstrap DNS servers                %s\n", strings.Join(s.Bootstrap, ", "))
		}
		if rec.Settings != nil {
			if lines := dnsguard.Changes(*rec.Settings, s); len(lines) > 0 {
				u.Warn("changed since the watchdog's copy: %s", strings.Join(lines, "; "))
			}
		}
	}
	copies := dnsguard.Copies(dir)
	if len(copies) > 0 {
		u.Printf("  Copies of its settings kept          %d, the newest from %s (%s)\n", len(copies), dnsguard.CopyTime(copies[0]).Local().Format("Mon Jan 2, 3:04 PM"), dnsguard.CopiesDir(dir))
	}
	u.Title("A fresh lookup (a name no cache holds)")
	asks := []string{AdguardDNSAddr(env)}
	if look.LAN != "" {
		if a := net.JoinHostPort(look.LAN, "53"); a != asks[0] {
			asks = append(asks, a)
		}
	}
	for i, addr := range asks {
		if perr := ProbeDNS(ctx, addr, dnsProbeTimeout); perr != nil {
			u.Fail("%s doesn't answer: %v", addr, perr)
		} else {
			u.OK("%s answers", addr)
			if i == 0 {
				look.Here = true
			}
			if look.LAN != "" && addr == net.JoinHostPort(look.LAN, "53") {
				look.Answers = true
			}
		}
	}
	if look.Here && !look.Answers {
		look.Engine = engineName(ctx, client)
	}
	if look.Tailnet != "" {
		u.Info("%s (Tailscale) is asked from a Tailscale device: nslookup example.com %s", look.Tailnet, look.Tailnet)
	}
	if perr := ProbeDNS(ctx, PublicResolvers[0], dnsProbeTimeout); perr != nil {
		u.Warn("public DNS (%s) doesn't answer either: this machine's internet looks down", PublicResolvers[0])
	}
	asked := recordedAnswers(ctx, rec, &look)
	if p := dnsguard.Problem(rec, look); p != "" {
		u.Println()
		u.Warn("%s", p)
	} else if rec.LAN != "" {
		u.Println()
		u.OK("nothing moved: the devices' address is this machine's")
	}
	// The container's address, as the devices' (not when it was only found
	// answering by asking it, as the Mac's own may be: recordedAnswers).
	if rec.Tailnet != "" && rec.Tailnet == look.TailnetAlso && !asked {
		u.Info("Tailscale devices ask %s, the homelab's Tailscale container, which reaches them only through a relay; %s, this machine's own Tailscale, connects directly: change the nameserver to it in the Tailscale admin console, then homelab adguard accept", rec.Tailnet, look.Tailnet)
	}
	h.WarnHostDNS(ctx)
	devicesWords(u, look)
	return nil
}

// devicesWords ends the check with what to give the phones and computers
// (the owner, Nov 30: "make it easy for me to locate the DNS"): the address
// that answers, and only one that does.
func devicesWords(u *ui.UI, look dnsguard.Look) {
	u.Title("What to give the phones and computers")
	switch {
	case look.LAN != "" && look.Answers:
		u.OK("Their DNS, or your router's DNS setting: %s", look.LAN)
		u.Info("keep it this machine's: reserve %s for it in your router (a DHCP reservation)", look.LAN)
	case look.LAN != "":
		u.Fail("No address on your home network answers (%s doesn't): leave their DNS on Automatic", look.LAN)
	default:
		u.Fail("This machine has no home-network address: leave their DNS on Automatic")
	}
	if look.Tailnet != "" {
		u.OK("Devices with Tailscale on: %s, once, in the Tailscale admin console › DNS › Nameservers, with Override DNS servers on", look.Tailnet)
	}
}

func cmp0(v, none string) string {
	if v == "" {
		return none
	}
	return v
}

func nonEmpty(vs ...string) []string {
	var out []string
	for _, v := range vs {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// adguardAccept records this machine's addresses now as the ones the
// devices ask: after they (or the router) were pointed at the new one.
func (h *Cmd) adguardAccept(ctx context.Context) error {
	look := dnsguard.Look{}
	ip, err := LanAddress()
	if err != nil {
		return err
	}
	look.LAN = ip
	if client, cerr := h.Docker(ctx); cerr == nil {
		if containers, lerr := client.Containers(ctx); lerr == nil {
			look.Tailnet, _ = h.TailnetDNS(ctx, client, detect.Analyze(h.Catalog, containers), h.EnvMap())
		}
	}
	path := dnsguard.Path(h.Root)
	rec := dnsguard.Load(path).Accept(look, time.Now())
	if err := rec.Save(path); err != nil {
		return err
	}
	h.UI.OK("the devices ask %s for DNS now; the watchdog says so if this machine moves from it", strings.Join(nonEmpty(rec.LAN, rec.Tailnet), " and "))
	return nil
}

// adguardRestore shows the newest copy of AdGuardHome.yaml whose DNS
// settings differ from now's, and with apply puts it back: AdGuard Home
// stopped, today's file kept as a copy first, the copy in its place, and
// AdGuard Home started again.
func (h *Cmd) adguardRestore(ctx context.Context, apply bool) error {
	u := h.UI
	env := h.EnvMap()
	dir := h.adguardConfDir(env)
	now, err := dnsguard.ReadSettings(dnsguard.ConfigFile(dir))
	if err != nil {
		return err
	}
	from, before := dnsguard.Before(dir, now)
	if from == "" {
		u.OK("every copy kept has the DNS settings AdGuard Home has now: nothing to put back")
		return nil
	}
	u.Title("Putting back AdGuard Home's settings from " + dnsguard.CopyTime(from).Local().Format("Mon Jan 2, 3:04 PM"))
	for _, l := range dnsguard.Changes(now, before) {
		u.Printf("  %s\n", l)
	}
	u.Printf("  %s\n", u.Dim("The whole file goes back, so anything else changed on AdGuard Home's page since then goes back too."))
	if !apply {
		u.Info("nothing changed yet: homelab adguard restore --apply puts it back")
		return nil
	}
	if _, err := dnsguard.Keep(dir, time.Now()); err != nil {
		return fmt.Errorf("keeping today's settings first: %w", err)
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	data, err := dnsguard.ReadCopy(dir, from)
	if err != nil {
		return err
	}
	c, running := cli.RunningContainer(detect.Analyze(h.Catalog, containers), cli.AdguardID)
	put := func() error { return lockedfile.WriteIn(dir, filepath.Base(dnsguard.ConfigFile(dir)), data, 0o600) }
	if running {
		// AdGuard Home writes its file as it stops: stopped first, the
		// copy goes in after. It starts again whatever happens: the
		// household's devices look every name up through it.
		// Noted, so that it does even if this machine stops meanwhile.
		path := stopped.Path(h.Root)
		if err := stopped.NoteForAJob(path, time.Now(), cli.AdguardID); err != nil {
			return err
		}
		if err = client.WhileStopped(ctx, c.Name, put); err == nil {
			_ = stopped.JobDone(path, cli.AdguardID) // it runs: the awake job forgets it too
		}
	} else {
		err = put()
	}
	if err != nil {
		return fmt.Errorf("putting back AdGuard Home's settings: %w", err)
	}
	rec := dnsguard.Load(dnsguard.Path(h.Root))
	rec.Settings, rec.SettingsAt = &before, time.Now()
	if err := rec.Save(dnsguard.Path(h.Root)); err != nil {
		return err
	}
	u.OK("AdGuard Home has its settings from %s again; today's are kept in %s", dnsguard.CopyTime(from).Local().Format("Mon Jan 2, 3:04 PM"), dnsguard.CopiesDir(dir))
	return nil
}

// AdguardLogs is AdGuard Home's log of the last hour (its own, on stderr
// as on stdout); the tests write it.
var AdguardLogs = func(ctx context.Context, client *docker.Client, name string) string {
	out, _ := procattr.Hide(exec.CommandContext(ctx, client.Bin, "logs", "--since", "1h", name)).CombinedOutput()
	return string(out)
}

// DoctorUpstreams says when one upstream DNS server carries the house (when
// it drops a connection, every lookup fails), and when AdGuard Home's log
// shows its upstreams failing again and again (the owner's, Nov 29: Quad9's
// unexpected EOF and a 502).
func (h *Cmd) DoctorUpstreams(ctx context.Context, client *docker.Client, report *detect.Report) {
	c, ok := cli.RunningContainer(report, cli.AdguardID)
	if !ok {
		return
	}
	u := h.UI
	if s, err := dnsguard.ReadSettings(dnsguard.ConfigFile(h.adguardConfDir(h.EnvMap()))); err == nil {
		servers := dnsguard.Servers(s.Upstream)
		if dnsguard.SingleUpstream(s) {
			u.Warn("AdGuard Home asks one upstream DNS server (%s): when it drops a connection, every lookup in the house fails. Add a second in AdGuard Home (Settings › DNS settings, Parallel requests), or, if you never chose one, homelab adguard setup gives it two over TLS", strings.Join(append(servers, "none")[:max(1, len(servers))], ", "))
		} else {
			u.OK("AdGuard Home asks %d upstream DNS servers", len(servers))
		}
	}
	if n, server := dnsguard.UpstreamFailures(AdguardLogs(ctx, client, c.Name)); n >= dnsguard.FailuresToSay {
		u.Warn("AdGuard Home couldn't get answers from %s %d times in the last hour (unexpected EOF or 502), so lookups failed: give it a second upstream asked in parallel (homelab adguard setup does, if you never chose your own)", server, n)
	}
}

// recordedAnswers keeps the Tailscale address the devices were set up with
// (rec.Tailnet) among the ones that reach AdGuard Home when it answers a
// lookup there, though the look found another. The watchdog, run in the
// background, may not get an answer from the Mac's Tailscale app that
// Terminal gets; it then saw only the homelab container's address, said
// Tailscale had given the Mac a new address, and told the owner to move the
// tailnet's DNS to the container (the owner's Home, Dec 2). Whether the
// devices have DNS is whether that address answers, asked directly.
// Whether it was added so.
func recordedAnswers(ctx context.Context, rec dnsguard.Record, look *dnsguard.Look) bool {
	r := rec.Tailnet
	if r == "" || r == look.Tailnet || r == look.TailnetAlso {
		return false
	}
	if ProbeDNS(ctx, net.JoinHostPort(r, "53"), dnsProbeTimeout) != nil {
		return false
	}
	if look.Tailnet == "" {
		look.Tailnet = r
	} else {
		look.TailnetAlso = r
	}
	return true
}
