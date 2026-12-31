package wake

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// sleeper is an app that sleeps: starting it takes its port as Docker does, after a hold.
type sleeper struct {
	root   string
	app    App
	starts atomic.Int64
	awake  atomic.Bool
	fails  atomic.Bool
}

func newSleeper(t *testing.T) *sleeper {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return &sleeper{root: t.TempDir(), app: App{ID: "stirling-pdf", Name: "Stirling PDF", Addr: ln.Addr().String()}}
}

func (z *sleeper) start(t *testing.T) error {
	z.starts.Add(1)
	if z.fails.Load() {
		return errors.New("no image")
	}
	defer Hold(z.root)()
	ln, err := net.Listen("tcp", z.app.Addr)
	if err != nil {
		return fmt.Errorf("its port is still taken: %w", err)
	}
	z.awake.Store(true)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "the app: %s %s %s %s", r.Method, r.URL, b, r.Header.Get("X-Forwarded-Proto"))
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return nil
}

func (z *sleeper) run(t *testing.T) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	s := &Server{Root: z.root, Start: func(context.Context, string) error { return z.start(t) },
		Asleep: func() []App {
			if z.awake.Load() {
				return nil
			}
			return []App{z.app}
		}}
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	t.Cleanup(func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
		// A start still going writes in the folder about to be removed.
		s.mu.Lock()
		var going []*start
		for _, st := range s.starting {
			going = append(going, st)
		}
		s.mu.Unlock()
		for _, st := range going {
			<-st.done
		}
		if len(load(z.root).Addrs) != 0 {
			t.Error("still says it answers, after it ended")
		}
	})
	z.answered(t)
}

// answered waits until the server says it answers for the app.
func (z *sleeper) answered(t *testing.T) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); len(load(z.root).Addrs) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never answered for the sleeping app")
		}
	}
}

func (z *sleeper) ask(t *testing.T, method, path, body string, head map[string]string) (int, string, http.Header) {
	t.Helper()
	req, _ := http.NewRequest(method, "http://"+z.app.Addr+path, strings.NewReader(body))
	req.Header.Set("User-Agent", "Mozilla/5.0")
	for k, v := range head {
		req.Header.Set(k, v)
	}
	r, err := (&http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b), r.Header
}

func TestABookmarkWakesTheApp(t *testing.T) {
	z := newSleeper(t)
	z.run(t)
	code, body, h := z.ask(t, "GET", "/books?page=2", "", map[string]string{"Accept": "text/html,*/*"})
	if code != 503 || !strings.Contains(body, "Opening Stirling PDF…") || h.Get(waking) == "" || h.Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v\n%s", code, h, body)
	}
	// What the page asks each second, the way it asks it: in the end the app itself answers.
	code, body, h = z.ask(t, "GET", "/books?page=2", "", map[string]string{"Accept": "*/*", "Sec-Fetch-Site": "same-origin"})
	if code != 200 || !strings.Contains(body, "the app: GET /books?page=2") || h.Get(waking) != "" {
		t.Fatalf("%d %q", code, body)
	}
	if n := z.starts.Load(); n != 1 {
		t.Errorf("started %d times", n)
	}
}

// A reading app on a phone has no page to wait on: its request waits, and is the app's own to answer.
func TestAPhonesAppGetsTheAppsOwnAnswer(t *testing.T) {
	z := newSleeper(t)
	z.run(t)
	var all sync.WaitGroup
	for range 5 {
		all.Add(1)
		go func() {
			defer all.Done()
			code, body, _ := z.ask(t, "POST", "/api/read", `{"page":7}`, map[string]string{"X-Forwarded-Proto": "https"})
			if code != 200 || body != `the app: POST /api/read {"page":7} https` {
				t.Errorf("%d %q", code, body)
			}
		}()
	}
	all.Wait()
	if n := z.starts.Load(); n != 1 {
		t.Errorf("started %d times for five at once", n)
	}
}

func TestAChecksOwnVisitWakesNothing(t *testing.T) {
	z := newSleeper(t)
	z.run(t)
	for what, c := range map[string]struct {
		method, path string
		head         map[string]string
	}{
		"Uptime Kuma":         {"GET", "/", map[string]string{"User-Agent": "Uptime-Kuma/2.0", "Accept": "text/html,*/*"}},
		"homelab's own":       {"GET", "/", map[string]string{"User-Agent": "Go-http-client/1.1"}},
		"a search engine":     {"GET", "/", map[string]string{"User-Agent": "Mozilla/5.0 (compatible; Googlebot/2.1)", "Accept": "text/html"}},
		"only its head":       {"HEAD", "/", nil},
		"a tab's icon":        {"GET", "/favicon.ico", nil},
		"another site's page": {"GET", "/", map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "no-cors", "Sec-Fetch-Dest": "image"}},
		"another site's box":  {"GET", "/", map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "iframe"}},
		"read ahead":          {"GET", "/", map[string]string{"Sec-Purpose": "prefetch;prerender"}},
	} {
		if code, _, _ := z.ask(t, c.method, c.path, "", c.head); code != 503 {
			t.Errorf("%s: %d", what, code)
		}
	}
	if n := z.starts.Load(); n != 0 {
		t.Errorf("woken %d times", n)
	}
	// A link followed from another site is someone opening it.
	if _, body, _ := z.ask(t, "GET", "/", "", map[string]string{"Accept": "text/html", "Sec-Fetch-Site": "cross-site", "Sec-Fetch-Mode": "navigate", "Sec-Fetch-Dest": "document"}); !strings.Contains(body, "Opening") {
		t.Errorf("a followed link: %s", body)
	}
}

func TestOneThatFailsIsNotStartedEachSecond(t *testing.T) {
	z := newSleeper(t)
	z.fails.Store(true)
	z.run(t)
	for range 4 {
		if code, _, _ := z.ask(t, "GET", "/", "", nil); code != 503 {
			t.Fatalf("answered %d", code)
		}
	}
	if n := z.starts.Load(); n != 1 {
		t.Errorf("started %d times", n)
	}
}

// A start by hand (homelab start, an update) gets the port at once, and it is answered on again after.
func TestAStartGetsItsPort(t *testing.T) {
	z := newSleeper(t)
	z.run(t)
	done := Hold(z.root)
	ln, err := net.Listen("tcp", z.app.Addr)
	if err != nil {
		t.Fatalf("still taken: %v", err)
	}
	time.Sleep(2 * look)
	if len(load(z.root).Addrs) != 0 {
		t.Error("answers again while the start still holds it")
	}
	ln.Close()
	done()
	z.answered(t)

	// What a start that crashed left behind holds nothing off.
	if err := os.MkdirAll(holdDir(z.root), 0o755); err != nil {
		t.Fatal(err)
	}
	left := filepath.Join(holdDir(z.root), "999999999-1")
	if err := os.WriteFile(left, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if held(z.root, time.Now()) {
		t.Error("held off by a process that is gone")
	}
	if _, err := os.Stat(left); err == nil {
		t.Error("left there")
	}
}

func TestHoldIsNothingWithNobodyAnswering(t *testing.T) {
	root := t.TempDir()
	Hold(root)()
	if _, err := os.Stat(holdDir(root)); err == nil {
		t.Error("made a folder for nothing")
	}
	if err := (kept{PID: 999999999, Addrs: []string{"127.0.0.1:1"}}).save(root); err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	Hold(root)()
	if time.Since(at) > time.Second {
		t.Error("waited for an agent that is gone")
	}
}

// A record that couldn't be saved is saved at the next look: a start waits for the ports it names.
func TestWhatItAnswersForIsSaidOnceItCanBe(t *testing.T) {
	z := newSleeper(t)
	in := filepath.Join(keptPath(z.root), "in the way")
	if err := os.MkdirAll(in, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	said := make(chan string, 10)
	s := &Server{Root: z.root, Asleep: func() []App { return []App{z.app} }, Say: func(f string, a ...any) { said <- fmt.Sprintf(f, a...) }}
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	if line := <-said; !strings.Contains(line, "could not say which apps") {
		t.Errorf("said %q", line)
	}
	if err := os.RemoveAll(keptPath(z.root)); err != nil {
		t.Fatal(err)
	}
	z.answered(t)
	stop()
	if err := <-done; err != nil || len(load(z.root).Addrs) != 0 {
		t.Errorf("%v, still answers for %v", err, load(z.root).Addrs)
	}
	if len(said) != 0 {
		t.Errorf("said again: %q", <-said)
	}
}
