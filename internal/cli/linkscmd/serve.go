package linkscmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/stream"
)

// StreamPort is where homelab links serve listens unless STREAM_PORT says otherwise.
const StreamPort = 8098

const (
	// After an update the job goes on until nothing plays. From noNewAfter on it takes no other film, and it ends at
	// endAfter whatever plays.
	noNewAfter = 12 * time.Hour
	endAfter   = 24 * time.Hour
)

var errNewVersion = errors.New("a new version is in place: it starts again as that")

// StreamOn is whether the homelab plays TorBox's files itself (STREAM).
func StreamOn(env map[string]string) bool {
	return catalog.TurnedOn(compose.MapLookup(env), "STREAM")
}

// serve is homelab links serve: TorBox's files, played by the homelab itself for as long as STREAM is on. It is a job of
// its own (internal/schedule, Optional), so the agent's own restarts don't stop a film. It listens where the household's
// proxies reach it and nothing else does.
func (h *Cmd) serve(ctx context.Context, args []string) error {
	if _, err := cli.ParseFlags(cli.NewFlags("links serve"), args); err != nil {
		return err
	}
	env := h.EnvMap()
	if !StreamOn(env) {
		h.UI.Info("Turned off")
		return nil // ended well, it is left stopped
	}
	if env["TORBOX_API_KEY"] == "" || env["STREAM_SECRET"] == "" {
		return errors.New("Sign-in details lacks the TorBox key, or the links' own")
	}
	port := StreamPort
	if p := strings.TrimSpace(env["STREAM_PORT"]); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1024 || n > 65535 {
			return errors.New("STREAM_PORT is a number from 1024 to 65535")
		}
		port = n
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	replaced, err := watchFile(self)
	if err != nil {
		return err
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(proxyReach(), strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("port %d is taken, or can't be listened on", port)
	}
	s := stream.New(TorBoxAPI, func() stream.Keys {
		env := h.EnvMap()
		return stream.Keys{TorBox: env["TORBOX_API_KEY"], Secret: env["STREAM_SECRET"]}
	}, func(line string) { h.UI.Warn("%s", line) })
	h.UI.Info("Playing on %s", l.Addr())
	return stay(ctx, s, l, time.Minute, time.Now, func() bool { return StreamOn(h.EnvMap()) }, replaced)
}

// player is stream.Server, as stay needs it.
type player interface {
	Serve(context.Context, net.Listener) error
	Idle() bool
	NoNew()
}

// stay plays until ctx ends or it is turned off, and looks each while whether an update replaced the program: then it
// ends, as one that failed, so that the system starts it again as the new one.
func stay(ctx context.Context, s player, l net.Listener, each time.Duration, now func() time.Time, on, replaced func() bool) error {
	ctx, end := context.WithCancel(ctx)
	defer end()
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, l) }()
	look := time.NewTicker(each)
	defer look.Stop()
	var since time.Time
	for {
		select {
		case err := <-done:
			return err
		case <-look.C:
		}
		if !on() {
			end()
			return <-done
		}
		if since.IsZero() {
			if !replaced() {
				continue
			}
			since = now()
		}
		// On the clock on the wall: a night asleep counts.
		waited := now().Round(0).Sub(since.Round(0))
		if waited >= noNewAfter {
			s.NoNew()
		}
		if waited >= endAfter || s.Idle() {
			end()
			return errors.Join(errNewVersion, <-done)
		}
	}
}

// watchFile says, when asked, whether another file is in path's place by now. While an update moves it there is none
// for a moment, which isn't that.
func watchFile(path string) (func() bool, error) {
	was, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	return func() bool {
		is, err := os.Stat(path)
		return err == nil && (!os.SameFile(was, is) || is.Size() != was.Size() || !is.ModTime().Equal(was.ModTime()))
	}, nil
}

// proxyReach is the address the household's proxies, containers, reach this machine by and the home network doesn't:
// Docker's own on Linux, where host.docker.internal is that; this machine's own elsewhere.
func proxyReach() string {
	if ifc, err := net.InterfaceByName("docker0"); err == nil {
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				return n.IP.String()
			}
		}
	}
	return "127.0.0.1"
}
