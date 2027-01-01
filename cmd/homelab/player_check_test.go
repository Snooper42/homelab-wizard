package main

import (
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/linkscmd"
	"github.com/Snooper42/homelab-wizard/internal/health"
)

// The homelab's own player is no container, and the watchdog looks at it all the same while it is on: silent it is
// down, as an app is; off there is nothing to look at.
func TestTheWatchdogKnowsThePlayer(t *testing.T) {
	clitest.FakeDocker(t, nil)
	l, err := net.Listen("tcp", net.JoinHostPort(linkscmd.ProxyReach(), "0"))
	if err != nil {
		t.Fatal(err)
	}
	said := "ok\n"
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, said) })}
	go srv.Serve(l)
	defer srv.Close()
	port := "STREAM_PORT=" + strconv.Itoa(l.Addr().(*net.TCPAddr).Port)

	look := func(env ...string) (line string, failing bool) {
		t.Helper()
		root, _ := clitest.RepoCopy(t, append([]string{"UPDATES_PAUSED=true", "TUNNEL_TOKEN="}, env...)...)
		homelabCmd(t, root, "", "watchdog") // twice: one look alone is no alert, as for an app
		out, _ := homelabCmd(t, root, "", "watchdog")
		for l := range strings.Lines(out) {
			if strings.Contains(l, linkscmd.PlayerCheckName) {
				line = l
			}
		}
		_, failing = health.LoadState(health.StatePath(root)).Failing[linkscmd.PlayerCheckName]
		return line, failing
	}
	if line, failing := look(port); line != "" || failing {
		t.Errorf("off, it is looked at: %q", line)
	}
	if line, failing := look(port, "STREAM=on"); line == "" || failing {
		t.Errorf("on and well: %q, failing %v", line, failing)
	}
	said = "another program's page"
	if line, failing := look(port, "STREAM=on"); !strings.Contains(line, "not running") || !failing {
		t.Errorf("something else has its port: %q, failing %v", line, failing)
	}
	_ = srv.Close()
	if line, failing := look(port, "STREAM=on"); !strings.Contains(line, "not running") || !failing {
		t.Errorf("on and silent: %q, failing %v", line, failing)
	}
}
