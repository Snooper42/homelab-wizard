package install

import (
	"slices"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/tailnet"
)

// AddressSteps are the commands that give the apps just started their https addresses, on the domain or on the tailnet:
// what homelab install does in a terminal, for the app and the web page, which install by themselves.
func AddressSteps(ids []string) [][]string {
	if len(ids) == 0 {
		return nil
	}
	steps := [][]string{{"domain", "setup", "--auto", "--apps", strings.Join(ids, ",")}}
	if slices.Contains(ids, "adguard-home") || slices.Contains(ids, tailnet.DNSApp) {
		steps = append(steps, []string{"adguard", "setup", "--auto"})
	}
	return steps
}
