package servecmd

import (
	"context"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
)

// computerName is this computer's own name, as its owner set it: a Mac's Computer Name ("Mac mini"),
// else its host name without .local. The mirror shows it ("Mac mini · connected").
func computerName(ctx context.Context) string {
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if out, err := procattr.Hide(exec.CommandContext(ctx, "scutil", "--get", "ComputerName")).Output(); err == nil {
			if name := strings.TrimSpace(string(out)); name != "" {
				return name
			}
		}
	}
	h, _ := os.Hostname()
	return strings.TrimSuffix(h, ".local")
}

// onTheWiFi reports whether the companion listens where the home network reaches it (all
// addresses, or a home one: not Docker's own 172.17.0.1), so Bonjour has something to point a mirror at.
func onTheWiFi(binds []string) bool {
	for _, b := range binds {
		ip := net.ParseIP(b)
		if ip != nil && (ip.IsUnspecified() || (ip.IsPrivate() && !strings.HasPrefix(b, "172.17."))) {
			return true
		}
	}
	return false
}

// bonjourCommand is the system's own Bonjour (a Mac's dns-sd, Linux's Avahi) registering this
// companion as companion.BonjourType, so a mirror on the same Wi-Fi finds it by name; nil where
// there is none (Windows, a Linux without Avahi): a mirror then finds it on the tailnet.
func bonjourCommand(goos, name string, port int, txt []string, look func(string) (string, error)) []string {
	switch goos {
	case "darwin":
		if p, err := look("dns-sd"); err == nil {
			return append([]string{p, "-R", name, companion.BonjourType, "local", strconv.Itoa(port)}, txt...)
		}
	case "linux":
		if p, err := look("avahi-publish-service"); err == nil {
			return append([]string{p, name, companion.BonjourType, strconv.Itoa(port)}, txt...)
		}
	}
	return nil
}

// advertise keeps the registration up while the companion serves: the command runs until ctx
// ends, and starts again a minute after it stops for any other reason.
func advertise(ctx context.Context, cmd []string) {
	for len(cmd) > 0 {
		c := procattr.Hide(exec.CommandContext(ctx, cmd[0], cmd[1:]...)) // #nosec G204 -- the system's dns-sd or Avahi, with this computer's name
		_ = c.Run()
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}
