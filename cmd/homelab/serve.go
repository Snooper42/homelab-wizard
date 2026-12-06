package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/engine"
	"github.com/Snooper42/homelab-wizard/web"
)

// serve is the phone companion: Status and Backups for paired phones, and
// Finances for the ones allowed them, on the home network and the tailnet only (the serve job runs it all the
// time). With PHONE_COMPANION=false it returns at once, and the job stays
// stopped until the next login.
func (h *homelab) serve(ctx context.Context, args []string) error {
	fs := cli.NewFlags("serve")
	port := fs.Int("port", companion.Port, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	env := h.EnvMap()
	if strings.EqualFold(env["PHONE_COMPANION"], "false") {
		h.UI.Info("PHONE_COMPANION=false: the phone companion is off")
		return nil
	}
	binds, err := companionBinds(env)
	if err != nil {
		return err
	}
	// One follower of the engine (the agent's, else the runtime's) for every phone.
	changes := &engine.Hub{}
	go engine.Follow(ctx, h.Root, changes.Publish)
	// Send to my phone: a page the computer's window sent one phone (a file the
	// desktop app leaves), passed to that phone's stream within a second.
	go companion.FollowSent(ctx, h.Root, time.Second, func(sent companion.Sent) {
		changes.Publish(engine.Change{Open: &engine.Open{Device: sent.Device, Link: sent.Link, Title: sent.Title}})
	})
	s := &companion.Server{Store: companion.NewStore(companion.StorePath(h.Root)), Methods: h.servedMethods(), Version: cli.Version, Files: web.Files(), Changes: changes, Calendar: h.financeCalendar,
		ProxyKey: func() string { return h.EnvMap()["COMPANION_PROXY_KEY"] }, ForMember: h.forMember,
		// Away from home through the tunnel (ADR-0023): Setup's "Reach
		// Finances away from home" writes these; without them it's refused.
		Access: func() companion.Access {
			env := h.EnvMap()
			return companion.Access{Team: env["COMPANION_ACCESS_TEAM"], Audience: env["COMPANION_ACCESS_AUD"], ClientID: env["COMPANION_ACCESS_CLIENT_ID"],
				Secret: env["COMPANION_ACCESS_CLIENT_SECRET"], Host: env["COMPANION_AWAY_HOST"]}
		}}
	// Every address is taken before any is served, so a taken one stops
	// the companion at once rather than leaving it half there.
	var listeners []net.Listener
	for _, b := range binds {
		l, err := net.Listen("tcp", net.JoinHostPort(b, strconv.Itoa(*port)))
		if err != nil {
			for _, l := range listeners {
				l.Close()
			}
			return err
		}
		listeners = append(listeners, l)
	}
	// A mirror (Homelab Wizard on another computer) finds this one by its name: on the home
	// Wi-Fi through Bonjour, on the tailnet at /api/hello.
	s.Name = computerName(ctx)
	if onTheWiFi(binds) {
		txt := []string{"v=" + cli.Version}
		if base := companion.SecureBase(env); base != "" {
			txt = append(txt, "secure="+base)
		}
		go advertise(ctx, bonjourCommand(runtime.GOOS, s.Name, *port, txt, exec.LookPath))
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { // #nosec G118 -- shuts down after ctx is done, so it needs a fresh context
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
	}()
	h.UI.Info("phone companion on port %d (home network and tailnet only)", *port)
	errs := make(chan error, len(listeners))
	for _, l := range listeners {
		go func() { errs <- srv.Serve(l) }()
	}
	// The first listener to stop for any reason but a shutdown stops them all.
	for range listeners {
		if err := <-errs; err != nil && !errors.Is(err, http.ErrServerClosed) {
			_ = srv.Close()
			return err
		}
	}
	return nil
}

// companionBinds are the addresses the phone companion listens on:
// COMPANION_BIND_IP's, comma separated, else LAN_BIND_IP's (0.0.0.0 when
// that is empty too). A server whose proxy and DNS stay on 127.0.0.1 lists
// Docker's address for this machine beside it, so the tailnet's proxy, a
// container, reaches the companion while the internet still can't.
func companionBinds(env map[string]string) ([]string, error) {
	var binds []string
	for _, b := range strings.Split(env["COMPANION_BIND_IP"], ",") {
		if b = strings.TrimSpace(b); b == "" {
			continue
		}
		if net.ParseIP(b) == nil {
			return nil, fmt.Errorf("COMPANION_BIND_IP: %q is not an address (for example 127.0.0.1,172.17.0.1)", b)
		}
		if !slices.Contains(binds, b) {
			binds = append(binds, b)
		}
	}
	if len(binds) > 0 {
		return binds, nil
	}
	return []string{cmp.Or(env["LAN_BIND_IP"], "0.0.0.0")}, nil
}
