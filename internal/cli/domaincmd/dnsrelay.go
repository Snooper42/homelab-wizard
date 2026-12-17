package domaincmd

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/dnsguard"
	"github.com/Snooper42/homelab-wizard/internal/dnsrelay"
)

// The DNS relay (ISSUE-0029): on a machine whose container engine doesn't
// let the home network reach AdGuard Home's port, the homelab answers DNS
// on the machine's home-network address itself and passes each lookup to
// AdGuard Home on 127.0.0.1 (internal/dnsrelay). Off unless switched on:
// homelab adguard relay on.

// RelayKey switches the relay on: ADGUARD_DNS_RELAY=true.
const RelayKey = dnsrelay.Key

// RelayTick is how often the relay reads its switch while it is off, and
// RelayRetry how long it waits after a port it couldn't take: so the
// switch on AdGuard Home's page acts in seconds. The tests shorten both.
var (
	RelayTick  = 2 * time.Second
	RelayRetry = 30 * time.Second
	// relaySeenEvery is how often the last device seen is written down while
	// the same one keeps asking.
	relaySeenEvery = 3 * time.Second
)

// RelayPort is where the relay answers: DNS's port. The tests take a free
// one.
var RelayPort = 53

// RelayLetGo is how long relay off waits for a running relay to let port 53
// go (it reads its switch every 2 seconds) before AdGuard Home takes it
// back. The tests don't wait.
var RelayLetGo = 3 * time.Second

// AdguardRelay is homelab adguard relay: with no word, the relay itself
// (the agent runs it, as it runs the phone companion); on and off switch
// it, moving AdGuard Home's own DNS to 127.0.0.1 and back.
func (h *Cmd) AdguardRelay(ctx context.Context, args []string) error {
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

// runRelay relays until ctx ends (the agent runs it all the time). While
// it is switched off, or AdGuard Home still holds port 53 on every address,
// it says so once and reads its switch again every RelayTick, so switching
// it on (AdGuard Home's page, or homelab adguard relay on) acts in seconds.
// What it last said is kept in data/dns-relay.json for the page.
func (h *Cmd) runRelay(ctx context.Context) error {
	st := &RelayState{Path: dnsrelay.StatusPath(h.Root), Warn: h.UI.Warn}
	tell, seen := st.Tell, st.Seen
	said := ""
	say := func(words string) {
		if words != said {
			h.UI.Info("%s", words)
			said = words
		}
	}
	on := func() bool { return h.EnvMap()[RelayKey] == "true" }
	for ctx.Err() == nil {
		env := h.EnvMap()
		wait := RelayTick
		switch b := dnsguard.Bound(env); {
		case !on():
			tell(dnsrelay.Status{})
			say("the DNS relay is off (homelab adguard relay on switches it on)")
		case b != "127.0.0.1":
			tell(dnsrelay.Status{Problem: "AdGuard Home still answers on every address, so the relay can't take port 53: switch the relay off and on again"})
			say(fmt.Sprintf("the DNS relay is on, but AdGuard Home's DNS is published on %s, which the relay's port would collide with: homelab adguard relay on publishes it on 127.0.0.1", cmp.Or(b, "every address")))
		default:
			said = ""
			r := dnsrelay.Relay{Upstream: dnsguard.HereAddr(env), Address: LanAddress, Port: RelayPort,
				Say: func(format string, args ...any) { h.UI.Info(format, args...) },
				// relay off writes .env: read again every few seconds, so the port goes with it.
				On:   on,
				Now:  func(at string) { tell(dnsrelay.Status{Listening: at}) },
				Seen: seen}
			if err := r.Run(ctx); err != nil {
				tell(dnsrelay.Status{Problem: err.Error()})
				h.UI.Warn("%v (trying again in %s)", err, RelayRetry)
				wait = RelayRetry
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
	return nil
}

// RelayState is what the relay says of itself, kept for AdGuard Home's
// page (data/dns-relay.json): where it answers or why not, and the last
// device other than this machine it answered.
type RelayState struct {
	Path  string
	Warn  func(format string, args ...any)
	mu    sync.Mutex
	cur   dnsrelay.Status
	saved time.Time
}

func (st *RelayState) save() {
	st.cur.At, st.saved = time.Now(), time.Now()
	if err := st.cur.Save(st.Path); err != nil {
		st.Warn("could not keep the relay's state: %v", err)
	}
}

// Tell replaces where it answers or why not, keeping the last device seen
// while it answers.
func (st *RelayState) Tell(s dnsrelay.Status) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if s.Listening != "" {
		s.LastFrom, s.LastAt = st.cur.LastFrom, st.cur.LastAt
	}
	st.cur = s
	st.save()
}

// Seen notes a device it answered: its address and when, never what it
// asked; this machine itself is not a device of the house's. Written at
// once for a new device, else at most every relaySeenEvery.
func (st *RelayState) Seen(from netip.Addr) {
	if from.IsLoopback() {
		return
	}
	if self, err := LanAddress(); err == nil && from.String() == self {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	changed := st.cur.LastFrom != from.String()
	st.cur.LastFrom, st.cur.LastAt = from.String(), time.Now()
	if changed || time.Since(st.saved) >= relaySeenEvery {
		st.save()
	}
}

// switchRelay writes the relay's switch and AdGuard Home's DNS address to
// .env, and starts AdGuard Home again on it when it runs.
func (h *Cmd) switchRelay(ctx context.Context, on bool) error {
	if on && dnsrelay.NoPort53 {
		return fmt.Errorf("macOS gives port 53 at this machine's address only to an administrator, so the relay can't answer the house here: homelab adguard names tailnet")
	}
	env := h.EnvMap()
	bound := env["ADGUARD_DNS_BIND_IP"]
	if on && bound != "" && bound != "127.0.0.1" {
		return fmt.Errorf("ADGUARD_DNS_BIND_IP is %s in .env, and the relay needs AdGuard Home's DNS on 127.0.0.1: empty it first if you set it yourself", bound)
	}
	value, publish := "false", ""
	if on {
		value, publish = "true", "127.0.0.1"
	}
	if err := h.SetEnv(RelayKey, value); err != nil {
		return err
	}
	if on || bound == "127.0.0.1" {
		if err := h.SetEnv("ADGUARD_DNS_BIND_IP", publish); err != nil {
			return err
		}
	}
	if !on {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(RelayLetGo):
		}
	}
	if err := h.republishAdguard(ctx); err != nil {
		return err
	}
	lan, _ := LanAddress()
	if on {
		h.UI.OK("AdGuard Home's DNS is on 127.0.0.1 now, and the relay answers the house at %s within 15 minutes (the agent starts it), or at once with: homelab adguard relay", net.JoinHostPort(cmp.Or(lan, "this machine's home-network address"), "53"))
		h.UI.Info("then homelab adguard check says whether the house reaches it")
		return nil
	}
	h.UI.OK("the relay is off, and AdGuard Home's DNS is published on every address again")
	return nil
}

// republishAdguard starts AdGuard Home's container again, so its DNS is
// published where .env now says; nothing when it isn't running.
func (h *Cmd) republishAdguard(ctx context.Context) error {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil
	}
	if _, ok := cli.RunningContainer(detect.Analyze(h.Catalog, containers), cli.AdguardID); !ok {
		return nil
	}
	a, ok := h.Catalog.Get(cli.AdguardID)
	if !ok {
		return nil
	}
	if err := client.Compose(ctx, h.Project(a.File), a.Profiles, "up", "--detach", "--no-deps", a.ID); err != nil {
		return fmt.Errorf("could not start AdGuard Home again on its new address: %w", err)
	}
	return nil
}
