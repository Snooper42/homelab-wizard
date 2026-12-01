package tailnet

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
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
