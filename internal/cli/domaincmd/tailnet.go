package domaincmd

import (
	"bytes"
	"context"
	"fmt"
	"github.com/Snooper42/homelab-wizard/internal/appdata"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/api"
	"github.com/Snooper42/homelab-wizard/internal/asleep"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
)

// TailnetCmd is Home mode: every app at https://homelab.<tailnet>.ts.net:<port>
// without a domain. `homelab tailnet setup` writes Tailscale's serve
// config for the running apps; installs run it by themselves.
func (h *Cmd) TailnetCmd(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "login" {
		return h.tailnetLogin(ctx)
	}
	if len(args) == 0 || args[0] != "setup" {
		return fmt.Errorf("usage: homelab tailnet setup | homelab tailnet login")
	}
	fs := cli.NewFlags("tailnet setup")
	auto := fs.Bool("auto", false, "")
	if _, err := cli.ParseFlags(fs, args[1:]); err != nil {
		return err
	}
	return h.tailnetSetup(ctx, *auto)
}

// tailnetSetup gives the running apps their tailnet addresses. With auto
// (after an install) it says nothing when Tailscale is not set up yet.
func (h *Cmd) tailnetSetup(ctx context.Context, auto bool) error {
	u := h.UI
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	report := detect.Analyze(h.Catalog, containers)
	// Without a domain and without the container, this machine's own
	// Tailscale (the Mac app) serves the addresses (DEV-11).
	if st, _ := report.State(tailnet.App); tailnet.ServeOnHost(h.EnvMap(), st != detect.NotInstalled, func() bool { return HostConnected(ctx) }) {
		return h.tailnetOnHost(ctx, client, report, auto)
	}
	ctr, ok := cli.RunningContainer(report, tailnet.App)
	if !ok {
		if auto {
			return nil
		}
		return fmt.Errorf("Tailscale is not running: homelab install tailscale (or Choose apps › Tailscale)")
	}
	self, err := tailscaleSelf(ctx, client, ctr.Name)
	if err != nil {
		return err
	}
	if !self.Running && self.State == "NeedsLogin" && !auto {
		if self, err = h.signInTailscale(ctx, client, ctr.Name, self); err != nil {
			return err
		}
	}
	if !self.Running || self.Host == "" {
		if auto {
			return nil
		}
		return fmt.Errorf("Tailscale is %s, not connected: homelab tailnet login signs it in", self.State)
	}

	env := h.EnvMap()
	running := h.tailnetApps(ctx, report, env)
	routes := tailnet.Routes(running, compose.MapLookup(env))
	forwards := tailnet.Forwards(running, compose.MapLookup(env))
	cfg := tailnet.ServeConfig(routes, forwards...)
	dir := appdata.Path(h.Root, "tailscale")
	old, _ := lockedfile.ReadIn(dir, "serve.json")
	if !bytes.Equal(old, cfg) {
		if err := lockedfile.WriteIn(dir, "serve.json", cfg, 0o644); err != nil {
			return err
		}
	}
	if err := h.tailnetAddresses(ctx, client, report, routes, self.Host, nil); err != nil {
		return err
	}
	if env["HOMELAB_DOMAIN"] != "" && !auto {
		u.Info("apps keep their %s addresses", env["HOMELAB_DOMAIN"])
	}
	if !self.HTTPS {
		u.Warn("the tailnet gives out no certificates yet, so the addresses do not open: Tailscale admin console › DNS › turn on MagicDNS and HTTPS Certificates")
	}
	if auto && bytes.Equal(old, cfg) {
		return nil
	}
	h.tailnetTable(routes, forwards, self.Host)
	return nil
}

// tailnetApps are the running apps that go on the tailnet.
func (h *Cmd) tailnetApps(ctx context.Context, report *detect.Report, env map[string]string) []*catalog.App {
	var running []*catalog.App
	// One asleep keeps its address: opening it from Homelab Wizard wakes it.
	held := stopped.Load(stopped.Path(h.Root))
	for _, a := range h.Catalog.Apps {
		// TAILNET_ADMIN_APPS=false keeps the homelab's own admin pages
		// (the proxy, AdGuard, Duplicati, …) off the tailnet: this machine only.
		if env["TAILNET_ADMIN_APPS"] == "false" && a.Admin() && a.ID != "homepage" && a.ID != "homelab-companion" {
			continue
		}
		if n := a.Native(); n != nil {
			if api.NativeUp(ctx, n.Port) {
				running = append(running, a)
			}
		} else if st, _ := report.State(a.ID); a.ID != tailnet.App && (st == detect.Running || held[a.ID].Why == asleep.Why) {
			running = append(running, a)
		}
	}
	return append(running, h.Catalog.HelpersOn(compose.MapLookup(env))...)
}

// tailnetAddresses writes the tailnet's name (TAILSCALE_HOST) and, without
// a domain, each app's own address setting, into .env, with extra settings
// (who serves them), and recreates the running apps whose setting changed.
func (h *Cmd) tailnetAddresses(ctx context.Context, client *docker.Client, report *detect.Report, routes []tailnet.Route, host string, extra map[string]string) error {
	env := h.EnvMap()
	// Without a domain, the apps that need their own address (sign-in,
	// links) get the tailnet one in their URL setting; the ones running are
	// recreated. With a domain, their https://<name>.<domain> addresses win
	// (clearTailnetURLs), so their settings and containers are left alone.
	want := map[string]string{"TAILSCALE_HOST": host}
	for k, v := range extra {
		want[k] = v
	}
	dom := env["HOMELAB_DOMAIN"]
	for _, r := range routes {
		if v := r.App.Meta.URL; v != "" && dom == "" {
			want[v] = "https://" + tailnet.Address(host, r.Port)
		}
	}
	changed := map[*compose.File]bool{}
	f, err := envfile.Load(h.EnvFile)
	if err != nil {
		return err
	}
	dirty := false
	for k, v := range want {
		if cur, _ := f.Get(k); cur != v {
			f.Set(k, v)
			dirty = true
			for _, r := range routes {
				if r.App.Meta.URL == k {
					changed[r.App.File] = true
				}
			}
		}
	}
	if dirty {
		if err := f.Save(); err != nil {
			return err
		}
	}
	if err := h.recreate(ctx, client, report, changed, "with its tailnet address"); err != nil {
		return err
	}
	return nil
}

// tailnetTable lists the apps' tailnet addresses.
func (h *Cmd) tailnetTable(routes []tailnet.Route, forwards []tailnet.Forward, host string) {
	u := h.UI
	u.Title("On your tailnet")
	var rows [][]string
	for _, r := range routes {
		rows = append(rows, []string{u.Cyan("https://" + tailnet.Address(host, r.Port)), r.App.Name()})
	}
	web := map[int]bool{}
	for _, r := range routes {
		web[r.Port] = true
	}
	for _, f := range forwards {
		if web[f.Port] {
			continue // the page keeps the port (ServeConfig)
		}
		rows = append(rows, []string{u.Cyan("tcp://" + tailnet.Address(host, f.Port)), f.App.Name() + " devices"})
	}
	u.Table(nil, rows)
	u.Printf("\n  %s\n", u.Dim("Open these on any device signed in to your Tailscale account, at home or away."))
}

// recreate brings up the running apps of each changed Compose file again,
// so they pick up new settings (compose recreates only what changed).
func (h *Cmd) recreate(ctx context.Context, client *docker.Client, report *detect.Report, changed map[*compose.File]bool, why string) error {
	for file := range changed {
		var ids, profiles []string
		for _, a := range h.Catalog.Apps {
			if st, _ := report.State(a.ID); a.File == file && a.Native() == nil && st == detect.Running {
				ids = append(ids, a.ID)
				profiles = append(profiles, a.Profiles...)
			}
		}
		if len(ids) == 0 {
			continue
		}
		var apps []*catalog.App
		for _, id := range ids {
			if a, ok := h.Catalog.Get(id); ok {
				apps = append(apps, a)
			}
		}
		if err := h.DumpBefore(ctx, client, apps, "they restart "+why); err != nil {
			return err
		}
		h.UI.Info("restarting %s %s", strings.Join(ids, ", "), why)
		if err := client.Compose(ctx, h.Project(file), profiles, append([]string{"up", "--detach", "--no-deps"}, ids...)...); err != nil {
			return err
		}
	}
	return nil
}

// clearTailnetURLs empties the URL settings tailnet setup wrote, once the
// homelab has a domain, so the apps go back to https://<name>.<domain>.
// It returns the Compose files whose apps need recreating.
func (h *Cmd) clearTailnetURLs(env *envfile.File) map[*compose.File]bool {
	changed := map[*compose.File]bool{}
	host, _ := env.Get("TAILSCALE_HOST")
	if host == "" {
		return changed
	}
	for _, a := range h.Catalog.Apps {
		if v := a.Meta.URL; v != "" {
			if cur, _ := env.Get(v); strings.HasPrefix(cur, "https://"+host+":") {
				env.Set(v, "")
				changed[a.File] = true
			}
		}
	}
	return changed
}

// tailscaleSelf reads Tailscale's status in its container.
func tailscaleSelf(ctx context.Context, client *docker.Client, ctr string) (tailnet.Self, error) {
	out, err := client.Exec(ctx, ctr, "tailscale", "status", "--json")
	if err != nil {
		return tailnet.Self{}, fmt.Errorf("reading Tailscale's status: %w", err)
	}
	return tailnet.ParseStatus(out)
}

// tailnetLogin signs Tailscale in when it waits for a login.
func (h *Cmd) tailnetLogin(ctx context.Context) error {
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	ctr, ok := cli.RunningContainer(detect.Analyze(h.Catalog, containers), tailnet.App)
	if !ok {
		return fmt.Errorf("Tailscale is not running: homelab install tailscale")
	}
	self, err := tailscaleSelf(ctx, client, ctr.Name)
	if err != nil {
		return err
	}
	if self.Running {
		h.UI.OK("Tailscale is signed in as %s", self.Host)
		return nil
	}
	_, err = h.signInTailscale(ctx, client, ctr.Name, self)
	return err
}

// loginWait is how long signing in to Tailscale may take.
var loginWait = 5 * time.Minute

// signInTailscale opens Tailscale's sign-in page (no auth key needed) and
// waits until the login went through.
func (h *Cmd) signInTailscale(ctx context.Context, client *docker.Client, ctr string, self tailnet.Self) (tailnet.Self, error) {
	u := h.UI
	// Just started, Tailscale shows its link a few seconds later, or, with
	// an auth key, signs itself in meanwhile (Setup installs it and sets
	// the addresses up in one go).
	link := loginLink(ctx, client, ctr, self)
	for deadline := time.Now().Add(LinkWait); link == ""; link = loginLink(ctx, client, ctr, self) {
		if time.Now().After(deadline) {
			return self, fmt.Errorf("Tailscale waits for a login but shows no sign-in link yet; try again in a minute (homelab logs tailscale), or put an auth key in TAILSCALE_AUTHKEY")
		}
		select {
		case <-ctx.Done():
			return self, ctx.Err()
		case <-time.After(LoginPoll):
		}
		if s, err := tailscaleSelf(ctx, client, ctr); err == nil {
			if s.Running {
				u.OK("Tailscale is signed in as %s", s.Host)
				return s, nil
			}
			self = s
		}
	}
	u.Info("sign in to Tailscale: %s", link)
	openLink(link)
	u.Info("%s", u.Dim("waiting for the sign-in (up to 5 minutes)…"))
	deadline := time.Now().Add(loginWait)
	for {
		if s, err := tailscaleSelf(ctx, client, ctr); err == nil && s.Running {
			u.OK("Tailscale is signed in as %s", s.Host)
			return s, nil
		}
		if time.Now().After(deadline) {
			return self, fmt.Errorf("Tailscale is still waiting for the sign-in; open %s, then run this again", link)
		}
		select {
		case <-ctx.Done():
			return self, ctx.Err()
		case <-time.After(LoginPoll):
		}
	}
}

// LoginPoll is how often signInTailscale checks.
var LoginPoll = 3 * time.Second

// LinkWait is how long signInTailscale waits for the sign-in link (or for
// an auth key to sign Tailscale in) before it gives up.
var LinkWait = time.Minute

// loginLink is the sign-in link Tailscale shows, from its status or, before
// that has it, its log; "" while it shows none.
func loginLink(ctx context.Context, client *docker.Client, ctr string, self tailnet.Self) string {
	if self.AuthURL != "" {
		return self.AuthURL
	}
	logs, _ := client.Runner.Output(ctx, client.Bin, "logs", "--tail", "200", ctr)
	if all := tailnet.LoginLink.FindAll(logs, -1); len(all) > 0 {
		return string(all[len(all)-1])
	}
	return ""
}

// Browsable is whether link is a web page to hand the system's opener:
// https with a host and nothing else (N50). The opener (open, xdg-open,
// rundll32's FileProtocolHandler) would as readily start a program or open
// a file, and Tailscale's sign-in link comes from its container's status.
func Browsable(link string) bool {
	u, err := url.Parse(link)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && !strings.HasPrefix(link, "-")
}

// openLink opens a web page in the default browser, best effort; anything
// but one (browsable) is only shown, never opened.
func openLink(url string) {
	if !Browsable(url) {
		return
	}
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", url)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	if os.Getenv("HOMELAB_NO_BROWSER") == "" {
		_ = c.Start()
	}
}
