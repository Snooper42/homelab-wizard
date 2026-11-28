package explain

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

// ElsewhereSetting, set to yes, lets a log go to an Ollama on another
// machine (OLLAMA_HOST naming it). Without it nothing is sent there: the
// homelab says a log stays on this machine (SRE audit M5).
const ElsewhereSetting = "HOMELAB_OLLAMA_ELSEWHERE"

// localAddrs and resolve are this machine's addresses and a name's;
// tests replace them.
var (
	localAddrs = net.InterfaceAddrs
	resolve    = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		return net.DefaultResolver.LookupIPAddr(ctx, host)
	}
)

// NotHereError is Ollama's address being another machine's, with no
// HOMELAB_OLLAMA_ELSEWHERE=yes to allow it.
type NotHereError struct{ Host string }

func (e *NotHereError) Error() string {
	return fmt.Sprintf("OLLAMA_HOST names %s, which is not this machine, so no log is sent there: unset OLLAMA_HOST to use the Ollama here, or set %s=yes to send logs (passwords hidden) to that machine", e.Host, ElsewhereSetting)
}

// Here reports whether base (Ollama's address) is this machine: a
// loopback address, one of this machine's own, or a name every address of
// which is. It is nil when it is, or when HOMELAB_OLLAMA_ELSEWHERE=yes.
func Here(ctx context.Context, base string) error {
	if strings.EqualFold(strings.TrimSpace(os.Getenv(ElsewhereSetting)), "yes") {
		return nil
	}
	return onThisMachine(ctx, base)
}

// Elsewhere is the machine Ollama's address names when it is not this
// one, whether or not HOMELAB_OLLAMA_ELSEWHERE allows it; "" when it is
// this machine. What says where a log goes reads it.
func Elsewhere(ctx context.Context) string {
	var nh *NotHereError
	if errors.As(onThisMachine(ctx, Base()), &nh) {
		return nh.Host
	}
	return ""
}

func onThisMachine(ctx context.Context, base string) error {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" {
		return &NotHereError{Host: base}
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		ips = []net.IP{ip}
	} else {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		found, err := resolve(ctx, host)
		if err != nil || len(found) == 0 {
			return &NotHereError{Host: host}
		}
		for _, a := range found {
			ips = append(ips, a.IP)
		}
	}
	own, _ := localAddrs()
	for _, ip := range ips {
		if !ip.IsLoopback() && !mine(ip, own) {
			return &NotHereError{Host: host}
		}
	}
	return nil
}

// mine reports whether ip is one of this machine's own addresses.
func mine(ip net.IP, own []net.Addr) bool {
	for _, a := range own {
		var have net.IP
		switch v := a.(type) {
		case *net.IPNet:
			have = v.IP
		case *net.IPAddr:
			have = v.IP
		}
		if have != nil && have.Equal(ip) {
			return true
		}
	}
	return false
}
