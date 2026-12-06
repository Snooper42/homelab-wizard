package main

import (
	"context"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/servecmd"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

func TestCompanionBinds(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want []string
	}{
		{map[string]string{}, []string{"0.0.0.0"}},
		{map[string]string{"LAN_BIND_IP": "127.0.0.1"}, []string{"127.0.0.1"}},
		// A server keeping its proxy on 127.0.0.1 adds Docker's address
		// for itself, so the tailnet's proxy container reaches it.
		{map[string]string{"LAN_BIND_IP": "127.0.0.1", "COMPANION_BIND_IP": "127.0.0.1, 172.17.0.1"}, []string{"127.0.0.1", "172.17.0.1"}},
		{map[string]string{"COMPANION_BIND_IP": "172.17.0.1,,172.17.0.1, "}, []string{"172.17.0.1"}},
		{map[string]string{"LAN_BIND_IP": "10.0.0.16", "COMPANION_BIND_IP": " , "}, []string{"10.0.0.16"}},
		{map[string]string{"COMPANION_BIND_IP": "::1"}, []string{"::1"}},
	} {
		got, err := servecmd.CompanionBinds(c.env)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("companionBinds(%v) = %q, %v; want %q", c.env, got, err, c.want)
		}
	}
	if _, err := servecmd.CompanionBinds(map[string]string{"COMPANION_BIND_IP": "127.0.0.1,docker0"}); err == nil || !strings.Contains(err.Error(), `"docker0" is not an address`) {
		t.Errorf("a name in place of an address: %v", err)
	}
}

// freePort is a port nothing listens on at 127.0.0.1 a moment ago.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// The companion answers at every address COMPANION_BIND_IP lists, and on
// 127.0.0.1, where Home's Status looks for it (api.NativeUp).
func TestServeListensOnEveryAddress(t *testing.T) {
	binds := []string{"127.0.0.1"}
	// IPv6's loopback as the second address, where this machine has one;
	// 127.0.0.1 is still checked on its own where it doesn't.
	if l, err := net.Listen("tcp", "[::1]:0"); err == nil {
		l.Close()
		binds = append(binds, "::1")
	}
	root, _ := clitest.RepoCopy(t, "LAN_BIND_IP=0.0.0.0", "COMPANION_BIND_IP="+strings.Join(binds, ","))
	var out strings.Builder
	h, err := newHomelab(&ui.UI{Out: &out}, root)
	if err != nil {
		t.Fatal(err)
	}
	port := freePort(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- h.serveCmd().Serve(ctx, []string{"--port", strconv.Itoa(port)}) }()
	for _, b := range binds {
		url := "http://" + net.JoinHostPort(b, strconv.Itoa(port)) + "/"
		var resp *http.Response
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if resp, err = http.Get(url); err == nil {
				break
			}
		}
		if err != nil {
			cancel()
			t.Fatalf("nothing answers at %s: %v\n%s", url, err, out.String())
		}
		resp.Body.Close()
	}
	// Only the addresses listed: not every address (LAN_BIND_IP's 0.0.0.0).
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			ip, _, _ := net.ParseCIDR(a.String())
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			if c, err := net.DialTimeout("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)), time.Second); err == nil {
				c.Close()
				t.Errorf("the companion answers at %s, which COMPANION_BIND_IP doesn't list", ip)
			}
			break
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve after its context ended: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve went on after its context ended")
	}
}

// A taken address stops the companion at once, with every address it had
// let go, rather than leaving it served at some of them.
func TestServeStopsOnATakenAddress(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	port := taken.Addr().(*net.TCPAddr).Port
	root, _ := clitest.RepoCopy(t, "COMPANION_BIND_IP=127.0.0.1")
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.serveCmd().Serve(ctx, []string{"--port", strconv.Itoa(port)}); err == nil || ctx.Err() != nil {
		t.Fatalf("serve on a taken port: %v (context: %v)", err, ctx.Err())
	}
	root, _ = clitest.RepoCopy(t, "COMPANION_BIND_IP=not-an-address")
	if out, code := homelabCmd(t, root, "", "serve"); code == 0 || !strings.Contains(out, `"not-an-address" is not an address`) {
		t.Errorf("a bad COMPANION_BIND_IP (exit %d):\n%s", code, out)
	}
}
