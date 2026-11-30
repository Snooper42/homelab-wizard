package main

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/dnsguard"
	"github.com/Snooper42/homelab-wizard/internal/dnsrelay"
)

// The DNS relay (ISSUE-0029): on a machine whose container engine doesn't
// let the home network reach AdGuard Home's port, the homelab answers DNS
// on the machine's home-network address itself and passes each lookup to
// AdGuard Home on 127.0.0.1 (internal/dnsrelay). Off unless switched on:
// homelab adguard relay on.

// relayKey switches the relay on: ADGUARD_DNS_RELAY=true.
const relayKey = "ADGUARD_DNS_RELAY"

// relayPort is where the relay answers: DNS's port. The tests take a free
// one.
var relayPort = 53

// relayLetGo is how long relay off waits for a running relay to let port 53
// go (it reads its switch every 2 seconds) before AdGuard Home takes it
// back. The tests don't wait.
var relayLetGo = 3 * time.Second

// adguardRelay is homelab adguard relay: with no word, the relay itself
// (the agent runs it, as it runs the phone companion); on and off switch
// it, moving AdGuard Home's own DNS to 127.0.0.1 and back.
func (h *homelab) adguardRelay(ctx context.Context, args []string) error {
	switch {
	case len(args) == 0:
		return h.runRelay(ctx)
	case args[0] == "on":
		return h.switchRelay(ctx, true)
	case args[0] == "off":
		return h.switchRelay(ctx, false)
	}
	return fmt.Errorf("usage: homelab adguard relay [on | off]")
}

// runRelay relays until ctx ends. Switched off, or with AdGuard Home still
// holding port 53 on every address, it says so and ends cleanly: the agent
// looks again later.
func (h *homelab) runRelay(ctx context.Context) error {
	env := h.envMap()
	if env[relayKey] != "true" {
		h.ui.Info("the DNS relay is off (homelab adguard relay on switches it on)")
		return nil
	}
	if b := dnsguard.Bound(env); b != "127.0.0.1" {
		h.ui.Warn("the DNS relay is on, but AdGuard Home's DNS is published on %s, which the relay's port would collide with: homelab adguard relay on publishes it on 127.0.0.1", cmp.Or(b, "every address"))
		return nil
	}
	r := dnsrelay.Relay{Upstream: dnsguard.HereAddr(env), Address: lanAddress, Port: relayPort,
		Say: func(format string, args ...any) { h.ui.Info(format, args...) },
		// relay off writes .env: read again every few seconds, so the port goes with it.
		On: func() bool { return h.envMap()[relayKey] == "true" }}
	return r.Run(ctx)
}

// switchRelay writes the relay's switch and AdGuard Home's DNS address to
// .env, and starts AdGuard Home again on it when it runs.
func (h *homelab) switchRelay(ctx context.Context, on bool) error {
	env := h.envMap()
	bound := env["ADGUARD_DNS_BIND_IP"]
	if on && bound != "" && bound != "127.0.0.1" {
		return fmt.Errorf("ADGUARD_DNS_BIND_IP is %s in .env, and the relay needs AdGuard Home's DNS on 127.0.0.1: empty it first if you set it yourself", bound)
	}
	value, publish := "false", ""
	if on {
		value, publish = "true", "127.0.0.1"
	}
	if err := h.setEnv(relayKey, value); err != nil {
		return err
	}
	if on || bound == "127.0.0.1" {
		if err := h.setEnv("ADGUARD_DNS_BIND_IP", publish); err != nil {
			return err
		}
	}
	if !on {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(relayLetGo):
		}
	}
	if err := h.republishAdguard(ctx); err != nil {
		return err
	}
	lan, _ := lanAddress()
	if on {
		h.ui.OK("AdGuard Home's DNS is on 127.0.0.1 now, and the relay answers the house at %s within 15 minutes (the agent starts it), or at once with: homelab adguard relay", net.JoinHostPort(cmp.Or(lan, "this machine's home-network address"), "53"))
		h.ui.Info("then homelab adguard check says whether the house reaches it")
		return nil
	}
	h.ui.OK("the relay is off, and AdGuard Home's DNS is published on every address again")
	return nil
}

// republishAdguard starts AdGuard Home's container again, so its DNS is
// published where .env now says; nothing when it isn't running.
func (h *homelab) republishAdguard(ctx context.Context) error {
	client, err := h.docker(ctx)
	if err != nil {
		return nil
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil
	}
	if _, ok := runningContainer(detect.Analyze(h.catalog, containers), adguardID); !ok {
		return nil
	}
	a, ok := h.catalog.Get(adguardID)
	if !ok {
		return nil
	}
	if err := client.Compose(ctx, h.project(a.File), a.Profiles, "up", "--detach", "--no-deps", a.ID); err != nil {
		return fmt.Errorf("could not start AdGuard Home again on its new address: %w", err)
	}
	return nil
}
