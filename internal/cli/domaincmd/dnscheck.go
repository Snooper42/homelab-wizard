package domaincmd

import (
	"context"
	"fmt"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/dnsguard"
	"github.com/Snooper42/homelab-wizard/internal/dnsprobe"
	"github.com/Snooper42/homelab-wizard/internal/health"
)

// AdGuard Home's own check is its DNS, not its web page: on Nov 28, 2026 it
// lost its upstream for half an hour while its page answered, so the
// watchdog saw nothing wrong and every device in the house lost the
// internet. The watchdog now asks it a name no cache holds (dnsprobe), and
// the agent asks every minute, so a restart comes within minutes.

// dnsProbeTimeout is how long one lookup may take: AdGuard Home answers in
// milliseconds when well, and a phone gives up in a few seconds.
const dnsProbeTimeout = 3 * time.Second

// PublicResolvers are asked when AdGuard Home does not answer. If they do
// not either, this machine's internet is down, and a restart would not help.
var PublicResolvers = []string{"1.1.1.1:53", "9.9.9.9:53"}

// ProbeDNS is dnsprobe.Answers; the tests answer for it.
var ProbeDNS = dnsprobe.Answers

// DNSHealth is what one look at AdGuard Home's DNS found.
type DNSHealth int

const (
	DNSOK          DNSHealth = iota // it answered
	DNSAdguardDown                  // it did not, and public DNS did: its fault
	DNSOffline                      // neither did: the internet, not AdGuard Home
)

// AdguardDNSAddr is where this machine reaches AdGuard Home's DNS: the
// address its port 53 is published on (compose/network.yaml), or this
// machine itself when it is published on every address.
func AdguardDNSAddr(env map[string]string) string { return dnsguard.HereAddr(env) }

// CheckDNS asks AdGuard Home, then, when it does not answer and askPublic,
// the public resolvers. Without askPublic a failure is DNSAdguardDown
// untold: the agent's probe skips public DNS until AdGuard Home has
// answered once, so a homelab without it asks nobody every minute.
func CheckDNS(ctx context.Context, env map[string]string, askPublic bool) (DNSHealth, error) {
	err := ProbeDNS(ctx, AdguardDNSAddr(env), dnsProbeTimeout)
	if err == nil {
		return DNSOK, nil
	}
	if !askPublic {
		return DNSAdguardDown, err
	}
	for _, addr := range PublicResolvers {
		if ProbeDNS(ctx, addr, dnsProbeTimeout) == nil {
			return DNSAdguardDown, err
		}
	}
	return DNSOffline, err
}

// AdguardDNSResult turns a look at AdGuard Home's DNS into its watchdog
// check, and whether a restart may help: only when public DNS answers.
func AdguardDNSResult(ctx context.Context, env map[string]string, r health.Result) (health.Result, bool) {
	switch st, err := CheckDNS(ctx, env, true); st {
	case DNSAdguardDown:
		r.Err = fmt.Errorf("not answering DNS (%v), so the devices that use it can't open anything", err)
		return r, true
	case DNSOffline:
		r.Err = fmt.Errorf("can't look up names, and neither can public DNS: this machine's internet looks down")
	}
	return r, false
}

// DNSWatch decides when the agent runs the watchdog early because AdGuard
// Home stopped answering while public DNS did: on the second and the fourth
// minute in a row, the watchdog's two failing runs that confirm it and
// restart it (heal), and not again until it answers. It must have answered
// since the agent started: one not set up, or stopped on purpose, is left to
// the watchdog's usual round. A minute offline counts neither way.
type DNSWatch struct {
	Answered bool
	fails    int
}

func (w *DNSWatch) Step(h DNSHealth) (runNow bool) {
	switch h {
	case DNSOK:
		w.Answered, w.fails = true, 0
		return false
	case DNSOffline:
		return false
	}
	w.fails++
	return w.Answered && (w.fails == 2 || w.fails == 4)
}
