package linkscmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

type filmOn struct{ idle, last atomic.Bool }

func (f *filmOn) Idle() bool { return f.idle.Load() }
func (f *filmOn) NoNew()     { f.last.Store(true) }
func (f *filmOn) Serve(ctx context.Context, _ net.Listener) error {
	<-ctx.Done()
	return nil
}

// After an update the job goes on while something plays: for 12 hours as before, then with no new film, and for 24 at
// most. With nothing playing it ends at once, as one that failed, so that it is started again.
func TestAnUpdateWaitsForTheFilm(t *testing.T) {
	var mu sync.Mutex
	now, replaced := time.Now(), false
	at := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	f := &filmOn{}
	begin := func() chan error {
		over := make(chan error, 1)
		go func() {
			over <- stay(t.Context(), f, nil, time.Millisecond, at, func() bool { return true }, func() bool { mu.Lock(); defer mu.Unlock(); return replaced })
		}()
		return over
	}
	set := func(change func()) { mu.Lock(); change(); mu.Unlock(); time.Sleep(50 * time.Millisecond) }
	goesOn := func(over chan error, when string) {
		t.Helper()
		select {
		case err := <-over:
			t.Fatalf("%s: it ended, %v", when, err)
		default:
		}
	}
	ends := func(over chan error, when string) {
		t.Helper()
		select {
		case err := <-over:
			if !errors.Is(err, errNewVersion) {
				t.Errorf("%s: %v", when, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: it goes on", when)
		}
	}

	over := begin()
	f.idle.Store(true)
	set(func() { now = now.Add(48 * time.Hour) })
	goesOn(over, "no update")
	f.idle.Store(false)
	set(func() { replaced = true })
	goesOn(over, "a film plays")
	set(func() { now = now.Add(noNewAfter - time.Minute) })
	if goesOn(over, "eleven hours on"); f.last.Load() {
		t.Error("a new film is refused already")
	}
	set(func() { now = now.Add(2 * time.Minute) })
	if goesOn(over, "twelve hours on"); !f.last.Load() {
		t.Error("new films still start")
	}
	f.idle.Store(true)
	ends(over, "the last film ended")

	f.idle.Store(false)
	over = begin()
	set(func() {})
	goesOn(over, "a film plays again")
	set(func() { now = now.Add(endAfter + time.Minute) })
	ends(over, "a day on")
}

func TestWatchFileTellsAnotherFromNone(t *testing.T) {
	p := filepath.Join(t.TempDir(), "homelab")
	put := func(to, text string) {
		t.Helper()
		if err := os.WriteFile(to, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put(p, "old")
	replaced, err := watchFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if replaced() {
		t.Error("the same file")
	}
	if err := os.Rename(p, p+".old"); err != nil {
		t.Fatal(err)
	}
	if replaced() {
		t.Error("none, for a moment")
	}
	put(p, "new")
	if !replaced() {
		t.Error("the new one isn't seen")
	}
	if _, err := watchFile(p + ".gone"); err == nil {
		t.Error("no file at all")
	}
}

// links serve does nothing while it is off, says what it lacks, listens on this machine alone, and ends well when it is
// turned off, so that it stays stopped.
func TestServeFollowsItsSetting(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	var out bytes.Buffer
	base, err := cli.New(&ui.UI{Out: &out}, root)
	if err != nil {
		t.Fatal(err)
	}
	h := &Cmd{Homelab: base}
	set := func(kv ...string) {
		t.Helper()
		for i := 0; i < len(kv); i += 2 {
			if err := h.SetEnv(kv[i], kv[i+1]); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := h.Links(t.Context(), []string{"serve"}); err != nil || !strings.Contains(out.String(), "Turned off") {
		t.Errorf("off: %v, %q", err, out.String())
	}
	set("STREAM", "on", "TORBOX_API_KEY", "made-up-key")
	if err := h.Links(t.Context(), []string{"serve"}); err == nil {
		t.Error("it plays without a secret")
	}
	free, err := net.Listen("tcp", net.JoinHostPort(ProxyReach(), "0"))
	if err != nil {
		t.Fatal(err)
	}
	port := free.Addr().(*net.TCPAddr).Port
	set("STREAM_SECRET", "made-up-secret", "STREAM_PORT", "80")
	if err := h.Links(t.Context(), []string{"serve"}); err == nil {
		t.Error("a port it may not have")
	}
	set("STREAM_PORT", strconv.Itoa(port))
	if err := h.Links(t.Context(), []string{"serve"}); err == nil || !strings.Contains(err.Error(), "taken") {
		t.Errorf("another has the port: %v", err)
	}
	free.Close()

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	over := make(chan error, 1)
	go func() { over <- h.Links(ctx, []string{"serve"}) }()
	ask := func(path string) (int, string) {
		resp, err := http.Get("http://" + net.JoinHostPort(ProxyReach(), strconv.Itoa(port)) + path)
		if err != nil {
			return 0, ""
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if code, _ := ask("/health"); code == 200 {
			break
		}
	}
	if code, body := ask("/health"); code != 200 || body != "ok\n" {
		t.Fatalf("/health: %d %q", code, body)
	}
	// Nothing on the home network reaches it.
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		ip := a.(*net.IPNet).IP
		if ip.To4() == nil || ip.String() == ProxyReach() {
			continue
		}
		if c, err := net.DialTimeout("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)), time.Second); err == nil {
			c.Close()
			t.Errorf("it answers at %s", ip)
		}
	}
	_, unknown := ask("/stream/" + strings.Repeat("a", 40) + "/0123456789abcdef/x.mkv?s=wrong-signature")
	code, none := ask("/anything")
	if code != 404 || unknown != none {
		t.Errorf("a wrong signature reads %q, an unknown page %d %q", unknown, code, none)
	}
	stop()
	if err := <-over; err != nil {
		t.Errorf("its end: %v", err)
	}
	for _, bad := range []string{"made-up-key", "made-up-secret", "wrong-signature"} {
		if strings.Contains(out.String(), bad) {
			t.Errorf("%s is in the log:\n%s", bad, out.String())
		}
	}
}
