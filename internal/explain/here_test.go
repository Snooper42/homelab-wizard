package explain

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Ollama's address is this machine's when it is a loopback address, one
// of this machine's own, or a name all of whose addresses are; anything
// else is another machine's, and refused unless HOMELAB_OLLAMA_ELSEWHERE=yes.
func TestHere(t *testing.T) {
	localAddrs = func() ([]net.Addr, error) {
		return []net.Addr{
			&net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)},
			&net.IPNet{IP: net.ParseIP("192.168.1.20"), Mask: net.CIDRMask(24, 32)},
			&net.IPAddr{IP: net.ParseIP("172.17.0.1")},
		}, nil
	}
	names := map[string][]string{
		"this-mac.local": {"192.168.1.20"},
		"studio.local":   {"192.168.1.30"},
		"split.local":    {"192.168.1.20", "192.168.1.30"},
	}
	resolve = func(_ context.Context, host string) ([]net.IPAddr, error) {
		var out []net.IPAddr
		for _, a := range names[host] {
			out = append(out, net.IPAddr{IP: net.ParseIP(a)})
		}
		if out == nil {
			return nil, errors.New("no such host")
		}
		return out, nil
	}
	defer func() {
		localAddrs = net.InterfaceAddrs
		resolve = func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return net.DefaultResolver.LookupIPAddr(ctx, host)
		}
	}()
	t.Setenv(ElsewhereSetting, "")
	for base, here := range map[string]bool{
		"http://127.0.0.1:11434":      true,
		"http://[::1]:11434":          true,
		"http://localhost:11434":      true,
		"http://172.17.0.1:11434":     true, // Docker's address on this machine
		"http://192.168.1.20:11434":   true,
		"http://this-mac.local:11434": true,
		"http://192.168.1.30:11434":   false, // another machine at home
		"http://studio.local:11434":   false,
		"http://split.local:11434":    false, // one of its addresses is elsewhere
		"https://ollama.example.com":  false, // a name that doesn't resolve
		"http://10.0.0.5:1":           false,
		"not a url":                   false,
	} {
		err := Here(context.Background(), base)
		if here && err != nil {
			t.Errorf("Here(%q) = %v, want this machine", base, err)
		}
		var nh *NotHereError
		if !here && !errors.As(err, &nh) {
			t.Errorf("Here(%q) = %v, want refused as another machine", base, err)
		}
	}
	t.Setenv(ElsewhereSetting, "yes")
	if err := Here(context.Background(), "http://studio.local:11434"); err != nil {
		t.Errorf("with %s=yes another machine is still refused: %v", ElsewhereSetting, err)
	}
}

// No log, and no request at all, reaches an Ollama on another machine:
// Model and Explain say why instead of "not running".
func TestALogIsNotSentToAnotherMachine(t *testing.T) {
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Write([]byte(`{"models":[{"name":"llama3.2"}],"message":{"content":"fine"}}`))
	}))
	defer srv.Close()
	// The test server listens on 127.0.0.1; this machine is said to have
	// no address of its own, and loopback is answered as studio.local's.
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]
	localAddrs = func() ([]net.Addr, error) { return nil, nil }
	resolve = func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("192.168.1.30")}}, nil
	}
	defer func() {
		localAddrs = net.InterfaceAddrs
		resolve = func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return net.DefaultResolver.LookupIPAddr(ctx, host)
		}
	}()
	t.Setenv(ElsewhereSetting, "")
	t.Setenv("OLLAMA_HOST", "http://studio.local"+port)
	var nh *NotHereError
	if _, err := Model(context.Background(), ""); !errors.As(err, &nh) || !strings.Contains(err.Error(), "studio.local") || !strings.Contains(err.Error(), ElsewhereSetting) {
		t.Errorf("Model = %v, want refused, naming the machine and %s", err, ElsewhereSetting)
	}
	if _, err := Explain(context.Background(), "llama3.2", "Sonarr", "password=hunter2 something failed"); !errors.As(err, &nh) {
		t.Errorf("Explain = %v, want refused", err)
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("Ollama on another machine was asked %d time(s)", n)
	}
}

// Elsewhere names the machine a log would go to, so what the CLI prints
// never says "it stays here" when it doesn't.
func TestElsewhere(t *testing.T) {
	localAddrs = func() ([]net.Addr, error) { return nil, nil }
	defer func() { localAddrs = net.InterfaceAddrs }()
	t.Setenv(ElsewhereSetting, "yes")
	for host, want := range map[string]string{
		"127.0.0.1:11434":           "",
		"http://localhost:11434":    "",
		"http://192.168.1.30:11434": "192.168.1.30",
	} {
		t.Setenv("OLLAMA_HOST", host)
		if got := Elsewhere(context.Background()); got != want {
			t.Errorf("OLLAMA_HOST=%s: Elsewhere() = %q, want %q", host, got, want)
		}
	}
}
