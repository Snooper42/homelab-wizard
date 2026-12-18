package tailnet

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/procattr"
)

// The machine's own Tailscale: the app installed on the Mac (or tailscale
// on a Linux or Windows host), apart from the homelab's Tailscale
// container. Running on the machine itself, it gets direct connections to
// the household's devices that the container, behind the container
// engine's network and the router's, doesn't (the owner's Mac, Dec 1,
// 2026: the container only ever reached the iPhone through a relay, the
// Mac's own app directly). So the apps' names can lead to its address
// (NamesKey), and AdGuard Home's DNS is reached there.

// NamesKey, true in .env, points AdGuard Home's *.domain rewrite at this
// machine's own Tailscale address instead of its home-network address: the
// apps' names then open the same at home and away, on every device with
// Tailscale whose DNS is AdGuard Home's.
const NamesKey = "NAMES_ON_TAILNET"

// macCLI is where the Mac app keeps its command line (the tests point it
// elsewhere).
var macCLI = "/Applications/Tailscale.app/Contents/MacOS/Tailscale"

// HostCLI is the command line of this machine's own Tailscale, "" when
// none is installed: the Mac app's own, else tailscale on the PATH.
func HostCLI() string { return hostCLI(runtime.GOOS) }

// hostCLI is HostCLI on the system goos names (the tests take each).
func hostCLI(goos string) string {
	if goos == "darwin" {
		if _, err := os.Stat(macCLI); err == nil {
			return macCLI
		}
	}
	if p, err := exec.LookPath("tailscale"); err == nil {
		return p
	}
	return ""
}

// Host is this machine's own Tailscale, as its command line says.
type Host struct {
	Self
	// AcceptsDNS: it uses the tailnet's DNS settings for this machine
	// itself (Use Tailscale DNS settings; the CorpDNS preference). On the
	// machine that runs AdGuard Home, that makes it ask itself, so it
	// can't look anything up while AdGuard Home is down.
	AcceptsDNS bool
}

// ParsePrefs reads whether this machine uses the tailnet's DNS from
// `tailscale debug prefs`.
func ParsePrefs(data []byte) (acceptsDNS bool, err error) {
	var p struct{ CorpDNS *bool }
	if err := json.Unmarshal(data, &p); err != nil {
		return false, fmt.Errorf("Tailscale's settings could not be read: %w", err)
	}
	if p.CorpDNS == nil {
		return false, fmt.Errorf("Tailscale's settings say nothing of its DNS (CorpDNS)")
	}
	return *p.CorpDNS, nil
}

// ServeKey in .env says who serves the apps' tailnet addresses without a
// domain: "host" (this machine's own Tailscale, tailscale serve) or
// "container" (the homelab's Tailscale container). Unset, homelab tailnet
// setup picks the host when the container isn't installed and this
// machine's own Tailscale is connected, and writes the choice down (DEV-11).
const ServeKey = "TAILNET_SERVE"

// ServeOnHost reports whether this machine's own Tailscale serves the apps'
// addresses (ServeKey). A domain gives them their names instead.
// hostConnected is asked only when it decides.
func ServeOnHost(env map[string]string, containerInstalled bool, hostConnected func() bool) bool {
	if env["HOMELAB_DOMAIN"] != "" {
		return false
	}
	switch env[ServeKey] {
	case "host":
		return true
	case "container":
		return false
	}
	return !containerInstalled && hostConnected != nil && hostConnected()
}

// HostServeArgs are the tailscale serve commands that put the routes and
// forwards on this machine's own Tailscale: each app's page over HTTPS on
// its own port, a forward's port as plain TCP. The apps answer on this
// machine's ports, so each points at 127.0.0.1.
func HostServeArgs(routes []Route, forwards []Forward) [][]string {
	var out [][]string
	web := map[int]bool{}
	for _, r := range routes {
		web[r.Port] = true
		out = append(out, []string{"serve", "--bg", fmt.Sprintf("--https=%d", r.Port), fmt.Sprintf("http://127.0.0.1:%d", r.Port)})
	}
	for _, f := range forwards {
		if web[f.Port] {
			continue
		}
		out = append(out, []string{"serve", "--bg", fmt.Sprintf("--tcp=%d", f.Port), fmt.Sprintf("tcp://127.0.0.1:%d", f.Port)})
	}
	return out
}

// HostServeOff are the commands that take ports this homelab served before,
// and no longer does, off this machine's own Tailscale; its other serve
// settings (the owner's own) are left as they are.
func HostServeOff(before, now [][]string) [][]string {
	keep := map[string]bool{}
	for _, a := range now {
		keep[a[2]] = true
	}
	var out [][]string
	for _, a := range before {
		if len(a) > 2 && !keep[a[2]] {
			out = append(out, []string{"serve", a[2], "off"})
		}
	}
	return out
}

// HostConnected reports whether this machine's own Tailscale is installed
// and connected, as `tailscale status --json` says.
func HostConnected(ctx context.Context) bool {
	cli := HostCLI()
	if cli == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := procattr.Hide(exec.CommandContext(ctx, cli, "status", "--json")).Output() // #nosec G204 -- Tailscale's own CLI, fixed arguments
	if err != nil {
		return false
	}
	s, err := ParseStatus(out)
	return err == nil && s.Running
}
