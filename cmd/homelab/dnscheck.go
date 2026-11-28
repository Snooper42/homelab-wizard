package main

import (
	"context"
	"fmt"
	"net"
	"time"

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

// publicResolvers are asked when AdGuard Home does not answer. If they do
// not either, this machine's internet is down, and a restart would not help.
var publicResolvers = []string{"1.1.1.1:53", "9.9.9.9:53"}

// probeDNS is dnsprobe.Answers; the tests answer for it.
var probeDNS = dnsprobe.Answers

// dnsHealth is what one look at AdGuard Home's DNS found.
type dnsHealth int

const (
	dnsOK          dnsHealth = iota // it answered
	dnsAdguardDown                  // it did not, and public DNS did: its fault
	dnsOffline                      // neither did: the internet, not AdGuard Home
)

// adguardDNSAddr is where this machine reaches AdGuard Home's DNS: the
// address its port 53 is published on (compose/network.yaml), or this
// machine itself when it is published on every address.
func adguardDNSAddr(env map[string]string) string {
	ip := env["ADGUARD_DNS_BIND_IP"]
	if ip == "" {
		ip = env["LAN_BIND_IP"]
	}
	if ip == "" || ip == "0.0.0.0" {
		ip = "127.0.0.1"
	}
	return net.JoinHostPort(ip, "53")
}

// checkDNS asks AdGuard Home, then, when it does not answer and askPublic,
// the public resolvers. Without askPublic a failure is dnsAdguardDown
// untold: the agent's probe skips public DNS until AdGuard Home has
// answered once, so a homelab without it asks nobody every minute.
func checkDNS(ctx context.Context, env map[string]string, askPublic bool) (dnsHealth, error) {
	err := probeDNS(ctx, adguardDNSAddr(env), dnsProbeTimeout)
	if err == nil {
		return dnsOK, nil
	}
	if !askPublic {
		return dnsAdguardDown, err
	}
	for _, addr := range publicResolvers {
		if probeDNS(ctx, addr, dnsProbeTimeout) == nil {
			return dnsAdguardDown, err
		}
	}
	return dnsOffline, err
}

// adguardDNSResult turns a look at AdGuard Home's DNS into its watchdog
// check, and whether a restart may help: only when public DNS answers.
func adguardDNSResult(ctx context.Context, env map[string]string, r health.Result) (health.Result, bool) {
	switch st, err := checkDNS(ctx, env, true); st {
	case dnsAdguardDown:
		r.Err = fmt.Errorf("not answering DNS (%v), so the devices that use it can't open anything", err)
		return r, true
	case dnsOffline:
		r.Err = fmt.Errorf("can't look up names, and neither can public DNS: this machine's internet looks down")
	}
	return r, false
}

// dnsWatch decides when the agent runs the watchdog early because AdGuard
// Home stopped answering while public DNS did: on the second and the fourth
// minute in a row, the watchdog's two failing runs that confirm it and
// restart it (heal), and not again until it answers. It must have answered
// since the agent started: one not set up, or stopped on purpose, is left to
// the watchdog's usual round. A minute offline counts neither way.
type dnsWatch struct {
	answered bool
	fails    int
}

func (w *dnsWatch) step(h dnsHealth) (runNow bool) {
	switch h {
	case dnsOK:
		w.answered, w.fails = true, 0
		return false
	case dnsOffline:
		return false
	}
	w.fails++
	return w.answered && (w.fails == 2 || w.fails == 4)
}
